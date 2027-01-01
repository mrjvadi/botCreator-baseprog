package music

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"baseprog/internal/core"
	"baseprog/internal/platform/providerhttp"
	"baseprog/internal/platform/traffic"
	"baseprog/internal/services/stt"
)

// VoiceTranscriber is music's view of the central stt service: one
// signed bus request on the music -> stt edge with the initiating
// instance delegation. Main wiring provides it; nil means the bus
// or stt is unavailable and voice search fails explicitly
// (LAW-BASEPROG-INTERNAL-10), never with a guessed result.
type VoiceTranscriber interface {
	Transcribe(ctx context.Context, instance string, req stt.Request) (stt.Response, error)
}

type voiceSearchRequest struct {
	Language    string  `json:"language,omitempty"`
	Format      string  `json:"format"`
	DurationMS  int64   `json:"duration_ms"`
	AudioBase64 string  `json:"audio_base64"`
	Limit       flexInt `json:"limit,omitempty"`
}

// voiceSearch is the customer-facing voice search endpoint
// (music.voice-search, scope music/voice-search). Identity comes
// from the API-key credential only: the traffic owner and key_id
// the transport stamped into ctx. A legacy or ownerless key has no
// instance identity and is rejected fail-closed. The voice is
// forwarded once to central stt, the transcript is shown in the
// response (proper names are a known weakness, STT-02) and searched
// approximately in the catalog; neither voice nor transcript is
// cached, logged, or stored here. Byte traffic of this operation is
// reported once by the transport of this endpoint with a unique
// report_id; stt does not re-report the same legs (STT-10).
func (s *Service) voiceSearch(ctx context.Context, body []byte) ([]byte, error) {
	owner, keyID := traffic.OwnerFromContext(ctx)
	if owner == traffic.PlatformOwner || keyID == "" {
		return nil, &core.CodedError{Code: stt.CodeForbidden, Status: 403}
	}
	if s.voice == nil {
		return nil, &core.CodedError{Code: stt.CodeModelUnavailable, Status: 503}
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	var req voiceSearchRequest
	if err := dec.Decode(&req); err != nil || dec.More() {
		return nil, fmt.Errorf("%w: invalid voice search request", core.ErrBadRequest)
	}
	limit := int(req.Limit)
	if limit < 0 {
		return nil, fmt.Errorf("%w: limit out of range", core.ErrBadRequest)
	}
	if limit == 0 || limit > 50 {
		limit = 20
	}
	requestID, err := newVoiceRequestID()
	if err != nil {
		return nil, &core.CodedError{Code: stt.CodeUnavailable, Status: 503}
	}
	resp, err := s.voice.Transcribe(ctx, keyID, stt.Request{
		RequestID:   requestID,
		Language:    req.Language,
		Format:      req.Format,
		DurationMS:  req.DurationMS,
		AudioBase64: req.AudioBase64,
	})
	if err != nil {
		return nil, err
	}
	items := []ReleaseSummary{}
	if s.store != nil && strings.TrimSpace(resp.Text) != "" {
		found, err := s.store.QueryReleases(ctx, Filter{
			Query: resp.Text, Mode: "search", Limit: limit,
		})
		if err != nil {
			return nil, err
		}
		if found != nil {
			items = found
		}
		for i := range items {
			items[i].CoverArtURL = providerhttp.ValidURL(items[i].CoverArtURL, "coverartarchive.org", ".archive.org")
		}
	}
	return json.Marshal(map[string]any{
		"transcript":       resp.Text,
		"language":         resp.Language,
		"model":            resp.Model,
		"model_version":    resp.ModelVersion,
		"quota_charged_ms": resp.QuotaChargedMS,
		"count":            len(items),
		"releases":         items,
	})
}

func newVoiceRequestID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "voice-" + hex.EncodeToString(b), nil
}
