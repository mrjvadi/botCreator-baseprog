package stt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// RequestFunc sends one signed bus request as the music identity
// with the instance delegation and returns the reply body. Main
// wiring provides it from the bus credential of music; the reply
// must be signed by stt. A nil func means the bus is unavailable
// and voice search fails explicitly, never with a guessed result.
type RequestFunc func(ctx context.Context, instance string, body []byte) ([]byte, error)

// Client is the music-side caller of svc.v1.stt.transcribe.
type Client struct {
	Request RequestFunc
}

// Transcribe sends one request and decodes the response. Contract
// errors from stt keep their code so music can surface quota, queue,
// and model states distinctly.
func (c Client) Transcribe(ctx context.Context, instance string, req Request) (Response, error) {
	if c.Request == nil {
		return Response{}, coded(CodeModelUnavailable, 503)
	}
	body, err := json.Marshal(req)
	if err != nil {
		return Response{}, coded(CodeInvalidAudio, 400)
	}
	reply, err := c.Request(ctx, instance, body)
	if err != nil {
		// Bus errors carry the stt contract code as their message
		// (natsapi maps CodedError); preserve known codes.
		if code := err.Error(); isContractCode(code) {
			return Response{}, coded(code, statusForCode(code))
		}
		return Response{}, fmt.Errorf("stt: request: %w", err)
	}
	var resp Response
	if err := json.Unmarshal(reply, &resp); err != nil {
		return Response{}, errors.New("stt: invalid response")
	}
	return resp, nil
}

func isContractCode(code string) bool {
	switch code {
	case CodeInvalidAudio, CodeAudioTooLarge, CodeDurationTooLong,
		CodeUnsupportedLanguage, CodeUnsupportedFormat, CodeQuotaExceeded,
		CodeQueueFull, CodeModelUnavailable, CodeTimeout,
		CodeDuplicateRequest, CodeForbidden, CodeUnavailable:
		return true
	}
	return false
}

func statusForCode(code string) int {
	switch code {
	case CodeAudioTooLarge:
		return 413
	case CodeQuotaExceeded, CodeQueueFull:
		return 429
	case CodeDuplicateRequest:
		return 409
	case CodeForbidden:
		return 403
	case CodeTimeout:
		return 504
	case CodeModelUnavailable, CodeUnavailable:
		return 503
	default:
		return 400
	}
}
