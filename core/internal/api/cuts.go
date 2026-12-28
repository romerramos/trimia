package api

import (
	"romerramos/trimia/internal/trimia"
	"romerramos/trimia/pkg/ffmpeg"
)

// jobPieces returns the parts of the input a render keeps.
func jobPieces(segments []segmentResponse, cuts trimia.CutSettings) []ffmpeg.Segment {
	pieces, err := cuts.Pieces(toRenderSegments(segments))
	if err != nil {
		return nil
	}
	return pieces
}

// cutStyleName is the job's cut style, or the default if it is unknown (such
// as one from an older store).
func (j *jobRecord) cutStyleName() string {
	if _, err := trimia.CutStyleSettings(j.CutStyle); err != nil || j.CutStyle == "" {
		return trimia.DefaultCutStyle
	}
	return j.CutStyle
}

func (j *jobRecord) cuts() trimia.CutSettings {
	cuts, _ := trimia.CutStyleSettings(j.cutStyleName())
	return cuts
}
