package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	defaultVideoCodec  = "libx264"
	defaultAudioCodec  = "aac"
	defaultCRF         = 18
	defaultPreset      = "veryfast"
	defaultAudioRate   = "320k"
	renderModeFilter   = "filter"
	renderModeSegments = "segments"
)

type Segment struct {
	Start float64
	End   float64
}

type CutVideoOptions struct {
	InputPath  string
	OutputPath string
	Segments   []Segment
	Overwrite  bool
	PreRoll    float64
	PostRoll   float64
	MergeGap   float64
	// MinPiece joins a kept piece shorter than this to its nearer
	// neighbour, so the video doesn't jump twice in quick succession.
	MinPiece float64
	// Encoder is EncoderAuto (the default), EncoderNVENC or EncoderX264.
	Encoder string
	// MaxHeight limits the output height in pixels; 0 keeps the input size.
	MaxHeight  int
	AudioCodec string
	CRF        int
	Preset     string
	AudioRate  string
	RenderMode string
	LogWriter  io.Writer
	Progress   ProgressFunc
}

type PreviewProxyOptions struct {
	InputPath  string
	OutputPath string
	Overwrite  bool
	MaxWidth   int
	CRF        int
	Preset     string
	AudioRate  string
	GOPSize    int
	Duration   float64
	LogWriter  io.Writer
	Progress   ProgressFunc
}

func CutVideo(ctx context.Context, opts CutVideoOptions) error {
	return NewClient().CutVideo(ctx, opts)
}

func (*Client) CutVideo(ctx context.Context, opts CutVideoOptions) error {
	segments, err := PrepareSegments(opts.Segments, opts.PreRoll, opts.PostRoll, opts.MergeGap, opts.MinPiece)
	if err != nil {
		return err
	}

	if err := validateCutVideoOptions(opts); err != nil {
		return err
	}

	if opts.Encoder, err = resolveEncoder(opts.Encoder); err != nil {
		return err
	}

	if opts.RenderMode == "" || opts.RenderMode == renderModeSegments {
		return cutVideoSegments(ctx, opts, segments)
	}

	if opts.RenderMode != renderModeFilter {
		return fmt.Errorf("unsupported render mode %q", opts.RenderMode)
	}

	filterScript := buildConcatFilterScript(segments, opts.MaxHeight)
	filterFile, err := os.CreateTemp("", "trimia-ffmpeg-filter-*.txt")
	if err != nil {
		return fmt.Errorf("create filter script: %w", err)
	}
	filterPath := filterFile.Name()
	defer os.Remove(filterPath)

	if _, err := filterFile.WriteString(filterScript); err != nil {
		filterFile.Close()
		return fmt.Errorf("write filter script: %w", err)
	}

	if err := filterFile.Close(); err != nil {
		return fmt.Errorf("close filter script: %w", err)
	}

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("ffmpeg executable not found in PATH")
	}

	args := cutVideoArgs(opts, filterPath)
	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	if opts.LogWriter != nil || opts.Progress != nil {
		if err := runWithProgress(cmd, opts.LogWriter, opts.Progress, totalSegmentDuration(segments)); err != nil {
			return fmt.Errorf("cut video: %w", err)
		}

		return nil
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			return fmt.Errorf("cut video: %w", err)
		}

		return fmt.Errorf("cut video: %w: %s", err, message)
	}

	return nil
}

func CreatePreviewProxy(ctx context.Context, opts PreviewProxyOptions) error {
	return NewClient().CreatePreviewProxy(ctx, opts)
}

func (*Client) CreatePreviewProxy(ctx context.Context, opts PreviewProxyOptions) error {
	if err := validatePreviewProxyOptions(opts); err != nil {
		return err
	}

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("ffmpeg executable not found in PATH")
	}

	cmd := exec.CommandContext(ctx, ffmpegPath, previewProxyArgs(opts)...)
	if opts.LogWriter != nil || opts.Progress != nil {
		if err := runWithProgress(cmd, opts.LogWriter, opts.Progress, opts.Duration); err != nil {
			return fmt.Errorf("create preview proxy: %w", err)
		}

		return nil
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			return fmt.Errorf("create preview proxy: %w", err)
		}

		return fmt.Errorf("create preview proxy: %w: %s", err, message)
	}

	return nil
}

