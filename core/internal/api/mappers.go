package api

import (
	"romerramos/trimia/internal/transcription"
	"romerramos/trimia/internal/trimia"
	"romerramos/trimia/pkg/ffmpeg"
)

func toSegmentResponses(segments []trimia.Segment, source string) []segmentResponse {
	responses := make([]segmentResponse, 0, len(segments))
	for _, segment := range segments {
		words := make([]wordResponse, 0, len(segment.Words))
		for _, word := range segment.Words {
			words = append(words, toWordResponse(word))
		}
		responses = append(responses, segmentResponse{ID: segment.ID, Start: segment.Start, End: segment.End, Text: segment.Text, Source: source, Included: segment.Included, Words: words})
	}
	return responses
}

func toWordResponse(word transcription.Word) wordResponse {
	return wordResponse{Word: word.Word, PunctuatedWord: word.PunctuatedWord, Start: word.Start, End: word.End, Confidence: word.Confidence, Filler: transcription.IsFillerWord(word.Word)}
}

// toRenderSegments keeps what a render needs, which leaves out the words.
func toRenderSegments(responses []segmentResponse) []trimia.Segment {
	segments := make([]trimia.Segment, 0, len(responses))
	for _, segment := range responses {
		segments = append(segments, trimia.Segment{ID: segment.ID, Start: segment.Start, End: segment.End, Text: segment.Text, Included: segment.Included})
	}
	return segments
}

func toPieceResponses(pieces []ffmpeg.Segment) []pieceResponse {
	responses := make([]pieceResponse, 0, len(pieces))
	for _, piece := range pieces {
		responses = append(responses, pieceResponse(piece))
	}
	return responses
}

func fillerWords(segments []segmentResponse) []wordResponse {
	fillers := make([]wordResponse, 0)
	for _, segment := range segments {
		for _, word := range segment.Words {
			if word.Filler {
				fillers = append(fillers, word)
			}
		}
	}
	return fillers
}

func countIncluded(segments []segmentResponse) int {
	count := 0
	for _, segment := range segments {
		if segment.Included {
			count++
		}
	}
	return count
}
