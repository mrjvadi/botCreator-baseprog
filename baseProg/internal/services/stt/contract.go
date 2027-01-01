package stt

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"time"

	"baseprog/internal/core"
)

// Contract constants of svc.v1.stt.transcribe (LAW-BASEPROG-STT-07).
const (
	Subject = "svc.v1.stt.transcribe"
	Scope   = "stt.transcribe"

	// MaxAudioBytes caps decoded audio so the base64 request stays
	// inside the 1 MiB bus payload cap.
	MaxAudioBytes = 700 * 1024
	// MaxDurationMS caps declared and measured voice duration.
	MaxDurationMS = 180_000
	// DefaultLanguage is the only promised language: TinyASR fa.
	DefaultLanguage = "fa"
	// ModelName is the engine/model identity reported in responses.
	ModelName = "tinyasr-fa"
	// FakeModelVersion labels every simulator transcript.
	FakeModelVersion = "fake-simulator"
)

// Contract error codes. Each is distinguishable by the caller and
// none carries raw internal text or transcript content.
const (
	CodeInvalidAudio        = "invalid_audio"
	CodeAudioTooLarge       = "audio_too_large"
	CodeDurationTooLong     = "duration_too_long"
	CodeUnsupportedLanguage = "unsupported_language"
	CodeUnsupportedFormat   = "unsupported_format"
	CodeQuotaExceeded       = "quota_exceeded"
	CodeQueueFull           = "queue_full"
	CodeModelUnavailable    = "model_unavailable"
	CodeTimeout             = "timeout"
	CodeDuplicateRequest    = "duplicate_request"
	CodeForbidden           = "forbidden"
	CodeUnavailable         = "unavailable"
)

func coded(code string, status int) error {
	return &core.CodedError{Code: code, Status: status}
}

// Request is the svc.v1.stt.transcribe body. It carries no identity
// field: identity comes from the signed delegation only, and the
// transport rejects identity fields in the body before this runs.
type Request struct {
	RequestID   string `json:"request_id"`
	Language    string `json:"language,omitempty"`
	Format      string `json:"format"`
	DurationMS  int64  `json:"duration_ms"`
	AudioBase64 string `json:"audio_base64"`
}

// Response is the transcription result of the same request. No
// confidence or segmentation is reported: the engine does not
// produce it and a guessed number is forbidden (STT-07).
type Response struct {
	RequestID      string `json:"request_id"`
	Text           string `json:"text"`
	Language       string `json:"language"`
	DurationMS     int64  `json:"duration_ms"`
	Model          string `json:"model"`
	ModelVersion   string `json:"model_version"`
	QuotaChargedMS int64  `json:"quota_charged_ms"`
}

var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{7,127}$`)

var supportedFormats = map[string]bool{
	"wav": true, "ogg": true, "opus": true, "mp3": true,
}

// validated is a request after contract validation: decoded audio,
// the quota reserve basis, and the settle basis. The audio slice is
// request-scoped and wiped by the caller after transcription.
type validated struct {
	req       Request
	audio     []byte
	reserveMS int64
	settleMS  int64
}

// parseRequest strictly decodes and validates one request body.
// Invalid input never consumes quota (STT-06): every rejection here
// happens before any reservation.
func parseRequest(body []byte) (*validated, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	var req Request
	if err := dec.Decode(&req); err != nil {
		return nil, coded(CodeInvalidAudio, 400)
	}
	if dec.More() {
		return nil, coded(CodeInvalidAudio, 400)
	}
	if !requestIDPattern.MatchString(req.RequestID) {
		return nil, coded(CodeInvalidAudio, 400)
	}
	req.Language = strings.ToLower(strings.TrimSpace(req.Language))
	if req.Language == "" {
		req.Language = DefaultLanguage
	}
	if req.Language != DefaultLanguage {
		return nil, coded(CodeUnsupportedLanguage, 400)
	}
	req.Format = strings.ToLower(strings.TrimSpace(req.Format))
	if !supportedFormats[req.Format] {
		return nil, coded(CodeUnsupportedFormat, 400)
	}
	if req.DurationMS <= 0 {
		return nil, coded(CodeInvalidAudio, 400)
	}
	if req.DurationMS > MaxDurationMS {
		return nil, coded(CodeDurationTooLong, 400)
	}
	if req.AudioBase64 == "" || len(req.AudioBase64) > base64.StdEncoding.EncodedLen(MaxAudioBytes) {
		return nil, coded(CodeAudioTooLarge, 413)
	}
	audio, err := base64.StdEncoding.DecodeString(req.AudioBase64)
	if err != nil || len(audio) == 0 {
		return nil, coded(CodeInvalidAudio, 400)
	}
	if len(audio) > MaxAudioBytes {
		wipe(audio)
		return nil, coded(CodeAudioTooLarge, 413)
	}
	if err := sniffFormat(req.Format, audio); err != nil {
		wipe(audio)
		return nil, err
	}
	// Quota basis (STT-06/07 round 2): reserve and settle are both
	// max(declared valid duration, trustworthy measured duration).
	// Settle never returns below the declared valid duration and
	// never below the real duration counted from WAV samples with a
	// consistent header, Opus packets in CRC-valid Ogg pages, or MP3
	// frames. A forged or inconsistent header, or a compressed file
	// whose real duration cannot be counted, fails closed here
	// before any quota is reserved; no byte-rate estimate is used.
	measured, err := measuredDurationMS(req.Format, audio)
	if err != nil {
		wipe(audio)
		return nil, err
	}
	reserve := req.DurationMS
	if measured > reserve {
		reserve = measured
	}
	if reserve > MaxDurationMS {
		wipe(audio)
		return nil, coded(CodeDurationTooLong, 400)
	}
	return &validated{req: req, audio: audio, reserveMS: reserve, settleMS: reserve}, nil
}

// sniffFormat checks the magic bytes of the declared format so a
// mislabeled or non-audio payload is invalid input, not a worker
// crash. It is a contract gate, not a decoder.
func sniffFormat(format string, audio []byte) error {
	switch format {
	case "wav":
		if len(audio) < 44 || string(audio[0:4]) != "RIFF" || string(audio[8:12]) != "WAVE" {
			return coded(CodeInvalidAudio, 400)
		}
	case "ogg", "opus":
		if len(audio) < 4 || string(audio[0:4]) != "OggS" {
			return coded(CodeInvalidAudio, 400)
		}
	case "mp3":
		if len(audio) < 3 || !(string(audio[0:3]) == "ID3" ||
			(audio[0] == 0xFF && audio[1]&0xE0 == 0xE0)) {
			return coded(CodeInvalidAudio, 400)
		}
	}
	return nil
}

// requestTimeout bounds queue wait plus transcription from the
// audio duration (STT-07): measured processing ratio about 0.035 of
// audio length, plus a fixed queue allowance, capped below the
// 30 second transport handler cap.
func requestTimeout(durationMS int64) time.Duration {
	d := 5*time.Second + time.Duration(durationMS)*time.Millisecond/10
	if d > 25*time.Second {
		d = 25 * time.Second
	}
	if d < 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// validInstance checks the delegation instance shape: the key_id
// hash of an API key (64 hex chars) or a bounded instance id.
func validInstance(instance string) bool {
	if instance == "" || len(instance) > 64 {
		return false
	}
	for _, r := range instance {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.'
		if !ok {
			return false
		}
	}
	return true
}
