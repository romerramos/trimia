package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"romerramos/trimia/internal/transcription"
)

// Directories below the data directory.
const (
	uploadsDir   = "uploads"
	outputsDir   = "outputs"
	previewsDir  = "previews"
	waveformsDir = "waveforms"
	audioDir     = "audio"
)

const renderInterruptedError = "render interrupted by server restart"

type mediaRecord struct {
	ID              string    `json:"mediaId"`
	Filename        string    `json:"filename"`
	ContentType     string    `json:"contentType"`
	SizeBytes       int64     `json:"sizeBytes"`
	DurationSeconds float64   `json:"durationSeconds"`
	Status          string    `json:"status"`
	PreviewStatus   string    `json:"previewStatus"`
	PreviewProgress float64   `json:"previewProgress"`
	PreviewError    string    `json:"previewError,omitempty"`
	AudioStatus     string    `json:"audioStatus"`
	AudioError      string    `json:"audioError,omitempty"`
	WaveformStatus  string    `json:"waveformStatus"`
	WaveformError   string    `json:"waveformError,omitempty"`
	Path            string    `json:"-"`
	AudioPath       string    `json:"-"`
	PreviewPath     string    `json:"-"`
	WaveformPath    string    `json:"-"`
	CreatedAt       time.Time `json:"createdAt"`
}

