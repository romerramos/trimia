# Trimia

Trimia removes silence and filler words from videos. It extracts WAV audio with ffmpeg, transcribes the audio with whisper.cpp, builds clean speech segments, and renders a new video that keeps only the selected segments.

## Requirements

- Go 1.25.1 or newer
- `ffmpeg` and `ffprobe` installed and available in `PATH`
- `audiowaveform` installed and available in `PATH` for timeline waveform generation
- `whisper-cli` from whisper.cpp
- A whisper.cpp model file. `ggml-small.bin` is the recommended starting point for Spanish content.

On macOS, media dependencies can be installed with Homebrew:

```sh
brew install ffmpeg audiowaveform
```

On Debian/Ubuntu, install ffmpeg from apt and audiowaveform from the BBC package repository:

```sh
sudo apt update
sudo apt install ffmpeg wget gnupg
wget -qO - https://apt.bbc.com/repo/bbc.gpg.key | sudo gpg --dearmor -o /usr/share/keyrings/bbc-archive-keyring.gpg
echo "deb [signed-by=/usr/share/keyrings/bbc-archive-keyring.gpg] https://apt.bbc.com/repo/apt/debian stable main" | sudo tee /etc/apt/sources.list.d/bbc.list
sudo apt update
sudo apt install audiowaveform
```

On Arch Linux, install ffmpeg from pacman and audiowaveform from the AUR:

```sh
sudo pacman -S ffmpeg
yay -S audiowaveform
```

On Windows, install ffmpeg and audiowaveform with Chocolatey:

```powershell
choco install ffmpeg audiowaveform
```

## Setup

### Install Released Binary

Install the latest release on Linux or macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/romerramos/trimia/main/core/scripts/install.sh | sh
```

By default, the installer places `trimia` in `$HOME/.local/bin` and does not ask for `sudo`. If that directory is not in your `PATH`, the installer prints the shell line to add.

Install a specific release tag:

```sh
curl -fsSL https://raw.githubusercontent.com/romerramos/trimia/main/core/scripts/install.sh | VERSION=v0.1.0 sh
```

Install to a custom directory:

```sh
curl -fsSL https://raw.githubusercontent.com/romerramos/trimia/main/core/scripts/install.sh | INSTALL_DIR="$HOME/.local/bin" sh
```

If you prefer to inspect the installer before running it:

```sh
curl -fsSL https://raw.githubusercontent.com/romerramos/trimia/main/core/scripts/install.sh -o install.sh
less install.sh
sh install.sh
```

Run the same latest-release command again to update Trimia to the newest GitHub release.

The installer downloads from GitHub Releases, verifies the archive against `checksums.txt`, and installs the `trimia` binary. It supports Linux and macOS on `amd64` and `arm64`. It only writes to the selected install directory.

### Build From Source

Install Go dependencies:

```sh
cd core
go mod download
```

### Setup wizard

Run the setup wizard after installing Trimia:

```sh
trimia setup
```

The wizard first checks for ffmpeg, ffprobe and audiowaveform and offers to install any that are missing with your package manager (Homebrew, pacman/yay, apt, dnf, winget or Chocolatey). It then shows a menu where you can set up any of the transcription providers, in any order, and choose the default:

- **whisper.cpp** (local, free). Trimia installs `whisper-cli` with Homebrew on macOS, or builds it from source (needs git, cmake and a C++ compiler), and downloads the model you pick.
- **CrisperWhisper** (local, free). [CrisperWhisper](https://github.com/nyrahealth/CrisperWhisper) is a Whisper fine-tune that writes down every "um", "eh" and false start, with precise word timestamps. Trimia installs the official package with [uv](https://github.com/astral-sh/uv), which brings its own private copy of Python into `~/.trimia`, so you don't need Python installed. Choose the CPU version (about 1 GB) or, with an NVIDIA GPU on Linux or Windows, the much faster GPU version (about 4 GB). The models are licensed for non-commercial research use only.
- **Deepgram** (cloud, paid). Saves your API key.

Downloads of uv, whisper.cpp models and other files are verified against their SHA-256 checksums, and everything is stored in `~/.trimia`. The chosen paths and the default provider are saved in `~/.trimia/config.json`. If you run `trimia` before setting up a provider, it offers to open the wizard.

You can switch the default provider later with `trimia provider`.

Environment variables override the wizard's settings, which is useful for servers and CI:

```sh
TRIMIA_WHISPER_CPP_BINARY=/path/to/whisper-cli
TRIMIA_WHISPER_CPP_MODEL=/path/to/ggml-small.bin
TRIMIA_CRISPERWHISPER_PYTHON=/path/to/venv/bin/python   # with crisperwhisper installed
TRIMIA_CRISPERWHISPER_MODEL=small                       # small, medium, turbo or large
TRIMIA_CRISPERWHISPER_DEVICE=cpu                        # cpu or cuda
```

When building from source, you can put these in a `.env` file in `core`.

Every provider detects the spoken language of each video. To skip detection, pass the language for that video, for example `trimia video.mp4 --language es`.

Whisper models tend to leave hesitations like "um" or "eh" out of the transcript. To keep them, Trimia sends whisper.cpp a short prompt full of fillers that matches the language (English, Spanish, or a neutral mix when the language is detected). Override it with `TRIMIA_WHISPER_CPP_PROMPT`, or set it to `-` to send no prompt.

To save a Deepgram API key directly:

```sh
trimia connect
```

You can create a Deepgram account and get your first $200 in credits for free at <https://deepgram.com/>.

Trimia uses the OS secure credential store when available. On Linux this is Secret Service, on macOS this is Keychain, and on Windows this is Credential Manager. If the OS secure store is unavailable, Trimia falls back to a plaintext JSON config file at `~/.trimia/config.json` with directory permissions `0700` and file permissions `0600`. This fallback is useful in WSL, where Secret Service is often not running by default, but it is not encrypted.

Show where Trimia is reading credentials from without printing the key:

```sh
trimia config
```

Remove saved credentials from both the OS secure store and the fallback config file:

```sh
trimia disconnect
```

Trimia checks saved Deepgram credentials only when that integration is used. If Deepgram is selected and no key is saved yet, Trimia prompts for it and saves it using the OS secure store first, then the fallback config file only if the secure store is unavailable.

For scripts or CI that still use Deepgram, you can also provide the key through the `DEEPGRAM_API_KEY` environment variable:

```sh
export DEEPGRAM_API_KEY=your_deepgram_api_key_here
```

When building from source, Deepgram credentials can also be placed in `core/.env`:

```sh
DEEPGRAM_API_KEY=your_deepgram_api_key_here
```

## Build

Build the binary into `dist/trimia`:

```sh
make build
```

Or run the Go build command directly:

```sh
mkdir -p dist
cd core
go build -o ../dist/trimia ./cmd/trimia
```

## Run

Run with an input video path:

```sh
./dist/trimia demo.mov
```

Or use the explicit flag:

```sh
./dist/trimia --input demo.mov
```

When using `make run`, pass the input path:

```sh
make run INPUT=demo.mov
```

By default, Trimia writes next to the input as `<input-name>_trimia.mp4`. You can choose an explicit output path:

```sh
./dist/trimia demo.mov --output demo_trimmed.mp4
```

## HTTP API

Run the local API server for the future SvelteKit app:

```sh
cd core
go run ./cmd/trimia serve \
  --addr 127.0.0.1:3333 \
  --data-dir ../tmp/api \
  --upload-token-secret "$TRIMIA_UPLOAD_TOKEN_SECRET" \
  --allowed-origin http://localhost:5173
