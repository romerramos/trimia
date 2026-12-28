package ffmpeg

import (
	"reflect"
	"strings"
	"testing"
)

func TestPrepareSegmentsPadsSortsAndMerges(t *testing.T) {
	segments, err := PrepareSegments([]Segment{
		{Start: 3.0, End: 4.0},
		{Start: 1.0, End: 2.0},
		{Start: 2.25, End: 2.5},
	}, 0.1, 0.2, 0.3, 0)
	if err != nil {
		t.Fatal(err)
	}

	want := []Segment{
		{Start: 0.9, End: 4.2},
	}

	if !reflect.DeepEqual(segments, want) {
		t.Fatalf("segments = %#v, want %#v", segments, want)
	}
}

func TestPrepareSegmentsRejectsInvalidSegment(t *testing.T) {
	_, err := PrepareSegments([]Segment{{Start: 2, End: 1}}, 0, 0, 0, 0)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBuildConcatFilterScript(t *testing.T) {
	script := buildConcatFilterScript([]Segment{
		{Start: 1.2, End: 3.4},
		{Start: 5.6, End: 7.8},
	}, 0)

	wantParts := []string{
		"[0:v]trim=start=1.200000:end=3.400000,setpts=PTS-STARTPTS[v0];",
		"[0:a]atrim=start=1.200000:end=3.400000,asetpts=PTS-STARTPTS[a0];",
		"[0:v]trim=start=5.600000:end=7.800000,setpts=PTS-STARTPTS[v1];",
		"[0:a]atrim=start=5.600000:end=7.800000,asetpts=PTS-STARTPTS[a1];",
		"[v0][a0][v1][a1]concat=n=2:v=1:a=1[outv][outa]",
	}

	for _, want := range wantParts {
		if !strings.Contains(script, want) {
			t.Fatalf("script missing %q in:\n%s", want, script)
		}
	}
}

func TestCutVideoArgsDefaultsToHighQualityFastPreset(t *testing.T) {
	args := cutVideoArgs(CutVideoOptions{
		InputPath:  "input.mp4",
		OutputPath: "output.mp4",
		Overwrite:  true,
	}, "-/filter_complex", "/tmp/filter.txt")

	want := []string{
		"-hide_banner",
		"-nostdin",
		"-progress", "pipe:1",
		"-stats",
		"-y",
		"-i", "input.mp4",
		"-/filter_complex", "/tmp/filter.txt",
		"-map", "[outv]",
		"-map", "[outa]",
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "18",
		"-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-b:a", "320k",
		"-movflags", "+faststart",
		"output.mp4",
	}

	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestBuildConcatFilterScriptLimitsHeight(t *testing.T) {
	script := buildConcatFilterScript([]Segment{{Start: 0, End: 1}}, 1080)
	want := "concat=n=1:v=1:a=1[catv][outa];\n[catv]scale=-2:'min(ih,1080)'[outv]"
	if !strings.Contains(script, want) {
		t.Fatalf("script missing %q in:\n%s", want, script)
	}
}

func TestChunkArgsDefaultsToHighQualityFastPreset(t *testing.T) {
	args := chunkArgs(CutVideoOptions{
		InputPath: "input.mp4",
	}, []Segment{{Start: 1.25, End: 3.5}}, "/tmp/chunk.mp4")

	want := []string{
		"-hide_banner",
		"-nostdin",
		"-progress", "pipe:1",
		"-stats",
		"-y",
		"-ss", "1.250000",
		"-t", "2.250000",
		"-i", "input.mp4",
		"-filter_complex", "[0:v]select='gte(t,0.000000)*lt(t,2.250000)',setpts='PTS-STARTPTS-(0.000000*gte(T,0.000000))/TB'[outv];" +
			"[0:a]atrim=start=0.000000:end=2.250000,asetpts=PTS-STARTPTS,afade=t=in:d=0.015,afade=t=out:st=2.235000:d=0.015[a0];[a0]concat=n=1:v=0:a=1[outa]",
		"-map", "[outv]",
		"-map", "[outa]",
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "18",
		"-pix_fmt", "yuv420p",
		"-c:a", "aac",
		"-b:a", "320k",
		"/tmp/chunk.mp4",
	}

	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func TestChunkFilterShiftsVideoOverGaps(t *testing.T) {
	filter := chunkFilter([]Segment{{Start: 10, End: 12}, {Start: 15, End: 16.5}}, 0)

	for _, want := range []string{
		"select='gte(t,0.000000)*lt(t,2.000000)+gte(t,5.000000)*lt(t,6.500000)'",
		"setpts='PTS-STARTPTS-(0.000000*gte(T,0.000000)+3.000000*gte(T,5.000000))/TB'",
		"atrim=start=5.000000:end=6.500000,asetpts=PTS-STARTPTS,afade=t=in:d=0.015,afade=t=out:st=1.485000:d=0.015",
		"[a0][a1]concat=n=2:v=0:a=1[outa]",
	} {
		if !strings.Contains(filter, want) {
			t.Fatalf("filter missing %q in:\n%s", want, filter)
		}
	}
}

func TestChunkArgsWithNVENCAndMaxHeight(t *testing.T) {
	args := chunkArgs(CutVideoOptions{InputPath: "input.mp4", Encoder: EncoderNVENC, MaxHeight: 1080, Preset: "veryfast", CRF: 20}, []Segment{{Start: 1, End: 2}}, "chunk.mp4")

	if filter := args[indexOf(args, "-filter_complex")+1]; !strings.Contains(filter, ",scale=-2:'min(ih,1080)'[outv]") {
		t.Fatalf("filter should limit the height: %s", filter)
	}
	for _, pair := range [][2]string{{"-c:v", "h264_nvenc"}, {"-preset", "p3"}, {"-cq", "25"}} {
		if !containsArgPair(args, pair[0], pair[1]) {
			t.Fatalf("args missing %s %s: %#v", pair[0], pair[1], args)
		}
	}
	if containsArg(args, "-crf") {
		t.Fatalf("NVENC args should not use -crf: %#v", args)
	}
}

func TestGroupSegmentsSplitsOnSizeAndLongGaps(t *testing.T) {
	var segments []Segment
	for i := 0; i < maxSegmentsPerChunk+5; i++ {
		segments = append(segments, Segment{Start: float64(i * 2), End: float64(i*2) + 1})
	}
	last := segments[len(segments)-1].End
	segments = append(segments, Segment{Start: last + maxChunkGap + 1, End: last + maxChunkGap + 2})

	chunks := groupSegments(segments)
	sizes := []int{}
	for _, chunk := range chunks {
		sizes = append(sizes, len(chunk))
	}
	if want := []int{maxSegmentsPerChunk, 5, 1}; !reflect.DeepEqual(sizes, want) {
		t.Fatalf("chunk sizes = %v, want %v", sizes, want)
	}
}

func TestResolveEncoder(t *testing.T) {
	for _, encoder := range []string{EncoderNVENC, EncoderX264} {
		if got, err := resolveEncoder(encoder); err != nil || got != encoder {
			t.Fatalf("resolveEncoder(%q) = %q, %v", encoder, got, err)
		}
	}
	if _, err := resolveEncoder("vp9"); err == nil {
		t.Fatal("resolveEncoder(vp9) = nil error, want error")
	}
}

func TestPreviewProxyArgsOptimizesForBrowserSeeking(t *testing.T) {
	args := previewProxyArgs(PreviewProxyOptions{
		InputPath:  "input.mov",
		OutputPath: "preview.mp4",
		Overwrite:  true,
	})

	want := []string{
		"-hide_banner",
		"-nostdin",
		"-progress", "pipe:1",
		"-stats",
		"-y",
		"-fflags", "+genpts",
		"-i", "input.mov",
		"-vf", "setpts=PTS-STARTPTS,scale='min(1280,iw)':-2",
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "24",
		"-pix_fmt", "yuv420p",
		"-g", "30",
		"-keyint_min", "30",
		"-sc_threshold", "0",
		"-bf", "0",
		"-avoid_negative_ts", "make_zero",
		"-af", "asetpts=PTS-STARTPTS",
		"-c:a", "aac",
		"-b:a", "128k",
		"-movflags", "+faststart",
		"preview.mp4",
	}

	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v, want %#v", args, want)
	}
}

func containsArg(args []string, value string) bool {
	for _, arg := range args {
		if arg == value {
			return true
		}
	}

	return false
}

func containsArgPair(args []string, key, value string) bool {
	for i := 0; i < len(args)-1; i++ {
		if args[i] == key && args[i+1] == value {
			return true
		}
	}

	return false
}

func indexOf(args []string, value string) int {
	for i, arg := range args {
		if arg == value {
			return i
		}
	}
	return -1
}

func TestPrepareSegmentsJoinsShortPiecesToNearerNeighbour(t *testing.T) {
	segments, err := PrepareSegments([]Segment{
		{Start: 0, End: 3},
		{Start: 3.5, End: 3.8}, // short, nearer to the previous piece
		{Start: 4.5, End: 7},
		{Start: 10, End: 10.2}, // short, but more than maxJoinGap from both
	}, 0, 0, 0, 0.5)
	if err != nil {
		t.Fatal(err)
	}

	want := []Segment{{Start: 0, End: 3.8}, {Start: 4.5, End: 7}, {Start: 10, End: 10.2}}
	if !reflect.DeepEqual(segments, want) {
		t.Fatalf("segments = %#v, want %#v", segments, want)
	}
}
