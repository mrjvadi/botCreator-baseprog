package translation

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
)

// fakeProvider is an in-memory Translator used by every test in this
// package that doesn't need to exercise a specific adapter's HTTP
// contract. It records how many times each method was called (for
// cache/concurrency assertions) and can be told to fail.
type fakeProvider struct {
	mu            sync.Mutex
	translateHits int32
	detectHits    int32
	failWith      error
	langs         []Language
}

func (f *fakeProvider) Name() string { return "fake" }

func (f *fakeProvider) Translate(ctx context.Context, text, source, target string) (TranslateResult, error) {
	atomic.AddInt32(&f.translateHits, 1)
	if f.failWith != nil {
		return TranslateResult{}, f.failWith
	}
	select {
	case <-ctx.Done():
		return TranslateResult{}, ctx.Err()
	default:
	}
	result := TranslateResult{TranslatedText: "[" + target + "] " + text}
	if source == "auto" {
		result.DetectedLanguage = "en"
		result.Confidence = 0.87
	}
	return result, nil
}

func (f *fakeProvider) Detect(ctx context.Context, text string) (DetectResult, error) {
	atomic.AddInt32(&f.detectHits, 1)
	if f.failWith != nil {
		return DetectResult{}, f.failWith
	}
	return DetectResult{Language: "en", Confidence: 0.91}, nil
}

func (f *fakeProvider) Languages(ctx context.Context) ([]Language, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	if f.langs != nil {
		return f.langs, nil
	}
	return []Language{{Code: "en", Name: "English"}, {Code: "fa", Name: "Persian"}}, nil
}

var errFakeProvider = errors.New("fake provider failure")