type jobRecord struct {
	ID        string            `json:"jobId"`
	MediaID   string            `json:"mediaId"`
	Status    string            `json:"status"`
	Phase     string            `json:"phase"`
	Progress  float64           `json:"progress"`
	Options   jobOptions        `json:"-"`
	CutStyle  string            `json:"cutStyle"`
	Analysis  *analysisResponse `json:"analysis,omitempty"`
	Segments  []segmentResponse `json:"-"`
	Version   int               `json:"-"`
	Error     string            `json:"error,omitempty"`
	Render    *renderRecord     `json:"render,omitempty"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

type jobOptions struct {
	TranscriberProvider transcription.Provider `json:"transcriberProvider,omitempty"`
	RemoveSilence       bool                   `json:"removeSilence"`
	RemoveFillerWords   bool                   `json:"removeFillerWords"`
	Language            string                 `json:"language"`
	DetectLanguage      bool                   `json:"detectLanguage"`
}

type renderRecord struct {
	ID       string                `json:"renderId"`
	JobID    string                `json:"jobId"`
	Status   string                `json:"status"`
	Phase    string                `json:"phase"`
	Progress float64               `json:"progress"`
	Result   *renderResultResponse `json:"result,omitempty"`
	Error    string                `json:"error,omitempty"`
}

// editable reports whether the segments can be changed and rendered. That
// includes rendered jobs, which can be edited and rendered again.
func (j *jobRecord) editable() bool {
	return j.Status == statusAwaitingConfirmation || j.Status == statusCompleted
}

// failRender leaves the edit intact, so it can be fixed and rendered again.
func (j *jobRecord) failRender(message string) {
	j.Status = statusAwaitingConfirmation
	j.Phase = phaseAnalysisComplete
	j.Progress = 100
	j.Error = ""
	j.Render.Status = statusFailed
	j.Render.Phase = phaseFailed
	j.Render.Progress = 100
	j.Render.Error = message
}

func (j *jobRecord) clone() *jobRecord {
	clone := *j
	if j.Render != nil {
		render := *j.Render
		clone.Render = &render
	}
	return &clone
}

// store keeps media and jobs in memory and in store.json. Methods ending in
// Locked need mu to be held.
type store struct {
	mu      sync.RWMutex
	dataDir string
	logger  *logger
	media   map[string]*mediaRecord
	jobs    map[string]*jobRecord
}

func newStore(dataDir string, logger *logger) (*store, error) {
	for _, dir := range []string{uploadsDir, outputsDir, previewsDir, waveformsDir, audioDir} {
		if err := os.MkdirAll(filepath.Join(dataDir, dir), 0o755); err != nil {
			return nil, fmt.Errorf("create data directory: %w", err)
		}
	}

	store := &store{
		dataDir: dataDir,
		logger:  logger,
		media:   make(map[string]*mediaRecord),
		jobs:    make(map[string]*jobRecord),
	}
	if err := store.load(); err != nil {
		return nil, err
	}
	return store, nil
}

type storeSnapshot struct {
	Media map[string]*mediaRecord `json:"media"`
	Jobs  map[string]*jobSnapshot `json:"jobs"`
}

// jobSnapshot adds the fields of a job that the API leaves out.
type jobSnapshot struct {
	jobRecord
	Options  jobOptions        `json:"options"`
	Segments []segmentResponse `json:"segments,omitempty"`
	Version  int               `json:"version"`
}

func (s *store) storePath() string {
	return filepath.Join(s.dataDir, "store.json")
}

func (s *store) outputPath(jobID, filename string) string {
	return filepath.Join(s.dataDir, outputsDir, jobID+"-"+filepath.Base(filename))
}

func (s *store) setMediaPaths(media *mediaRecord) {
	media.Path = filepath.Join(s.dataDir, uploadsDir, media.ID+filepath.Ext(media.Filename))
	media.AudioPath = filepath.Join(s.dataDir, audioDir, media.ID+".wav")
	media.PreviewPath = filepath.Join(s.dataDir, previewsDir, media.ID+".mp4")
	media.WaveformPath = filepath.Join(s.dataDir, waveformsDir, media.ID+".json")
}

func (s *store) load() error {
	contents, err := os.ReadFile(s.storePath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("load store: %w", err)
	}

	var snapshot storeSnapshot
	if err := json.Unmarshal(contents, &snapshot); err != nil {
		return fmt.Errorf("parse store: %w", err)
	}
	for id, media := range snapshot.Media {
		s.setMediaPaths(media)
		s.media[id] = media
	}
	for id, saved := range snapshot.Jobs {
		job := saved.jobRecord
		job.Options = saved.Options
		job.Segments = normalizeSegments(saved.Segments)
		job.Version = saved.Version
		job.CutStyle = job.cutStyleName()
		s.jobs[id] = &job
	}
	s.markInterruptedWorkFailed()
	return nil
}

func (s *store) saveLocked() error {
	snapshot := storeSnapshot{
		Media: s.media,
		Jobs:  make(map[string]*jobSnapshot, len(s.jobs)),
	}
	for id, job := range s.jobs {
		snapshot.Jobs[id] = &jobSnapshot{jobRecord: *job, Options: job.Options, Segments: job.Segments, Version: job.Version}
	}

	contents, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal store: %w", err)
	}
	tempPath := s.storePath() + ".tmp"
	if err := os.WriteFile(tempPath, contents, 0o644); err != nil {
		return fmt.Errorf("write store: %w", err)
	}
	if err := os.Rename(tempPath, s.storePath()); err != nil {
		return fmt.Errorf("replace store: %w", err)
	}
	return nil
}

// persistLocked saves the store. The records stay usable in memory when that
// fails, so the error is only logged.
func (s *store) persistLocked() {
	if err := s.saveLocked(); err != nil {
		s.logger.Error("save store", err)
	}
}

// touchLocked marks a changed job as updated and saves the store.
func (s *store) touchLocked(job *jobRecord) {
	job.UpdatedAt = time.Now().UTC()
	s.persistLocked()
}

func (s *store) markInterruptedWorkFailed() {
	for _, media := range s.media {
		if media.AudioStatus == audioExtracting {
			media.AudioStatus = audioFailed
			media.AudioError = "audio extraction interrupted by server restart"
		}
		if media.WaveformStatus == waveformGenerating {
			media.WaveformStatus = waveformFailed
			media.WaveformError = "waveform generation interrupted by server restart"
		}
		if media.PreviewStatus == previewProxying {
			media.PreviewStatus = previewFailed
			media.PreviewError = "preview generation interrupted by server restart"
			media.Status = previewFailed
		}
	}
	for _, job := range s.jobs {
		if job.Status == statusQueued || job.Status == statusRunning {
			job.Status = statusFailed
			job.Phase = phaseFailed
			job.Progress = 100
			job.Error = "analysis interrupted by server restart"
		}
		// Older versions failed the whole job here, which this also undoes.
		if job.Render != nil && (job.Render.Status == statusQueued || job.Render.Status == statusRunning || job.Error == renderInterruptedError) {
			job.failRender(renderInterruptedError)
		}
	}
}

func (s *store) addMedia(media mediaRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.media[media.ID] = &media
	s.persistLocked()
}

// lookupMedia returns a copy of the record.
func (s *store) lookupMedia(id string) (*mediaRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	media, ok := s.media[id]
	if !ok {
		return nil, false
	}
	clone := *media
	return &clone, true
}

// updateMedia changes a record and saves the store.
func (s *store) updateMedia(id string, change func(*mediaRecord)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if media := s.media[id]; media != nil {
		change(media)
		s.persistLocked()
	}
}

// trackPreview records progress in memory only: it changes many times per
// second and doesn't outlive a restart.
func (s *store) trackPreview(id string, percent float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if media := s.media[id]; media != nil {
		media.PreviewProgress = percent
	}
}

func (s *store) addJob(job jobRecord) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs[job.ID] = &job
	s.persistLocked()
}

// lookupJob returns a copy of the record.
func (s *store) lookupJob(id string) (*jobRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job, ok := s.jobs[id]
	if !ok {
		return nil, false
	}
	return job.clone(), true
}

// listJobs returns copies of all jobs with their media, last updated first.
func (s *store) listJobs() []jobSummaryResponse {
	s.mu.RLock()
	defer s.mu.RUnlock()

	jobs := make([]jobSummaryResponse, 0, len(s.jobs))
	for _, job := range s.jobs {
		summary := jobSummaryResponse{jobRecord: *job.clone()}
		if media := s.media[job.MediaID]; media != nil {
			clone := *media
			summary.Filename = media.Filename
			summary.Media = &clone
		}
		jobs = append(jobs, summary)
	}
	slices.SortFunc(jobs, func(a, b jobSummaryResponse) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	return jobs
}

// updateJob changes a job and saves the store.
func (s *store) updateJob(id string, change func(*jobRecord)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job := s.jobs[id]; job != nil {
		change(job)
		s.touchLocked(job)
	}
}

// trackJob is updateJob for progress: it changes the job in memory only,
// because a restart fails running work anyway.
func (s *store) trackJob(id string, change func(*jobRecord)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if job := s.jobs[id]; job != nil {
		change(job)
		job.UpdatedAt = time.Now().UTC()
	}
}
