package deepgram

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	defaultModel       = "nova-3"
	defaultContentType = "audio/mp3"
)

type TranscribeOptions struct {
	AudioPath      string
	ContentType    string
	Model          string
	Language       string
	DetectLanguage bool
	FillerWords    bool
	Punctuate      bool
	Utterances     bool
}

type TranscriptionResponse struct {
	Metadata Metadata `json:"metadata"`
	Results  Results  `json:"results"`
}

type Metadata struct {
	RequestID string  `json:"request_id"`
	Duration  float64 `json:"duration"`
	Channels  int     `json:"channels"`
}

type Results struct {
	Channels   []Channel   `json:"channels"`
	Utterances []Utterance `json:"utterances"`
}

type Channel struct {
	Alternatives []Alternative `json:"alternatives"`
}

type Alternative struct {
	Transcript string  `json:"transcript"`
	Confidence float64 `json:"confidence"`
	Words      []Word  `json:"words"`
}

type Word struct {
	Word           string  `json:"word"`
	PunctuatedWord string  `json:"punctuated_word"`
	Start          float64 `json:"start"`
	End            float64 `json:"end"`
	Confidence     float64 `json:"confidence"`
	Speaker        int     `json:"speaker,omitempty"`
}

type Utterance struct {
	Start      float64 `json:"start"`
	End        float64 `json:"end"`
	Confidence float64 `json:"confidence"`
	Channel    int     `json:"channel"`
	Transcript string  `json:"transcript"`
	Words      []Word  `json:"words"`
	Speaker    int     `json:"speaker,omitempty"`
	ID         string  `json:"id"`
}

func (c *Client) Transcribe(ctx context.Context, opts TranscribeOptions) (*TranscriptionResponse, error) {
	if c == nil {
		return nil, errors.New("deepgram client is required")
	}

	if c.APIKey == "" {
		return nil, errors.New("deepgram api key is required")
	}

	if opts.AudioPath == "" {
		return nil, errors.New("audio path is required")
	}

	audio, err := os.Open(opts.AudioPath)
	if err != nil {
		return nil, fmt.Errorf("open audio file: %w", err)
	}
	defer audio.Close()

	endpoint, err := c.transcribeURL(opts)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, audio)
	if err != nil {
		return nil, fmt.Errorf("create deepgram request: %w", err)
	}

	req.Header.Set("Authorization", "Token "+c.APIKey)
	req.Header.Set("Content-Type", cmp.Or(opts.ContentType, defaultContentType))

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("send deepgram request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read deepgram response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("deepgram request failed: status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var result TranscriptionResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("decode deepgram response: %w", err)
	}

	return &result, nil
}

func (c *Client) transcribeURL(opts TranscribeOptions) (string, error) {
	endpoint, err := url.Parse(c.baseURL() + "/v1/listen")
	if err != nil {
		return "", fmt.Errorf("parse deepgram url: %w", err)
	}

	query := endpoint.Query()
	query.Set("model", cmp.Or(opts.Model, defaultModel))
	if opts.DetectLanguage {
		query.Set("detect_language", "true")
	} else if opts.Language != "" {
		query.Set("language", opts.Language)
	}
	query.Set("filler_words", strconv.FormatBool(opts.FillerWords))
	query.Set("punctuate", strconv.FormatBool(opts.Punctuate))
	query.Set("utterances", strconv.FormatBool(opts.Utterances))
	endpoint.RawQuery = query.Encode()

	return endpoint.String(), nil
}

func (r *TranscriptionResponse) Transcript() string {
	if r == nil || len(r.Results.Channels) == 0 || len(r.Results.Channels[0].Alternatives) == 0 {
		return ""
	}

	return r.Results.Channels[0].Alternatives[0].Transcript
}

func (r *TranscriptionResponse) Words() []Word {
	if r == nil || len(r.Results.Channels) == 0 || len(r.Results.Channels[0].Alternatives) == 0 {
		return nil
	}

	return r.Results.Channels[0].Alternatives[0].Words
}
