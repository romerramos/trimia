package setup

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// uv (github.com/astral-sh/uv) is a single binary that installs Python and
// Python packages. Trimia uses it to run CrisperWhisper without asking users
// to install Python.
const (
	uvVersion    = "0.12.22"
	uvReleaseURL = "https://github.com/astral-sh/uv/releases/download/" + uvVersion + "/"
)

type uvAsset struct {
	Name   string
	SHA256 string
}

var uvAssets = map[string]uvAsset{
	"linux/amd64":   {Name: "uv-x86_64-unknown-linux-gnu.tar.gz", SHA256: "b9980552309f09c15172b8be828555e375097f16deb459795ce7bfd200380f0b"},
	"linux/arm64":   {Name: "uv-aarch64-unknown-linux-gnu.tar.gz", SHA256: "6f66a14e8239871fb477f9746c941fedfa77e8fe28a8bc7c07e1dc7f53a66712"},
	"darwin/amd64":  {Name: "uv-x86_64-apple-darwin.tar.gz", SHA256: "1b8a5b316883df2daf20fb9a446e5b230e01d947d57aba2694977c5ac5a7e98c"},
	"darwin/arm64":  {Name: "uv-aarch64-apple-darwin.tar.gz", SHA256: "5d714de09501a59393ceca78f4bc232a50478729640d251907160299b2a93ddd"},
	"windows/amd64": {Name: "uv-x86_64-pc-windows-msvc.zip", SHA256: "ea1397797a0ca15f63516dd0f49c2dde9776db9be5861cab152ebe8ad199894d"},
	"windows/arm64": {Name: "uv-aarch64-pc-windows-msvc.zip", SHA256: "6a42b919c2bb7135f07b4d1bb8e489f0eaab0bae039020573cc522d831e2d32e"},
}

// EnsureUV returns a uv executable: one already on PATH, one Trimia downloaded
// before, or a fresh download into ~/.trimia/bin.
func EnsureUV(ctx context.Context) (string, error) {
	if path, err := exec.LookPath(uvBinaryName()); err == nil {
		return path, nil
	}
	binDir, err := Dir("bin")
	if err != nil {
		return "", err
	}
	target := filepath.Join(binDir, uvBinaryName())
	if fileExists(target) {
		return target, nil
	}

	asset, ok := uvAssets[runtime.GOOS+"/"+runtime.GOARCH]
	if !ok {
		return "", fmt.Errorf("uv has no download for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	tmpDir, err := os.MkdirTemp("", "trimia-uv-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	archive := filepath.Join(tmpDir, asset.Name)
	if err := Download(ctx, uvReleaseURL+asset.Name, archive, asset.SHA256, nil); err != nil {
		return "", err
	}
	if strings.HasSuffix(asset.Name, ".zip") {
		err = ExtractZip(archive, tmpDir)
	} else {
		err = ExtractTarGz(archive, tmpDir)
	}
	if err != nil {
		return "", fmt.Errorf("unpack uv: %w", err)
	}
	extracted, err := findFile(tmpDir, uvBinaryName())
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", err
	}
	if err := copyFile(extracted, target, 0o755); err != nil {
		return "", err
	}
	return target, nil
}

func uvBinaryName() string {
	if runtime.GOOS == "windows" {
		return "uv.exe"
	}
	return "uv"
}
