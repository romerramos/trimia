package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"time"

	"romerramos/trimia/internal/trimia"
)

func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	var req createJobRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "decode request", err)
		return
	}
	if _, err := trimia.CutStyleSettings(req.Options.CutStyle); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if _, ok := s.store.lookupMedia(req.MediaID); !ok {
		writeError(w, http.StatusNotFound, "media not found", nil)
		return
	}

	now := time.Now().UTC()
	job := jobRecord{
		ID:      newID("job"),
		MediaID: req.MediaID,
		Status:  statusQueued,
		Phase:   phaseWaiting,
		Options: jobOptions{
			TranscriberProvider: s.transcriberProvider,
			RemoveSilence:       req.Options.RemoveSilence,
			RemoveFillerWords:   req.Options.RemoveFillerWords,
			Language:            req.Options.Language,
			DetectLanguage:      req.Options.DetectLanguage,
		},
		CutStyle:  cmp.Or(req.Options.CutStyle, trimia.DefaultCutStyle),
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.store.addJob(job)

	go s.runAnalysis(context.Background(), job.ID)
	writeJSON(w, http.StatusAccepted, job)
}

func (s *Server) handleListJobs(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, listJobsResponse{Jobs: s.store.listJobs()})
}

func (s *Server) handleGetJob(w http.ResponseWriter, _ *http.Request, job *jobRecord) {
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) runAnalysis(ctx context.Context, jobID string) {
	s.store.trackJob(jobID, func(job *jobRecord) {
		job.Status = statusRunning
		job.Phase = phaseProbingInput
	})

	result, err := s.analyze(ctx, jobID)
	s.store.updateJob(jobID, func(job *jobRecord) {
		job.Progress = 100
		if err != nil {
			job.Status = statusFailed
			job.Phase = phaseFailed
			job.Error = err.Error()
			return
		}
		job.Status = statusAwaitingConfirmation
		job.Phase = phaseAnalysisComplete
		job.Analysis = &analysisResponse{
			InputDurationSeconds:           result.InputDurationSeconds,
			EstimatedOutputDurationSeconds: result.EstimatedOutputDurationSeconds,
			EstimatedRemovedSeconds:        result.EstimatedRemovedSeconds,
			EstimatedRemovedPercent:        result.EstimatedRemovedPercent,
			OriginalTranscript:             result.OriginalTranscript,
			CleanTranscript:                result.CleanTranscript,
			SegmentsURL:                    "/api/jobs/" + jobID + "/segments",
		}
		job.Segments = toSegmentResponses(result.Segments, string(result.TranscriberProvider))
		job.Version = 1
	})
}

func (s *Server) analyze(ctx context.Context, jobID string) (*trimia.AnalysisResult, error) {
	job, ok := s.store.lookupJob(jobID)
	if !ok {
		return nil, notFound("job not found")
	}
	media, err := s.waitForAudio(ctx, job.MediaID)
	if err != nil {
		return nil, err
	}

	cuts := job.cuts()
	return trimia.Analyze(ctx, trimia.AnalyzeOptions{
		InputPath:           media.Path,
		AudioPath:           media.AudioPath,
		Transcriber:         s.transcriber,
		TranscriberProvider: job.Options.TranscriberProvider,
		RemoveSilence:       job.Options.RemoveSilence,
		RemoveFillerWords:   job.Options.RemoveFillerWords,
		Language:            job.Options.Language,
		DetectLanguage:      job.Options.DetectLanguage,
		Cuts:                &cuts,
		Progress: func(phase string, percent float64) {
			s.store.trackJob(jobID, func(job *jobRecord) {
				job.Phase = apiPhase(phase)
				job.Progress = percent
			})
		},
	})
}

// waitForAudio waits until the audio of an upload is extracted.
func (s *Server) waitForAudio(ctx context.Context, mediaID string) (*mediaRecord, error) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		media, ok := s.store.lookupMedia(mediaID)
		if !ok {
			return nil, notFound("media not found")
		}
		switch media.AudioStatus {
		case audioReady:
			return media, nil
		case audioFailed:
			return nil, errors.New(cmp.Or(media.AudioError, "audio extraction failed"))
		}

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}