```

The API keeps uploaded videos and rendered outputs on the Go server. Clients should use IDs and URLs instead of filesystem paths.

For browser uploads from the SvelteKit app, set the same `TRIMIA_UPLOAD_TOKEN_SECRET` in `web/.env` and `core/.env`. The protected `/upload` page signs a short-lived JWT after checking Better Auth, then the browser uploads directly to Trimia. This keeps large files out of the SvelteKit request pipeline and allows multi-GB uploads. Uploaded files are stored under `<data-dir>/uploads`. The API defaults to a 5 GiB upload ceiling; override it with `--max-upload-bytes` or `TRIMIA_MAX_UPLOAD_BYTES`.

When started from `core`, the API loads `core/.env`, prints its non-secret upload configuration, and logs each request with status and duration. Upload token failures are logged with a specific reason, such as `invalid jwt signature` or `expired token`. Logs default to compact `human` output; set `TRIMIA_LOG_FORMAT=json` or pass `--log-format json` for structured logs.

The API uses the selected transcription provider. If no provider is selected, it uses whisper.cpp when `TRIMIA_WHISPER_CPP_BINARY` points to the `whisper-cli` executable and `TRIMIA_WHISPER_CPP_MODEL` points to a model file; otherwise it falls back to Deepgram. The whisper.cpp transcriber writes JSON with segment and token timing, so the Studio transcript can seek the video when a word is clicked.

Minimal flow:

1. Upload media with `POST /api/media` using multipart form field `file`.
2. Start analysis with `POST /api/jobs`.
3. Poll `GET /api/jobs/{jobId}` until `status` is `awaiting_confirmation`.
4. Read proposed segments with `GET /api/jobs/{jobId}/segments`.
5. Save edited segments with `PUT /api/jobs/{jobId}/segments`.
6. Start rendering with `POST /api/jobs/{jobId}/render`.
7. Poll `GET /api/jobs/{jobId}/render` until `status` is `completed`.
8. Download the final video from `GET /api/jobs/{jobId}/download`.

Create an analysis job:

```json
{
  "mediaId": "med_abc123",
  "options": {
    "removeSilence": true,
    "removeFillerWords": true,
    "language": "",
    "detectLanguage": true,
    "cutStyle": "gentle"
  }
}
```

`cutStyle` is one of the [cut styles](#cut-styles) and defaults to `gentle`. `GET /api/jobs/{jobId}/segments` returns the job's `cutStyle`, the available `cutStyles`, and `pieces`: the parts of the input the render keeps, after the style's padding and joining. Show these to preview the result exactly.

Save reviewed segments:

```json
{
  "baseVersion": 1,
  "segments": [
    {
      "id": "seg_001",
      "start": 0.35,
      "end": 8.95,
      "text": "Today we're going to look at the first prototype.",
      "source": "whispercpp",
      "included": true
    }
  ],
  "cutStyle": "relaxed"
}
```

`cutStyle` is optional and changes the job's cut style without analyzing again; the response includes the new `pieces`. Segments can be edited and rendered again after a render completes.

Start a render:

```json
{
  "segmentVersion": 2,
  "output": {
    "filename": "demo_trimia.mp4",
    "overwrite": true
  },
  "renderOptions": {
    "renderMode": "segments",
    "encoder": "auto",
    "maxHeight": 1080,
    "preset": "veryfast",
    "crf": 18,
    "audioRate": "320k"
  }
}
```

## CLI Options

Common options:

```sh
./dist/trimia \
  demo.mov \
  --output demo_trimmed.mp4 \
  --language en \
  --cuts relaxed
