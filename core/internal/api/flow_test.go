package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"romerramos/trimia/internal/transcription"
)

type wordsTranscriber struct{ words []transcription.Word }

func (t wordsTranscriber) Transcribe(context.Context, transcription.TranscribeOptions) (*transcription.Transcription, error) {
	return &transcription.Transcription{
		Provider: transcription.ProviderWhisperCPP,
		Words:    t.words,
		Segments: transcription.SegmentWords(t.words),
	}, nil
}

// request sends a request to handler and decodes a JSON answer into target.
func request(t *testing.T, handler http.Handler, method, path string, body, target any, wantStatus int) {
	t.Helper()
	var contents []byte
	if body != nil {
		contents, _ = json.Marshal(body)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(method, path, bytes.NewReader(contents)))
	if rec.Code != wantStatus {
		t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body, wantStatus)
	}
	if target != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), target); err != nil {
			t.Fatal(err)
		}
	}
}

func upload(t *testing.T, handler http.Handler, contents []byte) *httptest.ResponseRecorder {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "demo.mp4")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write(contents)
	form.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/media", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func waitForJob(t *testing.T, handler http.Handler, jobID string, done func(jobRecord) bool) jobRecord {
	t.Helper()
	for range 300 {
		var job jobRecord
		request(t, handler, http.MethodGet, "/api/jobs/"+jobID, nil, &job, http.StatusOK)
		if job.Status == statusFailed || (job.Render != nil && job.Render.Status == statusFailed) {
			t.Fatalf("job failed: %+v render: %+v", job, job.Render)
		}
		if done(job) {
			return job
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the job")
	return jobRecord{}
}

// TestUploadAnalyzeEditRenderDownload runs the whole flow with real ffmpeg.
func TestUploadAnalyzeEditRenderDownload(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " is not installed")
		}
	}
	input := filepath.Join(t.TempDir(), "demo.mp4")
	// Two seconds of tone, two of silence, two of tone.
	if output, err := exec.Command("ffmpeg", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=d=6:s=160x120:r=10",
		"-f", "lavfi", "-i", "aevalsrc='if(between(t,2,4),0,0.5*sin(2764*t))':d=6",
		"-pix_fmt", "yuv420p", input).CombinedOutput(); err != nil {
		t.Fatalf("create input: %v %s", err, output)
	}
	video, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}

	server, err := NewServer(Options{DataDir: t.TempDir(), Transcriber: wordsTranscriber{words: []transcription.Word{
		{Word: "hello", Start: 0.1, End: 1.9},
		{Word: "world", Start: 4.1, End: 5.9},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()

	rec := upload(t, handler, video)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	var media mediaRecord
	if err := json.Unmarshal(rec.Body.Bytes(), &media); err != nil {
		t.Fatal(err)
	}

	var job jobRecord
	request(t, handler, http.MethodPost, "/api/jobs", createJobRequest{MediaID: media.ID}, &job, http.StatusAccepted)
	job = waitForJob(t, handler, job.ID, func(job jobRecord) bool { return job.Status == statusAwaitingConfirmation })
	before := job.Analysis.EstimatedOutputDurationSeconds

	var segments segmentsResponse
	request(t, handler, http.MethodGet, "/api/jobs/"+job.ID+"/segments", nil, &segments, http.StatusOK)
	if len(segments.Segments) != 2 {
		t.Fatalf("segments = %+v", segments.Segments)
	}

	// Leaving a segment out updates the job's estimates too.
	segments.Segments[1].Included = false
	request(t, handler, http.MethodPut, "/api/jobs/"+job.ID+"/segments", updateSegmentsRequest{BaseVersion: 1, Segments: segments.Segments}, nil, http.StatusOK)
	request(t, handler, http.MethodGet, "/api/jobs/"+job.ID, nil, &job, http.StatusOK)
	if after := job.Analysis.EstimatedOutputDurationSeconds; after >= before {
		t.Fatalf("estimated output = %.2f after removing a segment, was %.2f", after, before)
	}

	render := renderRequest{SegmentVersion: 1}
	render.RenderOptions.Encoder = "x264"
	request(t, handler, http.MethodPost, "/api/jobs/"+job.ID+"/render", render, nil, http.StatusConflict)
	render.SegmentVersion = 2
	request(t, handler, http.MethodPost, "/api/jobs/"+job.ID+"/render", render, nil, http.StatusAccepted)
	job = waitForJob(t, handler, job.ID, func(job jobRecord) bool { return job.Status == statusCompleted })
	if got := job.Render.Result.OutputDurationSeconds; got < 1.5 || got > 2.5 {
		t.Fatalf("output duration = %.2f, want about 2", got)
	}
	request(t, handler, http.MethodGet, job.Render.Result.DownloadURL, nil, nil, http.StatusOK)

	// Let the waveform finish before the data directory is removed.
	for range 100 {
		if media, _ := server.store.lookupMedia(media.ID); media.WaveformStatus != waveformGenerating {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("timed out waiting for the waveform")
}

func TestRejectedUploadIsRemoved(t *testing.T) {
	server, err := NewServer(Options{Transcriber: stubTranscriber{}, DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if rec := upload(t, server.Handler(), []byte("not a video")); rec.Code != http.StatusBadRequest {
		t.Fatalf("upload = %d %s, want 400", rec.Code, rec.Body)
	}
	files, err := os.ReadDir(server.UploadsDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("uploads = %v, want none", files)
	}
}

func TestInterruptedRenderKeepsJobEditable(t *testing.T) {
	// The second job was stored by a version that failed the whole job.
	contents := `{"media": {}, "jobs": {
		"job_new": {"jobId": "job_new", "status": "rendering", "version": 3, "options": {"inputPath": "x", "removeSilence": true},
			"segments": [{"id": "a", "start": 0, "end": 1, "included": true}], "render": {"renderId": "rnd", "status": "running"}},
		"job_old": {"jobId": "job_old", "status": "failed", "phase": "failed", "error": "render interrupted by server restart", "version": 1, "options": {},
			"segments": [{"id": "a", "start": 0, "end": 1, "included": true}], "render": {"renderId": "rnd", "status": "failed"}}
	}}`
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, "store.json"), []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
	server, err := NewServer(Options{Transcriber: stubTranscriber{}, DataDir: dataDir})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"job_new", "job_old"} {
		job, _ := server.store.lookupJob(id)
		if !job.editable() || job.Error != "" || job.Render.Status != statusFailed || len(job.Segments) != 1 {
			t.Fatalf("%s = %+v, render %+v", id, job, job.Render)
		}
	}
	if job, _ := server.store.lookupJob("job_new"); job.Version != 3 || !job.Options.RemoveSilence {
		t.Fatalf("restored job = %+v", job)
	}
}

func TestListJobsSortsByTime(t *testing.T) {
	server, err := NewServer(Options{Transcriber: stubTranscriber{}, DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	// As text, "…:05Z" sorts after "…:05.5Z".
	second := time.Date(2026, 1, 1, 0, 0, 5, 0, time.UTC)
	server.store.jobs["old"] = &jobRecord{ID: "old", UpdatedAt: second}
	server.store.jobs["new"] = &jobRecord{ID: "new", UpdatedAt: second.Add(500 * time.Millisecond)}

	if jobs := server.store.listJobs(); jobs[0].ID != "new" {
		t.Fatalf("first job = %q, want new", jobs[0].ID)
	}
}
