package crisperwhisper

import (
	"context"
	"strings"
	"unicode"

	"romerramos/trimia/internal/transcription"
)

const Provider = transcription.ProviderCrisperWhisper

type Transcriber struct {
	client Client
}

func NewTranscriber(opts Options) Transcriber {
	return Transcriber{client: NewClient(opts)}
}

func (t Transcriber) Transcribe(ctx context.Context, opts transcription.TranscribeOptions) (*transcription.Transcription, error) {
	response, err := t.client.Transcribe(ctx, TranscribeOptions{
		AudioPath:      opts.AudioPath,
		Language:       opts.Language,
		DetectLanguage: opts.DetectLanguage,
	})
	if err != nil {
		return nil, err
	}

	return ToTranscription(response), nil
}

func ToTranscription(response *TranscriptionResponse) *transcription.Transcription {
	result := &transcription.Transcription{Provider: Provider}
	if response == nil {
		return result
	}

	words := make([]transcription.Word, 0, len(response.Words))
	for _, item := range response.Words {
		if word, ok := toWord(item); ok {
			words = append(words, word)
		}
	}

	result.Words = words
	result.FillerWords = transcription.FillerWords(words)
	result.OriginalTranscript = transcription.JoinWords(words)
	result.CleanTranscript = transcription.JoinWords(transcription.NonFillerWords(words))
	result.Segments = transcription.SegmentWords(transcription.NonFillerWords(words))
	result.Metadata.Duration = response.Duration
	return result
}

// toWord converts a CrisperWhisper word. Verbatim mode marks hesitations as
// bracketed tags like "[UM]"; those become plain lowercase words ("um") so
// they read naturally in the transcript and match the filler list.
func toWord(item Word) (transcription.Word, bool) {
	text := strings.TrimSpace(item.Word)
	if strings.HasPrefix(text, "[") && strings.HasSuffix(text, "]") {
		text = strings.ToLower(strings.Trim(text, "[]"))
	}

	bare := strings.TrimFunc(text, unicode.IsPunct)
	if bare == "" {
		return transcription.Word{}, false
	}

	return transcription.Word{
		Word:           bare,
		PunctuatedWord: text,
		Start:          item.Start,
		End:            item.End,
		Confidence:     1,
	}, true
}
