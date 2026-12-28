package trimia

import (
	"cmp"
	"fmt"
	"slices"

	"romerramos/trimia/internal/transcription"
	"romerramos/trimia/pkg/ffmpeg"
)

const (
	minimumSegmentDuration           = 0.05
	minimumWordOverlap               = 0.05
	minimumUncaptionedSpeechDuration = 0.25
	// maximumFillerRemainder is the most sound next to a filler that is still
	// taken as part of it; anything longer may be speech the transcriber missed.
	maximumFillerRemainder = 1.0
)

func toSegments(cleanSegments []transcription.Segment) []Segment {
	segments := make([]Segment, 0, len(cleanSegments))
	for i, segment := range cleanSegments {
		segments = append(segments, Segment{
			ID:       fmt.Sprintf("seg_%03d", i+1),
			Start:    segment.Start,
			End:      segment.End,
			Text:     segment.Text,
			Included: true,
			Words:    segment.Words,
		})
	}

	return NormalizeSegments(segments, func(s *Segment) (*float64, *float64) { return &s.Start, &s.End })
}

// removeSilencesFromSegments splits segments at the silences inside them and
// adds segments for speech between them that the transcriber missed. Removed
// fillers are not missed speech, so they stay out.
func removeSilencesFromSegments(segments []transcription.Segment, silences []ffmpeg.SilenceRange, removedFillers []transcription.Word) []transcription.Segment {
	if len(segments) == 0 || len(silences) == 0 {
		return segments
	}

	refined := make([]transcription.Segment, 0, len(segments))
	for _, segment := range segments {
		ranges := speechRangesAfterSilence(segment.Start, segment.End, silences)
		wordsByRange := wordsByBestRange(segment.Words, ranges)
		for i, speechRange := range ranges {
			words := wordsByRange[i]
			if len(words) == 0 {
				// A range with a filler is handled below, with the gaps between segments.
				hasFiller := slices.ContainsFunc(removedFillers, func(filler transcription.Word) bool {
					return filler.Start < speechRange.End && filler.End > speechRange.Start
				})
				if !hasFiller && speechRange.End-speechRange.Start >= minimumUncaptionedSpeechDuration {
					refined = append(refined, transcription.Segment{Start: speechRange.Start, End: speechRange.End})
				}
				continue
			}

			refined = append(refined, transcription.Segment{
				Text:  transcription.JoinWords(words),
				Start: max(speechRange.Start, words[0].Start),
				End:   min(speechRange.End, words[len(words)-1].End),
				Words: words,
			})
		}
	}

	return insertUncaptionedSpeechGaps(refined, silences, removedFillers)
}

func insertUncaptionedSpeechGaps(segments []transcription.Segment, silences []ffmpeg.SilenceRange, removedFillers []transcription.Word) []transcription.Segment {
	if len(segments) < 2 {
		return segments
	}

	excluded := slices.Clone(silences)
	for _, filler := range removedFillers {
		excluded = append(excluded, ffmpeg.SilenceRange{Start: filler.Start, End: filler.End})
	}

	withGaps := make([]transcription.Segment, 0, len(segments))
	for i, segment := range segments {
		if i > 0 {
			gap := ffmpeg.SilenceRange{Start: segments[i-1].End, End: segment.Start}
			if gap.End > gap.Start {
				for _, speech := range speechRangesAfterSilence(gap.Start, gap.End, excluded) {
					if speech.End-speech.Start >= minimumUncaptionedSpeechDuration && !isFillerRemainder(speech, gap, removedFillers) {
						withGaps = append(withGaps, transcription.Segment{Start: speech.Start, End: speech.End})
					}
				}
			}
		}
		withGaps = append(withGaps, segment)
	}

	return withGaps
}