```

### Cut styles

`--cuts` sets how much of the pauses Trimia keeps. Cuts only land where the audio is actually quiet, and every cut gets a short audio fade.

| Style | Keeps pauses under | Notes |
| --- | --- | --- |
| `tight` | ~0.2 s | Cuts nearly every pause; fastest pace, can feel choppy. |
| `snappy` | ~0.4 s | |
| `gentle` (default) | ~0.5 s | Kept pieces are at least 0.5 s, so cuts are spaced out. |
| `relaxed` | ~0.7 s | Only long pauses are cut. |

The detailed flags `--pre-roll`, `--post-roll`, `--merge-gap` and `--min-piece` override single settings of the chosen style, for example `--cuts gentle --min-piece 1`.

Available flags:

- Positional input: input video path, for example `trimia demo.mov`.
- `--input`: input video path, as an alternative to the positional argument.
- `--output`: output video path. Defaults to `<input-name>_trimia.mp4` next to the input.
- `--overwrite`: overwrite the output file. Defaults to `true`.
- `--language`: spoken language code, for example `en` or `es`. Leave empty to detect it per video.
- `--detect-language`: ask the transcriber to detect the spoken language. Defaults to `true`.
- `--cuts`: cut style, `tight`, `snappy`, `gentle` or `relaxed` (see [Cut styles](#cut-styles)). Defaults to `gentle`.
- `--pre-roll`: override the cut style's seconds kept before each speech segment.
- `--post-roll`: override the cut style's seconds kept after each speech segment.
- `--merge-gap`: override the cut style's longest pause (after pre- and post-roll) that is kept instead of cut.
- `--min-piece`: override the cut style's shortest kept piece; shorter pieces are joined to their nearer neighbour.
- `--keep-temp-files`: keep the intermediate extracted audio file. Defaults to `false`.
- `--log-dir`: write a timestamped run log to the given directory.
- `--render-mode`: video render mode, either `segments` or `filter`. `segments` renders the video in parts of up to 50 cuts, decoding each part once. Defaults to `segments`.
- `--encoder`: video encoder, `auto`, `nvenc` or `x264`. `auto` uses the NVIDIA GPU (NVENC) when one is available, which is about twice as fast for 4K video with slightly larger files, and otherwise x264 on the CPU. Defaults to `auto`.
- `--preset`: encoding speed preset, using x264 names (`ultrafast` to `veryslow`); NVENC uses the closest equivalent. Defaults to `veryfast`.
- `--crf`: video quality. Lower means higher quality. With NVENC it sets a constant quality (`-cq`) that matches x264's quality. Defaults to `18`.
- `--max-height`: limit the output height in pixels, keeping the aspect ratio, for example `1080` to turn a 4K recording into 1080p. Never upscales. Defaults to `0` (keep the input size).
- `--audio-rate`: output audio bitrate. Defaults to `320k`.

## Logs

To write a run log:

```sh
./dist/trimia demo.mov --log-dir tmp
```

Trimia prints the generated log path and a `tail -f` command when logging is enabled.

## Development

Run tests:

```sh
make test
```

Or:

```sh
cd core
go test ./...
```

Remove build artifacts:

```sh
make clean
```

## Releases

Releases are built by GitHub Actions with GoReleaser when a `v*` tag is pushed. The workflow verifies that the tagged commit is reachable from `main` before publishing.

Create a release from `main`:

```sh
git checkout main
git pull origin main
git tag v0.1.0
git push origin v0.1.0
```

GoReleaser publishes archives for Linux, macOS, and Windows on `amd64` and `arm64`, plus a `checksums.txt` file used by the installer.
