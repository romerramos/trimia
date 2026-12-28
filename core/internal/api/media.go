package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"romerramos/trimia/pkg/ffmpeg"
)

func (s *Server) handleUpload(w http.ResponseWriter, r *http.Request) {
	if ok, reason := s.authorizeUpload(r); !ok {
		s.logger.UploadRejected(reason)
		writeError(w, http.StatusUnauthorized, "invalid upload token", nil)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, s.maxUploadBytes)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, http.StatusBadRequest, "parse multipart upload", err)
		return
	}
	file, err := nextFilePart(reader)
	if err != nil {
		writeError(w, http.StatusBadRequest, "read file field", err)
		return
	}
	defer file.Close()

	media := mediaRecord{
		ID:              newID("med"),
		Filename:        filepath.Base(file.FileName()),
		ContentType:     file.Header.Get("Content-Type"),
		Status:          mediaReady,
		PreviewStatus:   previewSkipped,
		PreviewProgress: 100,
		AudioStatus:     audioExtracting,
		WaveformStatus:  waveformGenerating,
		CreatedAt:       time.Now().UTC(),
	}
	createProxy := shouldCreatePreviewProxy(r)
	if createProxy {
		media.Status = previewProxying
		media.PreviewStatus = previewProxying
		media.PreviewProgress = 0
	}
	s.store.setMediaPaths(&media)

	saved := false
	defer func() {
		if !saved {
			_ = os.Remove(media.Path)
		}
	}()

	if media.SizeBytes, err = saveFile(media.Path, file); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "upload too large", err)
			return
		}
		writeError(w, http.StatusInternalServerError, "save upload", err)
		return
	}
	if media.DurationSeconds, err = ffmpeg.ProbeDuration(r.Context(), media.Path); err != nil {
		writeError(w, http.StatusBadRequest, "probe uploaded media", err)
		return
	}

	saved = true
	s.store.addMedia(media)
	s.logger.UploadSaved(media)

	if createProxy {
		go s.runPreviewProxy(context.Background(), media)
	}
	go s.runAudioPreparation(context.Background(), media)
	writeJSON(w, http.StatusCreated, media)
}

func nextFilePart(reader *multipart.Reader) (*multipart.Part, error) {
	for {
		part, err := reader.NextPart()
		if err != nil {
			return nil, err
		}
		if part.FormName() == "file" {
			return part, nil
		}
		_ = part.Close()
	}
}

func saveFile(path string, source io.Reader) (int64, error) {
	file, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	size, copyErr := io.Copy(file, source)
	return size, cmp.Or(copyErr, file.Close())
}

func shouldCreatePreviewProxy(r *http.Request) bool {
	value := r.URL.Query().Get("proxy")
	return value == "1" || value == "true"
}

func (s *Server) handleGetMedia(w http.ResponseWriter, _ *http.Request, media *mediaRecord) {
	writeJSON(w, http.StatusOK, media)
}

func (s *Server) runPreviewProxy(ctx context.Context, media mediaRecord) {
	err := ffmpeg.CreatePreviewProxy(ctx, ffmpeg.PreviewProxyOptions{
		InputPath:  media.Path,
		OutputPath: media.PreviewPath,
		Overwrite:  true,
		Duration:   media.DurationSeconds,
		Progress:   func(percent float64) { s.store.trackPreview(media.ID, percent) },
	})
	s.store.updateMedia(media.ID, func(media *mediaRecord) {
		media.PreviewStatus = previewReady
		if err != nil {
			media.PreviewStatus = previewFailed
			media.PreviewError = err.Error()
		}
		media.Status = media.PreviewStatus
		media.PreviewProgress = 100
	})
}

// runAudioPreparation extracts the audio for the transcription and draws its waveform.
func (s *Server) runAudioPreparation(ctx context.Context, media mediaRecord) {
	err := ffmpeg.ExtractAudio(ctx, ffmpeg.ExtractAudioOptions{
		InputPath:  media.Path,
		OutputPath: media.AudioPath,
		Overwrite:  true,
		Duration:   media.DurationSeconds,
	})
	s.store.updateMedia(media.ID, func(media *mediaRecord) {
		media.AudioStatus = audioReady
		if err != nil {
			media.AudioStatus = audioFailed
			media.AudioError = err.Error()
			media.WaveformStatus = waveformFailed
			media.WaveformError = "audio extraction failed: " + err.Error()
		}
	})
	if err != nil {
		return
	}

	err = generateWaveform(ctx, media)
	s.store.updateMedia(media.ID, func(media *mediaRecord) {
		media.WaveformStatus = waveformReady
		if err != nil {
			media.WaveformStatus = waveformFailed
			media.WaveformError = err.Error()
		}
	})
}

type waveformResponse struct {
	MediaID          string      `json:"mediaId"`
	DurationSeconds  float64     `json:"durationSeconds"`
	SamplesPerSecond int         `json:"samplesPerSecond"`
	Peaks            [][]float64 `json:"peaks"`
}

func generateWaveform(ctx context.Context, media mediaRecord) error {
	waveform, err := ffmpeg.GenerateWaveform(ctx, ffmpeg.WaveformOptions{InputPath: media.AudioPath})
	if err != nil {
		return err
	}

	contents, err := json.Marshal(waveformResponse{
		MediaID:          media.ID,
		DurationSeconds:  media.DurationSeconds,
		SamplesPerSecond: waveform.SamplesPerSecond,
		Peaks:            waveform.Peaks,
	})
	if err != nil {
		return err
	}
	return os.WriteFile(media.WaveformPath, contents, 0o644)
}

func (s *Server) handleMediaWaveform(w http.ResponseWriter, r *http.Request, media *mediaRecord) {
	if media.WaveformStatus != waveformReady {
		writeError(w, http.StatusConflict, "waveform is not ready", nil)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	http.ServeFile(w, r, media.WaveformPath)
}

func (s *Server) handleMediaSource(w http.ResponseWriter, r *http.Request, media *mediaRecord) {
	if media.ContentType != "" {
		w.Header().Set("Content-Type", media.ContentType)
	}
	http.ServeFile(w, r, media.Path)
}

// handleMediaPreview serves the preview proxy, or the upload when there is none.
func (s *Server) handleMediaPreview(w http.ResponseWriter, r *http.Request, media *mediaRecord) {
	if _, err := os.Stat(media.PreviewPath); media.PreviewPath == "" || err != nil {
		s.handleMediaSource(w, r, media)
		return
	}

	w.Header().Set("Content-Type", "video/mp4")
	http.ServeFile(w, r, media.PreviewPath)
}
