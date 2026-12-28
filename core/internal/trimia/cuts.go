package trimia

import (
	"fmt"
	"strings"

	"romerramos/trimia/pkg/ffmpeg"
)

// CutSettings control how the kept speech becomes the pieces of the final
// video: how much is kept around each segment, which pauses stay in, and how
// close together cuts may be.
type CutSettings struct {
	// PreRoll and PostRoll are the seconds kept before and after each segment.
	PreRoll  float64 `json:"preRoll"`
	PostRoll float64 `json:"postRoll"`
	// MergeGap keeps pauses up to this long (after padding) instead of cutting them.
	MergeGap float64 `json:"mergeGap"`
	// MinPiece joins a kept piece shorter than this to its nearer neighbour.
	MinPiece float64 `json:"minPiece"`
}

// CutStyle is a named set of cut settings.
type CutStyle struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Settings    CutSettings `json:"settings"`
}

const DefaultCutStyle = "gentle"

// CutStyles go from the most cuts to the fewest.
var CutStyles = []CutStyle{
	{Name: "tight", Description: "cuts nearly every pause; fastest pace, can feel choppy", Settings: CutSettings{PreRoll: 0.03, PostRoll: 0.06, MergeGap: 0.12}},
	{Name: "snappy", Description: "keeps pauses under ~0.4 s", Settings: CutSettings{PreRoll: 0.06, PostRoll: 0.12, MergeGap: 0.2, MinPiece: 0.4}},
	{Name: "gentle", Description: "keeps pauses under ~0.5 s and spaces cuts out", Settings: CutSettings{PreRoll: 0.08, PostRoll: 0.15, MergeGap: 0.3, MinPiece: 0.5}},
	{Name: "relaxed", Description: "keeps pauses under ~0.7 s; only long pauses are cut", Settings: CutSettings{PreRoll: 0.12, PostRoll: 0.2, MergeGap: 0.4, MinPiece: 0.6}},
}

// CutStyleSettings returns the settings of a named style; "" is the default.
func CutStyleSettings(name string) (CutSettings, error) {
	if name == "" {
		name = DefaultCutStyle
	}
	names := make([]string, 0, len(CutStyles))
	for _, style := range CutStyles {
		if style.Name == name {
			return style.Settings, nil
		}
		names = append(names, style.Name)
	}
	return CutSettings{}, fmt.Errorf("unknown cut style %q: use %s", name, strings.Join(names, ", "))
}

func cutsOrDefault(cuts *CutSettings) CutSettings {
	if cuts != nil {
		return *cuts
	}
	settings, _ := CutStyleSettings(DefaultCutStyle)
	return settings
}

// Pieces returns the parts of the input kept in the output for the included segments.
func (c CutSettings) Pieces(segments []Segment) ([]ffmpeg.Segment, error) {
	included := toFFmpegSegments(segments)
	if len(included) == 0 {
		return nil, nil
	}
	return ffmpeg.PrepareSegments(included, c.PreRoll, c.PostRoll, c.MergeGap, c.MinPiece)
}
