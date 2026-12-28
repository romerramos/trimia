package whispercpp

import (
	"reflect"
	"testing"

	"romerramos/trimia/internal/transcription"
)

func TestTranscribeArgsUsesAutoLanguageWhenDetecting(t *testing.T) {
	args := transcribeArgs("model.bin", TranscribeOptions{AudioPath: "audio.wav", DetectLanguage: true}, "out/transcript", "")
	want := []string{"-m", "model.bin", "-f", "audio.wav", "-l", "auto", "-oj", "-ojf", "-of", "out/transcript", "-np", "--prompt", fillerPromptNeutral}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestTranscribeArgsPicksFillerPromptByLanguage(t *testing.T) {
	cases := []struct {
		name     string
		language string
		override string
		want     string
	}{
		{name: "spanish", language: "es", want: fillerPromptSpanish},
		{name: "english", language: "en", want: fillerPromptEnglish},
		{name: "override", language: "es", override: "Custom prompt.", want: "Custom prompt."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := transcribeArgs("model.bin", TranscribeOptions{AudioPath: "audio.wav", Language: tc.language}, "out/transcript", tc.override)
			if got := args[len(args)-1]; got != tc.want {
				t.Fatalf("prompt = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTranscribeArgsOmitsPromptWhenDisabled(t *testing.T) {
	args := transcribeArgs("model.bin", TranscribeOptions{AudioPath: "audio.wav", Language: "es"}, "out/transcript", "-")
	for _, arg := range args {
		if arg == "--prompt" {
			t.Fatalf("args = %#v, want no prompt", args)
		}
	}
}

func TestToTranscriptionMergesSubwordTokens(t *testing.T) {
	response := &TranscriptionResponse{Transcription: []TranscriptionItem{{
		Offsets: Offsets{From: 2697370, To: 2697900},
		Text:    " módulo.",
		Tokens: []Token{
			{Text: " m", Offsets: Offsets{From: 2697370, To: 2697410}, P: 0.16},
			{Text: "ód", Offsets: Offsets{From: 2697410, To: 2697560}, P: 0.84},
			{Text: "ulo", Offsets: Offsets{From: 2697590, To: 2697770}, P: 0.99},
			{Text: ".", Offsets: Offsets{From: 2697770, To: 2697900}, P: 0.97},
		},
	}}}

	result := ToTranscription(response)
	if len(result.Segments) != 1 || len(result.Segments[0].Words) != 1 {
		t.Fatalf("segments = %#v", result.Segments)
	}
	word := result.Segments[0].Words[0]
	if word.Word != "módulo" || word.PunctuatedWord != "módulo." {
		t.Fatalf("word = %#v", word)
	}
	if word.Start != 2697.37 || word.End != 2697.9 || word.Confidence != 0.16 {
		t.Fatalf("word timing/confidence = %#v", word)
	}
}

func TestToTranscriptionConvertsSegmentsAndWords(t *testing.T) {
	response := &TranscriptionResponse{Transcription: []TranscriptionItem{{
		Offsets: Offsets{From: 0, To: 10320},
		Text:    " vamos a hablar del mindset,",
		Tokens: []Token{
			{Text: "[_BEG_]", Offsets: Offsets{From: 0, To: 0}, P: 0.7},
			{Text: " vamos", Offsets: Offsets{From: 680, To: 680}, P: 0.42},
			{Text: " a", Offsets: Offsets{From: 720, To: 800}, P: 0.96},
			{Text: " hablar", Offsets: Offsets{From: 820, To: 1620}, P: 0.99},
			{Text: " del", Offsets: Offsets{From: 1620, To: 1900}, P: 0.98},
			{Text: " mindset", Offsets: Offsets{From: 2170, To: 3000}, P: 0.87},
			{Text: ",", Offsets: Offsets{From: 3000, To: 3070}, P: 0.71},
		},
	}}}

	result := ToTranscription(response)
	if result.Provider != transcription.ProviderWhisperCPP {
		t.Fatalf("provider = %q, want %q", result.Provider, transcription.ProviderWhisperCPP)
	}
	if result.OriginalTranscript != "vamos a hablar del mindset," {
		t.Fatalf("original transcript = %q", result.OriginalTranscript)
	}
	if len(result.Segments) != 1 {
		t.Fatalf("segments len = %d, want 1", len(result.Segments))
	}

	segment := result.Segments[0]
	if segment.Start != 0.68 || segment.End != 3.07 {
		t.Fatalf("segment timing = %.2f-%.2f, want 0.68-3.07", segment.Start, segment.End)
	}
	if len(segment.Words) != 5 {
		t.Fatalf("words len = %d, want 5: %#v", len(segment.Words), segment.Words)
	}

	word := segment.Words[4]
	if word.Word != "mindset" || word.PunctuatedWord != "mindset," {
		t.Fatalf("punctuated word = %#v", word)
	}
	if word.Start != 2.17 || word.End != 3.07 || word.Confidence != 0.71 {
		t.Fatalf("merged word timing/confidence = %#v", word)
	}
}

func TestToTranscriptionSplitsSegmentsOnWordGaps(t *testing.T) {
	response := &TranscriptionResponse{Transcription: []TranscriptionItem{{
		Offsets: Offsets{From: 0, To: 2400},
		Text:    " Hello world. Next phrase.",
		Tokens: []Token{
			{Text: " Hello", Offsets: Offsets{From: 100, To: 500}, P: 0.99},
			{Text: " world", Offsets: Offsets{From: 600, To: 900}, P: 0.98},
			{Text: ".", Offsets: Offsets{From: 900, To: 960}, P: 0.97},
			{Text: " Next", Offsets: Offsets{From: 1500, To: 1900}, P: 0.96},
			{Text: " phrase", Offsets: Offsets{From: 1950, To: 2300}, P: 0.95},
			{Text: ".", Offsets: Offsets{From: 2300, To: 2400}, P: 0.94},
		},
	}}}

	result := ToTranscription(response)
	if len(result.Segments) != 2 {
		t.Fatalf("segments len = %d, want 2: %#v", len(result.Segments), result.Segments)
	}
	if result.Segments[0].Text != "Hello world." || result.Segments[0].Start != 0.1 || result.Segments[0].End != 0.96 {
		t.Fatalf("first segment = %#v", result.Segments[0])
	}
	if result.Segments[1].Text != "Next phrase." || result.Segments[1].Start != 1.5 || result.Segments[1].End != 2.4 {
		t.Fatalf("second segment = %#v", result.Segments[1])
	}
	if len(result.Segments[0].Words) != 2 || len(result.Segments[1].Words) != 2 {
		t.Fatalf("segment words = %#v %#v", result.Segments[0].Words, result.Segments[1].Words)
	}
}

func TestToTranscriptionSplitsLongSegmentsAfterSentence(t *testing.T) {
	response := &TranscriptionResponse{Transcription: []TranscriptionItem{{
		Offsets: Offsets{From: 0, To: 3500},
		Text:    " One sentence. Another sentence.",
		Tokens: []Token{
			{Text: " One", Offsets: Offsets{From: 0, To: 900}, P: 0.99},
			{Text: " sentence", Offsets: Offsets{From: 1000, To: 2100}, P: 0.98},
			{Text: ".", Offsets: Offsets{From: 2100, To: 2150}, P: 0.97},
			{Text: " Another", Offsets: Offsets{From: 2200, To: 2800}, P: 0.96},
			{Text: " sentence", Offsets: Offsets{From: 2900, To: 3400}, P: 0.95},
			{Text: ".", Offsets: Offsets{From: 3400, To: 3500}, P: 0.94},
		},
	}}}

	result := ToTranscription(response)
	if len(result.Segments) != 2 {
		t.Fatalf("segments len = %d, want 2: %#v", len(result.Segments), result.Segments)
	}
}

func TestToTranscriptionRemovesKnownFillers(t *testing.T) {
	response := &TranscriptionResponse{Transcription: []TranscriptionItem{{
		Offsets: Offsets{From: 100, To: 1200},
		Text:    " um Hello world.",
		Tokens: []Token{
			{Text: " um", Offsets: Offsets{From: 100, To: 200}, P: 0.99},
			{Text: " Hello", Offsets: Offsets{From: 300, To: 700}, P: 0.98},
			{Text: " world", Offsets: Offsets{From: 800, To: 1100}, P: 0.97},
			{Text: ".", Offsets: Offsets{From: 1100, To: 1200}, P: 0.96},
		},
	}}}

	result := ToTranscription(response)
	if result.CleanTranscript != "Hello world." {
		t.Fatalf("clean transcript = %q, want Hello world.", result.CleanTranscript)
	}
	if len(result.FillerWords) != 1 || result.FillerWords[0].Word != "um" {
		t.Fatalf("filler words = %#v", result.FillerWords)
	}
}

func TestToTranscriptionKeepsOpeningPunctuationWithNextWord(t *testing.T) {
	response := &TranscriptionResponse{Transcription: []TranscriptionItem{{
		Text: " Hola ¿Qué tal?",
		Tokens: []Token{
			{Text: " Hola", Offsets: Offsets{From: 100, To: 500}, P: 0.9},
			{Text: " ¿", Offsets: Offsets{From: 500, To: 520}, P: 0.9},
			{Text: "Qu", Offsets: Offsets{From: 520, To: 600}, P: 0.9},
			{Text: "é", Offsets: Offsets{From: 600, To: 700}, P: 0.9},
			{Text: " tal", Offsets: Offsets{From: 700, To: 900}, P: 0.9},
			{Text: "?", Offsets: Offsets{From: 900, To: 920}, P: 0.9},
		},
	}}}

	words := ToTranscription(response).Words
	if len(words) != 3 {
		t.Fatalf("words = %#v, want Hola, ¿Qué and tal?", words)
	}
	if words[0].PunctuatedWord != "Hola" || words[1].Word != "Qué" || words[1].PunctuatedWord != "¿Qué" || words[1].Start != 0.5 {
		t.Fatalf("words = %#v", words)
	}
}
