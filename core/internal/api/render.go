package api

import (
	"context"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"romerramos/trimia/internal/trimia"
)

func (s *Server) handleGetRender(w http.ResponseWriter, _ *http.Request, job *jobRecord) {
	if job.Render == nil {
		writeError(w, http.StatusNotFound, "render not found", nil)
		return
	}
	writeJSON(w, http.StatusOK, job.Render)
}

func (s *Server) handleCreateRender(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	var req renderRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "decode request", err)
		return
	}
	render, err := s.createRender(jobID, req)
	if err != nil {
		writeRequestError(w, err)
		return
	}
	go s.runRender(context.Background(), jobID, req)
	writeJSON(w, http.StatusAccepted, render)
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request, job *jobRecord) {
	if job.Render == nil || job.Render.Result == nil {
		writeError(w, http.StatusNotFound, "render output not found", nil)
		return
	}
	filename := job.Render.Result.Filename
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	http.ServeFile(w, r, s.store.outputPath(job.ID, filename))
}

// createRender queues a render and returns a copy of its record.
func (s *Server) createRender(jobID string, req renderRequest) (renderRecord, error) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	job, ok := s.store.jobs[jobID]
	if !ok {
		return renderRecord{}, notFound("job not found")
	}
	if !job.editable() {
		return renderRecord{}, conflict("job is not awaiting confirmation")
	}
	if req.SegmentVersion != job.Version {
		return renderRecord{}, conflict("segment version conflict")
	}
	if countIncluded(job.Segments) == 0 {
		return renderRecord{}, badRequest("at least one included segment is required")
	}

	job.Render = &renderRecord{ID: newID("rnd"), JobID: jobID, Status: statusQueued, Phase: phaseWaiting}
	job.Status = statusRendering
	job.Phase = phaseRenderingVideo
	s.store.touchLocked(job)
	return *job.Render, nil
}

func (s *Server) runRender(ctx context.Context, jobID string, req renderRequest) {
	result, err := s.render(ctx, jobID, req)
	s.store.updateJob(jobID, func(job *jobRecord) {
		if err != nil {
			job.failRender(err.Error())
			return
		}
		job.Status = statusCompleted
		job.Phase = phaseComplete
		job.Progress = 100
		job.Render.Status = statusCompleted
		job.Render.Phase = phaseComplete
		job.Render.Progress = 100
		job.Render.Result = result
	})
}

func (s *Server) render(ctx context.Context, jobID string, req renderRequest) (*renderResultResponse, error) {
	job, ok := s.store.lookupJob(jobID)
	if !ok {
		return nil, notFound("job not found")
	}
	media, ok := s.store.lookupMedia(job.MediaID)
	if !ok {
		return nil, notFound("media not found")
	}

	filename := strings.TrimSuffix(media.Filename, filepath.Ext(media.Filename)) + "_trimia.mp4"
	if req.Output.Filename != "" {
		filename = filepath.Base(req.Output.Filename)
	}

	cuts := job.cuts()
	result, err := trimia.Render(ctx, trimia.RenderOptions{
		InputPath:  media.Path,
		OutputPath: s.store.outputPath(jobID, filename),
		Segments:   toRenderSegments(job.Segments),
		Overwrite:  req.Output.Overwrite,
		Cuts:       &cuts,
		Progress: func(phase string, percent float64) {
			s.store.trackJob(jobID, func(job *jobRecord) {
				job.Phase = apiPhase(phase)
				job.Progress = percent
				job.Render.Status = statusRunning
				job.Render.Phase = job.Phase
				job.Render.Progress = percent
			})
		},
		RenderMode:   req.RenderOptions.RenderMode,
		VideoEncoder: req.RenderOptions.Encoder,
		MaxHeight:    req.RenderOptions.MaxHeight,
		VideoPreset:  req.RenderOptions.Preset,
		VideoCRF:     req.RenderOptions.CRF,
		AudioRate:    req.RenderOptions.AudioRate,
	})
	if err != nil {
		return nil, err
	}

	return &renderResultResponse{
		OutputMediaID:         newID("out"),
		Filename:              filename,
		DownloadURL:           "/api/jobs/" + jobID + "/download",
		InputDurationSeconds:  result.InputDurationSeconds,
		OutputDurationSeconds: result.OutputDurationSeconds,
		RemovedSeconds:        result.RemovedSeconds,
		RemovedPercent:        result.RemovedPercent,
	}, nil
}
