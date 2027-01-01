package fortune

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestWave2InvalidTimezoneDailyDegraded(t *testing.T) {
	if _, ok := loadTimezone("Not/AZone"); ok {
		t.Fatal("invalid timezone reported valid")
	}
	if _, ok := loadTimezone(""); ok {
		t.Fatal("empty timezone reported valid")
	}
	if _, ok := loadTimezone("Asia/Tehran"); !ok {
		t.Fatal("Asia/Tehran must be valid (tzdata or fixed offset)")
	}
	svc := &Service{tzInvalid: true, loc: time.UTC, now: time.Now}
	if _, err := svc.daily(context.Background(), []byte(`{}`)); err == nil || !strings.Contains(err.Error(), "timezone") {
		t.Fatalf("daily with invalid timezone err = %v", err)
	}
}
