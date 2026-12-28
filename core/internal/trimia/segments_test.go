package trimia

import (
	"testing"

	"romerramos/trimia/internal/transcription"
	"romerramos/trimia/pkg/ffmpeg"
)

func TestRemoveSilencesDropsTheRestOfAFiller(t *testing.T) {
	// The filler sounds from 2.0 to 2.6, but the transcriber only marked 2.1 to 2.2.
	filler := transcription.Word{Word: "uh", Start: 2.1, End: 2.2}
	tests := []struct {
		name     string
		silences []ffmpeg.SilenceRange
		want     []ffmpeg.SilenceRange
	}{
		{
			name:     "silence on both sides",
			silences: []ffmpeg.SilenceRange{{Start: 1, End: 2}, {Start: 2.6, End: 5}},
		},
		{
			name:     "sound running into the next word is kept",
			silences: []ffmpeg.SilenceRange{{Start: 1, End: 2}},
			want:     []ffmpeg.SilenceRange{{Start: 2.2, End: 5}},
		},
		{
			name:     "a long stretch is speech the transcriber missed",
			silences: []ffmpeg.SilenceRange{{Start: 1, End: 2}, {Start: 4, End: 5}},
			want:     []ffmpeg.SilenceRange{{Start: 2.2, End: 4}},
		},
		{
			name:     "separate sound is kept",
			silences: []ffmpeg.SilenceRange{{Start: 1, End: 2}, {Start: 2.6, End: 3}, {Start: 3.5, End: 5}},
			want:     []ffmpeg.SilenceRange{{Start: 3, End: 3.5}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			segments := transcription.SegmentWords([]transcription.Word{
				{Word: "hello", Start: 0, End: 1},
				{Word: "world", Start: 5, End: 6},
			})

			var got []ffmpeg.SilenceRange
			for _, segment := range removeSilencesFromSegments(segments, test.silences, []transcription.Word{filler}) {
				if len(segment.Words) == 0 {
					got = append(got, ffmpeg.SilenceRange{Start: segment.Start, End: segment.End})
				}
			}
			if len(got) != len(test.want) || (len(got) > 0 && got[0] != test.want[0]) {
				t.Fatalf("restored speech = %v, want %v", got, test.want)
			}
		})
	}
}
