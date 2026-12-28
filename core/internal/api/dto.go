package api

import "romerramos/trimia/internal/trimia"

type createJobRequest struct {
	MediaID string           `json:"mediaId"`
	Options createJobOptions `json:"options"`
}

type createJobOptions struct {
	RemoveSilence     bool   `json:"removeSilence"`
	RemoveFillerWords bool   `json:"removeFillerWords"`
	Language          string `json:"language"`
	DetectLanguage    bool   `json:"detectLanguage"`
	// CutStyle names one of trimia.CutStyles; empty uses the default.
	CutStyle string `json:"cutStyle"`
}

type listJobsResponse struct {
	Jobs []jobSummaryResponse `json:"jobs"`
}

type jobSummaryResponse struct {
	JobID     string            `json:"jobId"`
	MediaID   string            `json:"mediaId"`
	Filename  string            `json:"filename,omitempty"`
	Status    string            `json:"status"`
	Phase     string            `json:"phase"`
	Progress  float64           `json:"progress"`
	Analysis  *analysisResponse `json:"analysis,omitempty"`
	Error     string            `json:"error,omitempty"`
	CreatedAt string            `json:"createdAt"`
	UpdatedAt string            `json:"updatedAt"`
	Media     *mediaSummary     `json:"media,omitempty"`
}

type mediaSummary struct {
	MediaID         string  `json:"mediaId"`
	Filename        string  `json:"filename"`
	ContentType     string  `json:"contentType"`
	SizeBytes       int64   `json:"sizeBytes"`
	DurationSeconds float64 `json:"durationSeconds"`
	Status          string  `json:"status"`
	PreviewStatus   string  `json:"previewStatus"`
	WaveformStatus  string  `json:"waveformStatus"`
	CreatedAt       string  `json:"createdAt"`
}

type analysisResponse struct {
	InputDurationSeconds           float64 `json:"inputDurationSeconds"`
	EstimatedOutputDurationSeconds float64 `json:"estimatedOutputDurationSeconds"`
	EstimatedRemovedSeconds        float64 `json:"estimatedRemovedSeconds"`
	EstimatedRemovedPercent        float64 `json:"estimatedRemovedPercent"`
	OriginalTranscript             string  `json:"originalTranscript"`
	CleanTranscript                string  `json:"cleanTranscript"`
	SegmentsURL                    string  `json:"segmentsUrl"`
}

type segmentsResponse struct {
	JobID       string            `json:"jobId"`
	Version     int               `json:"version"`
	Segments    []segmentResponse `json:"segments"`
	FillerWords []wordResponse    `json:"fillerWords"`
	CutStyle    string            `json:"cutStyle"`
	CutStyles   []trimia.CutStyle `json:"cutStyles"`
	// Pieces are the parts of the input the render keeps, after the cut
	// style's padding and joining.
	Pieces []pieceResponse `json:"pieces"`
}

type pieceResponse struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

type segmentResponse struct {
	ID       string         `json:"id"`
	Start    float64        `json:"start"`
	End      float64        `json:"end"`
	Text     string         `json:"text"`
	Source   string         `json:"source"`
	Included bool           `json:"included"`
	Words    []wordResponse `json:"words,omitempty"`
}

type wordResponse struct {
	Word           string  `json:"word"`
	PunctuatedWord string  `json:"punctuatedWord"`
	Start          float64 `json:"start"`
	End            float64 `json:"end"`
	Confidence     float64 `json:"confidence"`
	Filler         bool    `json:"filler,omitempty"`
}

type updateSegmentsRequest struct {
	BaseVersion int               `json:"baseVersion"`
	Segments    []segmentResponse `json:"segments"`
	// CutStyle changes the job's cut style; empty keeps it.
	CutStyle string `json:"cutStyle"`
}

type updateSegmentsResponse struct {
	JobID    string          `json:"jobId"`
	Version  int             `json:"version"`
	Status   string          `json:"status"`
	CutStyle string          `json:"cutStyle"`
	Pieces   []pieceResponse `json:"pieces"`
	Summary  struct {
		IncludedSegments               int     `json:"includedSegments"`
		EstimatedOutputDurationSeconds float64 `json:"estimatedOutputDurationSeconds"`
		EstimatedRemovedSeconds        float64 `json:"estimatedRemovedSeconds"`
		EstimatedRemovedPercent        float64 `json:"estimatedRemovedPercent"`
	} `json:"summary"`
}

type renderRequest struct {
	SegmentVersion int `json:"segmentVersion"`
	Output         struct {
		Filename  string `json:"filename"`
		Overwrite bool   `json:"overwrite"`
	} `json:"output"`
	RenderOptions struct {
		RenderMode string `json:"renderMode"`
		// Encoder is auto (default), nvenc or x264.
		Encoder string `json:"encoder"`
		// MaxHeight limits the output height; 0 keeps the input size.
		MaxHeight int    `json:"maxHeight"`
		Preset    string `json:"preset"`
		CRF       int    `json:"crf"`
		AudioRate string `json:"audioRate"`
	} `json:"renderOptions"`
}

type renderResultResponse struct {
	OutputMediaID         string  `json:"outputMediaId"`
	Filename              string  `json:"filename"`
	DownloadURL           string  `json:"downloadUrl"`
	InputDurationSeconds  float64 `json:"inputDurationSeconds"`
	OutputDurationSeconds float64 `json:"outputDurationSeconds"`
	RemovedSeconds        float64 `json:"removedSeconds"`
	RemovedPercent        float64 `json:"removedPercent"`
	path                  string
}
