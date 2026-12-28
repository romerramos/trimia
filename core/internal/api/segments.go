package api

import (
	"net/http"

	"romerramos/trimia/internal/trimia"
	"romerramos/trimia/pkg/ffmpeg"
)

func (s *Server) handleGetSegments(w http.ResponseWriter, _ *http.Request, job *jobRecord) {
	if !job.editable() && job.Status != statusRendering {
		writeError(w, http.StatusConflict, "segments are not ready", nil)
		return
	}
	segments := normalizeSegments(job.Segments)
	writeJSON(w, http.StatusOK, segmentsResponse{
		JobID:       job.ID,
		Version:     job.Version,
		Segments:    segments,
		FillerWords: fillerWords(segments),
		CutStyle:    job.cutStyleName(),
		CutStyles:   trimia.CutStyles,
		Pieces:      toPieceResponses(jobPieces(segments, job.cuts())),
	})
}

func (s *Server) handleUpdateSegments(w http.ResponseWriter, r *http.Request) {
	var req updateSegmentsRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "decode request", err)
		return
	}
	resp, err := s.updateSegments(r.PathValue("jobID"), req)
	if err != nil {
		writeRequestError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) updateSegments(jobID string, req updateSegmentsRequest) (*updateSegmentsResponse, error) {
	segments := normalizeSegments(req.Segments)
	if len(segments) == 0 {
		return nil, badRequest("segments are required")
	}
	if _, err := trimia.CutStyleSettings(req.CutStyle); err != nil {
		return nil, badRequest(err.Error())
	}

	s.store.mu.Lock()
	defer s.store.mu.Unlock()

	job, ok := s.store.jobs[jobID]
	if !ok {
		return nil, notFound("job not found")
	}
	if !job.editable() {
		return nil, conflict("job is not awaiting confirmation")
	}
	if req.BaseVersion != job.Version {
		return nil, conflict("segment version conflict")
	}

	if req.CutStyle != "" {
		job.CutStyle = req.CutStyle
	}
	job.Segments = segments
	job.Version++
	job.Status = statusAwaitingConfirmation

	// The estimates follow the edit. The analysis is replaced, not changed,
	// because copies of the job share it.
	pieces := jobPieces(segments, job.cuts())
	analysis := *job.Analysis
	analysis.EstimatedOutputDurationSeconds = ffmpeg.TotalDuration(pieces)
	analysis.EstimatedRemovedSeconds, analysis.EstimatedRemovedPercent = trimia.Removed(analysis.InputDurationSeconds, analysis.EstimatedOutputDurationSeconds)
	job.Analysis = &analysis
	s.store.touchLocked(job)

	resp := &updateSegmentsResponse{JobID: job.ID, Version: job.Version, Status: job.Status, CutStyle: job.cutStyleName(), Pieces: toPieceResponses(pieces)}
	resp.Summary.IncludedSegments = countIncluded(segments)
	resp.Summary.EstimatedOutputDurationSeconds = analysis.EstimatedOutputDurationSeconds
	resp.Summary.EstimatedRemovedSeconds = analysis.EstimatedRemovedSeconds
	resp.Summary.EstimatedRemovedPercent = analysis.EstimatedRemovedPercent
	return resp, nil
}

func normalizeSegments(segments []segmentResponse) []segmentResponse {
	return trimia.NormalizeSegments(segments, func(s *segmentResponse) (*float64, *float64) { return &s.Start, &s.End })
}
