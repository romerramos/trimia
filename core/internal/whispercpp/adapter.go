package whispercpp

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"romerramos/trimia/internal/transcription"
)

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
	result := &transcription.Transcription{Provider: transcription.ProviderWhisperCPP}
	if response == nil {
		return result
	}

	segments := make([]transcription.Segment, 0, len(response.Transcription))
	allWords := make([]transcription.Word, 0)
	for _, item := range response.Transcription {
		text := strings.TrimSpace(item.Text)
		words := tokensToWords(item.Tokens)
		if text == "" && len(words) == 0 {
			continue
		}

		segment := transcription.Segment{
			Text:  text,
			Start: millisecondsToSeconds(item.Offsets.From),
			End:   millisecondsToSeconds(item.Offsets.To),
			Words: words,
		}
		segments = append(segments, segment)
		allWords = append(allWords, words...)
	}

	result.Words = allWords
	result.FillerWords = transcription.FillerWords(allWords)
	result.OriginalTranscript = strings.TrimSpace(joinSegmentText(segments))
	cleanWords := transcription.NonFillerWords(allWords)
	result.CleanTranscript = transcription.JoinWords(cleanWords)
	result.Segments = cleanSegments(segments)
	return result
}

// tokensToWords joins whisper's tokens into words. A token that starts with a
// space begins a new word; the others, and closing punctuation, continue the
// previous one.
func tokensToWords(tokens []Token) []transcription.Word {
	words := make([]transcription.Word, 0, len(tokens))
	for _, token := range tokens {
		text := strings.TrimSpace(token.Text)
		if text == "" || isSpecialToken(text) {
			continue
		}

		bare := strings.TrimFunc(text, unicode.IsPunct)
		startsWord := len(words) == 0 || startsWithSpace(token.Text)
		if bare == "" {
			// Opening punctuation such as "¿" belongs to the word after it.
			startsWord = isOpeningPunctuation(text) && startsWord
			if len(words) == 0 && !startsWord {
				continue
			}
		}

		if startsWord {
			words = append(words, transcription.Word{
				Word:           bare,
				PunctuatedWord: text,
				Start:          millisecondsToSeconds(token.Offsets.From),
				End:            millisecondsToSeconds(token.Offsets.To),
				Confidence:     token.P,
			})
			continue
		}

		word := &words[len(words)-1]
		word.Word += bare
		word.PunctuatedWord += text
		word.End = millisecondsToSeconds(token.Offsets.To)
		word.Confidence = min(word.Confidence, token.P)
	}

	// Punctuation that no word followed.
	return slices.DeleteFunc(words, func(word transcription.Word) bool { return word.Word == "" })
}

func isOpeningPunctuation(text string) bool {
	return strings.Trim(text, "¿¡([{«“") == ""
}

func startsWithSpace(text string) bool {
	for _, r := range text {
		return unicode.IsSpace(r)
	}
	return false
}

func cleanSegments(segments []transcription.Segment) []transcription.Segment {
	words := make([]transcription.Word, 0)
	for _, segment := range segments {
		words = append(words, transcription.NonFillerWords(segment.Words)...)
	}
	return transcription.SegmentWords(words)
}

func joinSegmentText(segments []transcription.Segment) string {
	parts := make([]string, 0, len(segments))
	for _, segment := range segments {
		if segment.Text != "" {
			parts = append(parts, segment.Text)
		}
	}
	return strings.Join(parts, " ")
}

func isSpecialToken(text string) bool {
	return strings.HasPrefix(text, "[_") && strings.HasSuffix(text, "]")
}

func millisecondsToSeconds(value int) float64 {
	return float64(value) / 1000
}
