package setup

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDownloadVerifiesChecksum(t *testing.T) {
	body := "model bytes"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body))
	}))
	defer server.Close()

	sum := sha256.Sum256([]byte(body))
	dest := filepath.Join(t.TempDir(), "model.bin")

	var lastDone int64
	if err := Download(context.Background(), server.URL, dest, hex.EncodeToString(sum[:]), func(done, total int64) { lastDone = done }); err != nil {
		t.Fatalf("download: %v", err)
	}
	if got, _ := os.ReadFile(dest); string(got) != body {
		t.Fatalf("contents = %q", got)
	}
	if lastDone != int64(len(body)) {
		t.Fatalf("progress done = %d, want %d", lastDone, len(body))
	}

	bad := filepath.Join(t.TempDir(), "bad.bin")
	err := Download(context.Background(), server.URL, bad, strings.Repeat("0", 64), nil)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("err = %v, want checksum mismatch", err)
	}
	if _, err := os.Stat(bad); !os.IsNotExist(err) {
		t.Fatalf("corrupt download left a file behind: %v", err)
	}
	if _, err := os.Stat(bad + ".partial"); !os.IsNotExist(err) {
		t.Fatalf("partial file left behind: %v", err)
	}
}

func TestExtractZipRejectsPathTraversal(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "evil.zip")
	writeZip(t, archive, map[string]string{"../escape.txt": "nope"})

	if err := ExtractZip(archive, filepath.Join(dir, "out")); err == nil {
		t.Fatal("extract = nil error, want path traversal error")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); !os.IsNotExist(err) {
		t.Fatal("zip entry escaped the destination")
	}
}

func TestExtractZipAndFindFile(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "runtime.zip")
	writeZip(t, archive, map[string]string{"pkg/crisper-whisper": "bin", "pkg/README.md": "docs"})

	out := filepath.Join(dir, "out")
	if err := ExtractZip(archive, out); err != nil {
		t.Fatalf("extract: %v", err)
	}
	path, err := findFile(out, "crisper-whisper")
	if err != nil || path != filepath.Join(out, "pkg", "crisper-whisper") {
		t.Fatalf("findFile = %q, %v", path, err)
	}
}

func TestPlanInstall(t *testing.T) {
	only := func(tools ...string) func(...string) bool {
		return func(names ...string) bool {
			for _, name := range names {
				for _, tool := range tools {
					if name == tool {
						return true
					}
				}
			}
			return false
		}
	}

	cases := []struct {
		name         string
		goos         string
		has          func(...string) bool
		ffmpeg, wave bool
		commands     [][]string
		manual       int
	}{
		{name: "brew", goos: "darwin", has: only("brew"), ffmpeg: true, wave: true, commands: [][]string{{"brew", "install", "ffmpeg", "audiowaveform"}}},
		{name: "arch with yay", goos: "linux", has: only("pacman", "yay"), ffmpeg: true, wave: true, commands: [][]string{{"sudo", "pacman", "-S", "--needed", "--noconfirm", "ffmpeg"}, {"yay", "-S", "--needed", "--noconfirm", "audiowaveform"}}},
		{name: "arch without aur helper", goos: "linux", has: only("pacman"), wave: true, manual: 1},
		{name: "apt", goos: "linux", has: only("apt-get"), ffmpeg: true, wave: true, commands: [][]string{{"sudo", "apt-get", "install", "-y", "ffmpeg"}}, manual: 1},
		{name: "unknown", goos: "linux", has: only(), ffmpeg: true, wave: true, manual: 2},
		{name: "nothing missing", goos: "linux", has: only("pacman")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := planInstall(tc.goos, tc.has, tc.ffmpeg, tc.wave)
			if !reflect.DeepEqual(plan.Commands, tc.commands) {
				t.Fatalf("commands = %#v, want %#v", plan.Commands, tc.commands)
			}
			if len(plan.Manual) != tc.manual {
				t.Fatalf("manual = %#v, want %d entries", plan.Manual, tc.manual)
			}
		})
	}
}

func TestParseGPU(t *testing.T) {
	gpu, ok := parseGPU("NVIDIA GeForce RTX 3060 Ti, 580.95.05\n")
	if !ok || gpu.Name != "NVIDIA GeForce RTX 3060 Ti" || gpu.Driver != 580 {
		t.Fatalf("parseGPU = %#v, %v", gpu, ok)
	}
	if _, ok := parseGPU(""); ok {
		t.Fatal("parseGPU(empty) = ok, want not ok")
	}
}

func TestExtractTarGzRejectsPathTraversal(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "evil.tar.gz")
	file, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "../escape", Mode: 0o644, Size: 4, Typeflag: tar.TypeReg})
	tw.Write([]byte("nope"))
	tw.Close()
	gz.Close()
	file.Close()

	if err := ExtractTarGz(archive, filepath.Join(dir, "out")); err == nil {
		t.Fatal("extract = nil error, want path traversal error")
	}
	if _, err := os.Stat(filepath.Join(dir, "escape")); !os.IsNotExist(err) {
		t.Fatal("tar entry escaped the destination")
	}
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	writer := zip.NewWriter(file)
	for name, contents := range files {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		entry.Write([]byte(contents))
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
}
