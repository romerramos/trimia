package transcription

import (
	"cmp"
	"context"
	"strings"
)

type Provider string

const (
	ProviderDeepgram       Provider = "deepgram"
	ProviderWhisperCPP     Provider = "whispercpp"
	ProviderCrisperWhisper Provider = "crisperwhisper"
)

type Transcriber interface {
	Transcribe(context.Context, TranscribeOptions) (*Transcription, error)
}

type TranscribeOptions struct {
	AudioPath      string
	ContentType    string
	Language       string
	DetectLanguage bool
	FillerWords    bool
	Punctuate      bool
	Utterances     bool
}

type Transcription struct {
	Provider           Provider
	OriginalTranscript string
	CleanTranscript    string
	Words              []Word
	FillerWords        []Word
	Segments           []Segment
	Metadata           Metadata
}

type Metadata struct {
	RequestID string
	Duration  float64
	Channels  int
}

type Segment struct {
	Text  string
	Start float64
	End   float64
	Words []Word
}

type Word struct {
	Word           string
	PunctuatedWord string
	Start          float64
	End            float64
	Confidence     float64
	Speaker        int
}

const (
	defaultSilenceGap         = 0.35
	defaultSentenceMinSeconds = 2.0
	defaultMaxSegmentSeconds  = 12.0
)

// fillerWords holds hesitation sounds with repeated letters collapsed, so
// "ummm" and "ehhh" match "um" and "eh". Lexical fillers such as "este" or
// "o sea" are left out because they are also ordinary words.
var fillerWords = map[string]bool{
	// English
	"uh": true, "um": true, "uhm": true, "er": true, "erm": true,
	"mhm": true, "m-m": true, "uh-uh": true, "uh-huh": true, "nuh-uh": true,
	// Spanish
	"eh": true, "em": true, "ehm": true, "ah": true, "ahm": true,
	// Shared
	"m": true, "hm": true, "mh": true,
}

func IsFillerWord(word string) bool {
	return fillerWords[collapseRepeatedLetters(normalizeWord(word))]
}

func FillerWords(words []Word) []Word {
	fillers := make([]Word, 0)
	for _, word := range words {
		if IsFillerWord(word.Word) {
			fillers = append(fillers, word)
		}
	}

	return fillers
}

func NonFillerWords(words []Word) []Word {
	clean := make([]Word, 0, len(words))
	for _, word := range words {
		if !IsFillerWord(word.Word) {
			clean = append(clean, word)
		}
	}

	return clean
}

func JoinWords(words []Word) string {
	var buffer strings.Builder
	for i, word := range words {
		text := cmp.Or(word.PunctuatedWord, word.Word)

		if i > 0 && !isClosingPunctuation(text) {
			buffer.WriteByte(' ')
		}

		buffer.WriteString(text)
	}

	return strings.TrimSpace(buffer.String())
}

// SegmentWords groups words into segments, splitting on silence gaps, at
// sentence ends once a segment is long enough, and at a maximum length.
func SegmentWords(words []Word) []Segment {
	segments := make([]Segment, 0, len(words))
	if len(words) == 0 {
		return segments
	}

	start := 0
	for i := 1; i < len(words); i++ {
		if shouldSplitSegment(words[start], words[i-1], words[i]) {
			segments = append(segments, SegmentFromWords(words[start:i]))
			start = i
		}
	}
	segments = append(segments, SegmentFromWords(words[start:]))

	return segments
}

func shouldSplitSegment(first Word, previous Word, current Word) bool {
	if current.Start-previous.End >= defaultSilenceGap {
		return true
	}

	duration := previous.End - first.Start
	if duration >= defaultMaxSegmentSeconds {
		return true
	}

	return duration >= defaultSentenceMinSeconds && endsSentence(previous.PunctuatedWord)
}

// SegmentFromWords makes one segment spanning words, which must not be empty.
func SegmentFromWords(words []Word) Segment {
	return Segment{
		Text:  JoinWords(words),
		Start: words[0].Start,
		End:   words[len(words)-1].End,
		Words: words,
	}
}

func endsSentence(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	last := text[len(text)-1]
	return last == '.' || last == '?' || last == '!'
}

func ProviderOrDefault(provider Provider) Provider {
	if provider == "" {
		return ProviderWhisperCPP
	}

	return provider
}

func isClosingPunctuation(text string) bool {
	return text == "." || text == "," || text == "!" || text == "?" || text == ";" || text == ":"
}

func normalizeWord(word string) string {
	word = strings.ToLower(strings.TrimSpace(word))
	word = strings.Trim(word, ".,!?;:\"'()[]{}¿¡…")
	return word
}

func collapseRepeatedLetters(word string) string {
	var builder strings.Builder
	var previous rune
	for i, r := range word {
		if i > 0 && r == previous {
			continue
		}
		builder.WriteRune(r)
		previous = r
	}
	return builder.String()
}