// isFillerRemainder reports whether speech in a gap between words is the rest
// of a removed filler: transcribers often mark only a sliver of a drawn-out
// "uh". Sound that also touches a word is kept, as it may belong to the word.
func isFillerRemainder(speech, gap ffmpeg.SilenceRange, fillers []transcription.Word) bool {
	if speech.Start <= gap.Start || speech.End >= gap.End || speech.End-speech.Start > maximumFillerRemainder {
		return false
	}
	return slices.ContainsFunc(fillers, func(filler transcription.Word) bool {
		return speech.Start == filler.End || speech.End == filler.Start
	})
}

func speechRangesAfterSilence(start, end float64, silences []ffmpeg.SilenceRange) []ffmpeg.SilenceRange {
	ranges := []ffmpeg.SilenceRange{{Start: start, End: end}}
	for _, silence := range silences {
		if silence.End <= start || silence.Start >= end {
			continue
		}

		next := make([]ffmpeg.SilenceRange, 0, len(ranges)+1)
		for _, speech := range ranges {
			if silence.End <= speech.Start || silence.Start >= speech.End {
				next = append(next, speech)
				continue
			}

			leftEnd := min(speech.End, silence.Start)
			if leftEnd-speech.Start >= minimumSegmentDuration {
				next = append(next, ffmpeg.SilenceRange{Start: speech.Start, End: leftEnd})
			}

			rightStart := max(speech.Start, silence.End)
			if speech.End-rightStart >= minimumSegmentDuration {
				next = append(next, ffmpeg.SilenceRange{Start: rightStart, End: speech.End})
			}
		}
		ranges = next
		if len(ranges) == 0 {
			break
		}
	}

	return ranges
}

func wordsByBestRange(words []transcription.Word, ranges []ffmpeg.SilenceRange) [][]transcription.Word {
	grouped := make([][]transcription.Word, len(ranges))
	for _, word := range words {
		bestIndex := -1
		bestOverlap := 0.0
		for i, speechRange := range ranges {
			overlap := overlapDuration(word.Start, word.End, speechRange.Start, speechRange.End)
			if overlap > bestOverlap {
				bestIndex = i
				bestOverlap = overlap
			}
		}
		if bestIndex < 0 || bestOverlap < minimumWordOverlap {
			continue
		}

		speechRange := ranges[bestIndex]
		word.Start = max(word.Start, speechRange.Start)
		word.End = min(word.End, speechRange.End)
		if word.End <= word.Start {
			continue
		}
		grouped[bestIndex] = append(grouped[bestIndex], word)
	}

	return grouped
}

func overlapDuration(aStart, aEnd, bStart, bEnd float64) float64 {
	return max(0, min(aEnd, bEnd)-max(aStart, bStart))
}

// NormalizeSegments returns the segments sorted by start, without empty ones,
// and with overlaps removed by ending each segment where the next one starts.
// times gives access to a segment's start and end.
func NormalizeSegments[S any](segments []S, times func(*S) (start, end *float64)) []S {
	sorted := slices.Clone(segments)
	slices.SortStableFunc(sorted, func(a, b S) int {
		aStart, _ := times(&a)
		bStart, _ := times(&b)
		return cmp.Compare(*aStart, *bStart)
	})

	normalized := make([]S, 0, len(sorted))
	for _, segment := range sorted {
		start, end := times(&segment)
		if *end <= *start {
			continue
		}

		if last := len(normalized) - 1; last >= 0 {
			previousStart, previousEnd := times(&normalized[last])
			*previousEnd = min(*previousEnd, *start)
			if *previousEnd <= *previousStart {
				normalized = normalized[:last]
			}
		}

		normalized = append(normalized, segment)
	}

	return normalized
}

func toFFmpegSegments(segments []Segment) []ffmpeg.Segment {
	included := make([]ffmpeg.Segment, 0, len(segments))
	for _, segment := range segments {
		if segment.Included {
			included = append(included, ffmpeg.Segment{Start: segment.Start, End: segment.End})
		}
	}

	return included
}

func estimateOutputDuration(segments []Segment, cuts CutSettings) float64 {
	pieces, err := cuts.Pieces(segments)
	if err != nil {
		return 0
	}

	return ffmpeg.TotalDuration(pieces)
}