func validatePreviewProxyOptions(opts PreviewProxyOptions) error {
	if opts.InputPath == "" {
		return errors.New("input path is required")
	}

	if opts.OutputPath == "" {
		return errors.New("output path is required")
	}

	inputInfo, err := os.Stat(opts.InputPath)
	if err != nil {
		return fmt.Errorf("input file: %w", err)
	}

	if inputInfo.IsDir() {
		return errors.New("input path must be a file")
	}

	if !opts.Overwrite {
		if _, err := os.Stat(opts.OutputPath); err == nil {
			return errors.New("output file already exists")
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("output file: %w", err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(opts.OutputPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	return nil
}

func validateCutVideoOptions(opts CutVideoOptions) error {
	if opts.InputPath == "" {
		return errors.New("input path is required")
	}

	if opts.OutputPath == "" {
		return errors.New("output path is required")
	}

	inputInfo, err := os.Stat(opts.InputPath)
	if err != nil {
		return fmt.Errorf("input file: %w", err)
	}

	if inputInfo.IsDir() {
		return errors.New("input path must be a file")
	}

	if !opts.Overwrite {
		if _, err := os.Stat(opts.OutputPath); err == nil {
			return errors.New("output file already exists")
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("output file: %w", err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(opts.OutputPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}

	return nil
}

// PrepareSegments pads the speech segments and merges them into the pieces
// that are kept in the output.
func PrepareSegments(segments []Segment, preRoll, postRoll, mergeGap, minPiece float64) ([]Segment, error) {
	if len(segments) == 0 {
		return nil, errors.New("at least one segment is required")
	}

	prepared := make([]Segment, 0, len(segments))
	for _, segment := range segments {
		if segment.Start < 0 || segment.End < 0 {
			return nil, errors.New("segment times must be greater than or equal to zero")
		}

		if segment.End <= segment.Start {
			return nil, errors.New("segment end must be greater than start")
		}

		start := math.Max(0, segment.Start-preRoll)
		end := segment.End + postRoll
		prepared = append(prepared, Segment{Start: start, End: end})
	}

	sort.Slice(prepared, func(i, j int) bool {
		return prepared[i].Start < prepared[j].Start
	})

	merged := make([]Segment, 0, len(prepared))
	for _, segment := range prepared {
		if len(merged) == 0 {
			merged = append(merged, segment)
			continue
		}

		last := &merged[len(merged)-1]
		if segment.Start <= last.End+mergeGap {
			if segment.End > last.End {
				last.End = segment.End
			}
			continue
		}

		merged = append(merged, segment)
	}

	return joinShortPieces(merged, minPiece), nil
}

// Joining a short piece across a pause longer than this would add dead air,
// so such pauses stay cut.
const maxJoinGap = 1.0

func joinShortPieces(pieces []Segment, minPiece float64) []Segment {
	for joined := true; joined && minPiece > 0; {
		joined = false
		for i := range pieces {
			if pieces[i].End-pieces[i].Start >= minPiece {
				continue
			}
			gapBefore, gapAfter := math.Inf(1), math.Inf(1)
			if i > 0 {
				gapBefore = pieces[i].Start - pieces[i-1].End
			}
			if i < len(pieces)-1 {
				gapAfter = pieces[i+1].Start - pieces[i].End
			}
			if math.Min(gapBefore, gapAfter) > maxJoinGap {
				continue
			}
			if gapBefore <= gapAfter {
				pieces[i-1].End = pieces[i].End
				pieces = append(pieces[:i], pieces[i+1:]...)
			} else {
				pieces[i].End = pieces[i+1].End
				pieces = append(pieces[:i+1], pieces[i+2:]...)
			}
			joined = true
			break
		}
	}
	return pieces
}

func buildConcatFilterScript(segments []Segment, maxHeight int) string {
	var builder strings.Builder
	for i, segment := range segments {
		builder.WriteString(fmt.Sprintf(
			"[0:v]trim=start=%.6f:end=%.6f,setpts=PTS-STARTPTS[v%d];\n",
			segment.Start,
			segment.End,
			i,
		))
		builder.WriteString(fmt.Sprintf(
			"[0:a]atrim=start=%.6f:end=%.6f,asetpts=PTS-STARTPTS[a%d];\n",
			segment.Start,
			segment.End,
			i,
		))
	}

	for i := range segments {
		builder.WriteString(fmt.Sprintf("[v%d][a%d]", i, i))
	}

	if scale := scaleFilter(maxHeight); scale != "" {
		builder.WriteString(fmt.Sprintf("concat=n=%d:v=1:a=1[catv][outa];\n[catv]%s[outv]\n", len(segments), scale))
	} else {
		builder.WriteString(fmt.Sprintf("concat=n=%d:v=1:a=1[outv][outa]\n", len(segments)))
	}
	return builder.String()
}

func cutVideoSegments(ctx context.Context, opts CutVideoOptions, segments []Segment) error {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return errors.New("ffmpeg executable not found in PATH")
	}

	tempDir, err := os.MkdirTemp("", "trimia-segments-*")
	if err != nil {
		return fmt.Errorf("create segments temp directory: %w", err)
	}
	defer os.RemoveAll(tempDir)

	totalDuration := totalSegmentDuration(segments)
	completedDuration := 0.0
	chunks := groupSegments(segments)
	chunkPaths := make([]string, 0, len(chunks))
	for i, chunk := range chunks {
		chunkPath := filepath.Join(tempDir, fmt.Sprintf("chunk-%06d.mp4", i))
		chunkPaths = append(chunkPaths, chunkPath)
		chunkDuration := totalSegmentDuration(chunk)

		progress := ProgressFunc(nil)
		if opts.Progress != nil && totalDuration > 0 {
			progress = func(percent float64) {
				overall := (completedDuration + chunkDuration*percent/100) / totalDuration * 100
				if overall > 99.9 {
					overall = 99.9
				}
				opts.Progress(overall)
			}
		}

		cmd := exec.CommandContext(ctx, ffmpegPath, chunkArgs(opts, chunk, chunkPath)...)
		if err := runWithProgress(cmd, opts.LogWriter, progress, chunkDuration); err != nil {
			return fmt.Errorf("encode part %d/%d: %w", i+1, len(chunks), err)
		}
		completedDuration += chunkDuration
	}

	listPath := filepath.Join(tempDir, "concat.txt")
	if err := writeConcatList(listPath, chunkPaths); err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, ffmpegPath, concatArgs(listPath, opts.OutputPath, opts.Overwrite)...)
	if opts.LogWriter != nil {
		cmd.Stdout = opts.LogWriter
		cmd.Stderr = opts.LogWriter
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("concat segments: %w", err)
	}

	if opts.Progress != nil {
		opts.Progress(100)
	}

	return nil
}

func writeConcatList(path string, segmentPaths []string) error {
	var builder strings.Builder
	for _, segmentPath := range segmentPaths {
		builder.WriteString("file '")
		builder.WriteString(strings.ReplaceAll(segmentPath, "'", "'\\''"))
		builder.WriteString("'\n")
	}

	if err := os.WriteFile(path, []byte(builder.String()), 0o644); err != nil {
		return fmt.Errorf("write concat list: %w", err)
	}

	return nil
}

func cutVideoArgs(opts CutVideoOptions, filterPath string) []string {
	settings := cutSettings(opts)

	args := []string{
		"-hide_banner",
		"-nostdin",
		"-progress", "pipe:1",
		"-stats",
	}
	if opts.Overwrite {
		args = append(args, "-y")
	} else {
		args = append(args, "-n")
	}

	args = append(
		args,
		"-i", opts.InputPath,
		"-filter_complex_script", filterPath,
		"-map", "[outv]",
		"-map", "[outa]",
	)
	args = append(args, videoEncodeArgs(settings)...)
	args = append(
		args,
		"-c:a", settings.audioCodec,
		"-b:a", settings.audioRate,
		"-movflags", "+faststart",
		opts.OutputPath,
	)

	return args
}

type encodingSettings struct {
	encoder    string
	audioCodec string
	crf        int
	preset     string
	audioRate  string
}

func cutSettings(opts CutVideoOptions) encodingSettings {
	audioCodec := opts.AudioCodec
	if audioCodec == "" {
		audioCodec = defaultAudioCodec
	}

	crf := opts.CRF
	if crf == 0 {
		crf = defaultCRF
	}

	preset := opts.Preset
	if preset == "" {
		preset = defaultPreset
	}

	audioRate := opts.AudioRate
	if audioRate == "" {
		audioRate = defaultAudioRate
	}

	return encodingSettings{
		encoder:    opts.Encoder,
		audioCodec: audioCodec,
		crf:        crf,
		preset:     preset,
		audioRate:  audioRate,
	}
}

// Segments are rendered in chunks: one ffmpeg run per chunk seeks once, decodes
// straight through it and keeps only the frames inside its segments. Seeking
// to every segment would decode the frames from the previous keyframe each
// time, which dominates the render time of long videos with many cuts.
const (
	// ffmpeg rejects select expressions much longer than this.
	maxSegmentsPerChunk = 50
	// Decoding through a longer gap costs more than seeking over it.
	maxChunkGap = 10.0
)

func groupSegments(segments []Segment) [][]Segment {
	var chunks [][]Segment
	for i, segment := range segments {
		if i == 0 || len(chunks[len(chunks)-1]) == maxSegmentsPerChunk || segment.Start-segments[i-1].End > maxChunkGap {
			chunks = append(chunks, nil)
		}
		chunks[len(chunks)-1] = append(chunks[len(chunks)-1], segment)
	}
	return chunks
}

// chunkFilter keeps the chunk's segments, with times relative to its first
// segment. Video frames are selected and shifted back over the removed gaps;
// audio is trimmed per segment, so its length is exact.
func chunkFilter(chunk []Segment, maxHeight int) string {
	origin := chunk[0].Start
	var selectExpr, shiftExpr, audio, audioLabels strings.Builder
	previousEnd := origin
	for i, segment := range chunk {
		start, end := segment.Start-origin, segment.End-origin
		if i > 0 {
			selectExpr.WriteString("+")
			shiftExpr.WriteString("+")
		}
		fmt.Fprintf(&selectExpr, "gte(t,%.6f)*lt(t,%.6f)", start, end)
		fmt.Fprintf(&shiftExpr, "%.6f*gte(T,%.6f)", segment.Start-previousEnd, start)
		fmt.Fprintf(&audio, "[0:a]atrim=start=%.6f:end=%.6f,asetpts=PTS-STARTPTS,%s[a%d];", start, end, fadeFilter(end-start), i)
		fmt.Fprintf(&audioLabels, "[a%d]", i)
		previousEnd = segment.End
	}

	video := fmt.Sprintf("[0:v]select='%s',setpts='PTS-STARTPTS-(%s)/TB'", selectExpr.String(), shiftExpr.String())
	if scale := scaleFilter(maxHeight); scale != "" {
		video += "," + scale
	}
	return fmt.Sprintf("%s[outv];%s%sconcat=n=%d:v=0:a=1[outa]", video, audio.String(), audioLabels.String(), len(chunk))
}

// cutFade fades the audio in and out at every cut, so the joins don't click.
const cutFade = 0.015

func fadeFilter(duration float64) string {
	return fmt.Sprintf("afade=t=in:d=%.3f,afade=t=out:st=%.6f:d=%.3f", cutFade, duration-cutFade, cutFade)
}

func chunkArgs(opts CutVideoOptions, chunk []Segment, outputPath string) []string {
	settings := cutSettings(opts)
	start, end := chunk[0].Start, chunk[len(chunk)-1].End
	args := []string{
		"-hide_banner",
		"-nostdin",
		"-progress", "pipe:1",
		"-stats",
		"-y",
		"-ss", fmt.Sprintf("%.6f", start),
		"-t", fmt.Sprintf("%.6f", end-start),
		"-i", opts.InputPath,
		"-filter_complex", chunkFilter(chunk, opts.MaxHeight),
		"-map", "[outv]",
		"-map", "[outa]",
	}
	args = append(args, videoEncodeArgs(settings)...)
	return append(args,
		"-c:a", settings.audioCodec,
		"-b:a", settings.audioRate,
		outputPath,
	)
}

func previewProxyArgs(opts PreviewProxyOptions) []string {
	maxWidth := opts.MaxWidth
	if maxWidth == 0 {
		maxWidth = 1280
	}

	crf := opts.CRF
	if crf == 0 {
		crf = 24
	}

	preset := opts.Preset
	if preset == "" {
		preset = defaultPreset
	}

	audioRate := opts.AudioRate
	if audioRate == "" {
		audioRate = "128k"
	}

	gopSize := opts.GOPSize
	if gopSize == 0 {
		gopSize = 30
	}

	args := []string{
		"-hide_banner",
		"-nostdin",
		"-progress", "pipe:1",
		"-stats",
	}
	if opts.Overwrite {
		args = append(args, "-y")
	} else {
		args = append(args, "-n")
	}

	args = append(
		args,
		"-fflags", "+genpts",
		"-i", opts.InputPath,
		"-vf", fmt.Sprintf("setpts=PTS-STARTPTS,scale='min(%d,iw)':-2", maxWidth),
		"-c:v", defaultVideoCodec,
		"-preset", preset,
		"-crf", fmt.Sprintf("%d", crf),
		"-pix_fmt", "yuv420p",
		"-g", fmt.Sprintf("%d", gopSize),
		"-keyint_min", fmt.Sprintf("%d", gopSize),
		"-sc_threshold", "0",
		"-bf", "0",
		"-avoid_negative_ts", "make_zero",
		"-af", "asetpts=PTS-STARTPTS",
		"-c:a", defaultAudioCodec,
		"-b:a", audioRate,
		"-movflags", "+faststart",
		opts.OutputPath,
	)

	return args
}

func concatArgs(listPath, outputPath string, overwrite bool) []string {
	args := []string{
		"-hide_banner",
		"-nostdin",
	}
	if overwrite {
		args = append(args, "-y")
	} else {
		args = append(args, "-n")
	}

	args = append(
		args,
		"-f", "concat",
		"-safe", "0",
		"-i", listPath,
		"-c", "copy",
		"-movflags", "+faststart",
		outputPath,
	)

	return args
}

func totalSegmentDuration(segments []Segment) float64 {
	total := 0.0
	for _, segment := range segments {
		total += segment.End - segment.Start
	}

	return total
}
