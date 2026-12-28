package crisperwhisper

import (
	"reflect"
	"testing"

	"romerramos/trimia/internal/transcription"
)

func TestTranscribeArgs(t *testing.T) {
	opts := NewClient(Options{Model: "turbo", Device: DeviceCUDA}).opts

	args := transcribeArgs(opts, TranscribeOptions{AudioPath: "audio.wav", Language: "es"}, "out.json")
	want := []string{"--model", "turbo", "--device", "cuda", "--audio", "audio.wav", "--output", "out.json", "--language", "es"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}

	args = transcribeArgs(opts, TranscribeOptions{AudioPath: "audio.wav", DetectLanguage: true}, "out.json")
	want = []string{"--model", "turbo", "--device", "cuda", "--audio", "audio.wav", "--output", "out.json"}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("detect args = %#v, want %#v", args, want)
	}
}

func TestToTranscriptionKeepsFillersOutOfSegments(t *testing.T) {
	response := &TranscriptionResponse{Duration: 3, Words: []Word{
		{Word: "[UM]", Start: 0.1, End: 0.4},
		{Word: "Hola", Start: 0.5, End: 0.8},
		{Word: "a", Start: 0.85, End: 0.9},
		{Word: "todos.", Start: 0.95, End: 1.3},
		{Word: "[EH]", Start: 1.4, End: 1.6},
		{Word: "Vamos.", Start: 2.2, End: 2.6},
	}}

	result := ToTranscription(response)
	if result.Provider != transcription.ProviderCrisperWhisper {
		t.Fatalf("provider = %q", result.Provider)
	}
	if result.OriginalTranscript != "um Hola a todos. eh Vamos." {
		t.Fatalf("original transcript = %q", result.OriginalTranscript)
	}
	if result.CleanTranscript != "Hola a todos. Vamos." {
		t.Fatalf("clean transcript = %q", result.CleanTranscript)
	}
	if len(result.FillerWords) != 2 || result.FillerWords[0].Word != "um" || result.FillerWords[1].Word != "eh" {
		t.Fatalf("filler words = %#v", result.FillerWords)
	}
	if len(result.Segments) != 2 {
		t.Fatalf("segments = %#v, want 2", result.Segments)
	}
	if result.Segments[0].Text != "Hola a todos." || result.Segments[0].Start != 0.5 || result.Segments[0].End != 1.3 {
		t.Fatalf("first segment = %#v", result.Segments[0])
	}
	if result.Segments[1].Text != "Vamos." || result.Segments[1].Start != 2.2 {
		t.Fatalf("second segment = %#v", result.Segments[1])
	}
}
