package api

import "romerramos/trimia/internal/trimia"

// resolveCutStyle returns a known style name and its settings, falling back
// to the default for an empty or unknown name (such as one from an older store).
func resolveCutStyle(name string) (string, trimia.CutSettings) {
	if cuts, err := trimia.CutStyleSettings(name); err == nil && name != "" {
		return name, cuts
	}
	cuts, _ := trimia.CutStyleSettings(trimia.DefaultCutStyle)
	return trimia.DefaultCutStyle, cuts
}

// jobPieces returns the parts of the input a render keeps.
func jobPieces(segments []segmentResponse, cuts trimia.CutSettings) []pieceResponse {
	renderSegments := make([]trimia.Segment, 0, len(segments))
	for _, segment := range segments {
		renderSegments = append(renderSegments, responseToSegment(segment))
	}
	pieces, err := cuts.Pieces(renderSegments)
	if err != nil {
		return []pieceResponse{}
	}
	response := make([]pieceResponse, 0, len(pieces))
	for _, piece := range pieces {
		response = append(response, pieceResponse{Start: piece.Start, End: piece.End})
	}
	return response
}

func piecesDuration(pieces []pieceResponse) float64 {
	total := 0.0
	for _, piece := range pieces {
		total += piece.End - piece.Start
	}
	return total
}

func (j *jobRecord) cuts() trimia.CutSettings {
	if j.Options.Cuts != nil {
		return *j.Options.Cuts
	}
	_, cuts := resolveCutStyle(j.CutStyle)
	return cuts
}

func (j *jobRecord) cutStyleName() string {
	name, _ := resolveCutStyle(j.CutStyle)
	return name
}
