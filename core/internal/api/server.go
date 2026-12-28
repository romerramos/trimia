package api

import (
	"cmp"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"romerramos/trimia/internal/transcription"
)

type Server struct {
	transcriber         transcription.Transcriber
	transcriberProvider transcription.Provider
	store               *store
	uploadTokenSecret   string
	allowedOrigin       string
	maxUploadBytes      int64
	logger              *logger
}

type Options struct {
	Transcriber         transcription.Transcriber
	TranscriberProvider transcription.Provider
	DataDir             string
	UploadTokenSecret   string
	AllowedOrigin       string
	MaxUploadBytes      int64
	LogFormat           LogFormat
}

const defaultMaxUploadBytes int64 = 5 * 1024 * 1024 * 1024

func NewServer(opts Options) (*Server, error) {
	if opts.Transcriber == nil {
		return nil, errors.New("transcriber is required")
	}

	dataDir := opts.DataDir
	if dataDir == "" {
		dataDir = filepath.Join(os.TempDir(), "trimia-api")
	}

	maxUploadBytes := opts.MaxUploadBytes
	if maxUploadBytes <= 0 {
		maxUploadBytes = defaultMaxUploadBytes
	}

	logger := newLogger(opts.LogFormat, os.Stdout)
	store, err := newStore(dataDir, logger)
	if err != nil {
		return nil, err
	}

	return &Server{
		transcriber:         opts.Transcriber,
		transcriberProvider: transcription.ProviderOrDefault(opts.TranscriberProvider),
		store:               store,
		uploadTokenSecret:   opts.UploadTokenSecret,
		allowedOrigin:       cmp.Or(opts.AllowedOrigin, "*"),
		maxUploadBytes:      maxUploadBytes,
		logger:              logger,
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/media", s.handleUpload)
	mux.HandleFunc("GET /api/media/{mediaID}", s.withMedia(s.handleGetMedia))
	mux.HandleFunc("GET /api/media/{mediaID}/source", s.withMedia(s.handleMediaSource))
	mux.HandleFunc("GET /api/media/{mediaID}/preview", s.withMedia(s.handleMediaPreview))
	mux.HandleFunc("GET /api/media/{mediaID}/waveform", s.withMedia(s.handleMediaWaveform))
	mux.HandleFunc("GET /api/jobs", s.handleListJobs)
	mux.HandleFunc("POST /api/jobs", s.handleCreateJob)
	mux.HandleFunc("GET /api/jobs/{jobID}", s.withJob(s.handleGetJob))
	mux.HandleFunc("GET /api/jobs/{jobID}/segments", s.withJob(s.handleGetSegments))
	mux.HandleFunc("PUT /api/jobs/{jobID}/segments", s.handleUpdateSegments)
	mux.HandleFunc("GET /api/jobs/{jobID}/render", s.withJob(s.handleGetRender))
	mux.HandleFunc("POST /api/jobs/{jobID}/render", s.handleCreateRender)
	mux.HandleFunc("GET /api/jobs/{jobID}/download", s.withJob(s.handleDownload))
	return s.logRequests(s.cors(mux))
}

// withMedia passes the media in the request path to handler, or answers 404.
func (s *Server) withMedia(handler func(http.ResponseWriter, *http.Request, *mediaRecord)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		media, ok := s.store.lookupMedia(r.PathValue("mediaID"))
		if !ok {
			writeError(w, http.StatusNotFound, "media not found", nil)
			return
		}
		handler(w, r, media)
	}
}

// withJob passes the job in the request path to handler, or answers 404.
func (s *Server) withJob(handler func(http.ResponseWriter, *http.Request, *jobRecord)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		job, ok := s.store.lookupJob(r.PathValue("jobID"))
		if !ok {
			writeError(w, http.StatusNotFound, "job not found", nil)
			return
		}
		handler(w, r, job)
	}
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", s.allowedOrigin)
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Vary", "Origin")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *loggingResponseWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		wrapped := &loggingResponseWriter{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(wrapped, r)
		s.logger.Request(r.Method, r.URL.Path, wrapped.status, time.Since(started))
	})
}

func (s *Server) DataDir() string {
	return s.store.dataDir
}

func (s *Server) UploadsDir() string {
	return filepath.Join(s.store.dataDir, uploadsDir)
}

func (s *Server) MaxUploadBytes() int64 {
	return s.maxUploadBytes
}

func (s *Server) UploadAuthEnabled() bool {
	return s.uploadTokenSecret != ""
}

func (s *Server) AllowedOrigin() string {
	return s.allowedOrigin
}
