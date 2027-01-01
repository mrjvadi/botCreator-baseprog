package music

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"baseprog/internal/core"
	"baseprog/internal/platform/traffic"
	"baseprog/internal/services/stt"
)

type fakeVoice struct {
	instance string
	req      stt.Request
	err      error
}

func (f *fakeVoice) Transcribe(ctx context.Context, instance string, req stt.Request) (stt.Response, error) {
	f.instance = instance
	f.req = req
	if f.err != nil {
		return stt.Response{}, f.err
	}
	return stt.Response{
		RequestID: req.RequestID, Text: "fake transcript", Language: "fa",
		Model: stt.ModelName, ModelVersion: stt.FakeModelVersion, QuotaChargedMS: 3000,
	}, nil
}

// LAW-BASEPROG-STT-02/06: voice-search identity comes from the
// API-key credential only, the transcript is shown to the user, and
// a request without an instance identity fails closed.
func TestVoiceSearchIdentityAndTranscript(t *testing.T) {
	voice := &fakeVoice{}
	svc := &Service{voice: voice}
	body := []byte(`{"language":"fa","format":"wav","duration_ms":3000,"audio_base64":"UklGRg=="}`)

	if _, err := svc.voiceSearch(context.Background(), body); err == nil {
		t.Fatal("voice search without credential identity must fail closed")
	}
	if voice.instance != "" {
		t.Fatal("stt called without identity")
	}

	keyID := strings.Repeat("b", 64)
	ctx := traffic.WithOwner(context.Background(), "owner-1", keyID)
	out, err := svc.voiceSearch(ctx, body)
	if err != nil {
		t.Fatal(err)
	}
	if voice.instance != keyID {
		t.Fatalf("instance = %q, want key_id from credential", voice.instance)
	}
	if voice.req.RequestID == "" {
		t.Fatal("request_id must be generated unique per operation")
	}
	var resp map[string]any
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	if resp["transcript"] != "fake transcript" || resp["model_version"] != stt.FakeModelVersion {
		t.Fatalf("response = %v", resp)
	}

	// Contract errors keep their code; nil voice is explicit
	// model_unavailable, never a guessed result.
	voice.err = &core.CodedError{Code: stt.CodeQuotaExceeded, Status: 429}
	if _, err := svc.voiceSearch(ctx, body); err == nil {
		t.Fatal("quota error swallowed")
	} else {
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != stt.CodeQuotaExceeded {
			t.Fatalf("err = %v, want quota_exceeded", err)
		}
	}
	if _, err := (&Service{}).voiceSearch(ctx, body); err == nil {
		t.Fatal("nil voice must be unavailable")
	}
}
