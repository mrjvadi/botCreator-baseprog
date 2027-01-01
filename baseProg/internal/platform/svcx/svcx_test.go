package svcx

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWave2FlexAndProviderSet(t *testing.T) {
	var v struct {
		N FlexInt  `json:"n"`
		B FlexBool `json:"b"`
	}
	if err := json.Unmarshal([]byte(`{"n":"42","b":"true"}`), &v); err != nil || v.N != 42 || !v.B {
		t.Fatalf("flex decode: %+v %v", v, err)
	}
	if err := json.Unmarshal([]byte(`{"n":null,"b":null}`), &v); err != nil || v.N != 0 || v.B {
		t.Fatalf("flex null: %+v %v", v, err)
	}
	set := ProviderSet(" News, RSS,,news ")
	if !set["news"] || !set["rss"] || len(set) != 2 {
		t.Fatalf("provider set: %v", set)
	}
}

func TestWave2FlightSingleflight(t *testing.T) {
	var f Flight
	var calls atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			val, err := f.Do(context.Background(), "k", func() (any, error) {
				calls.Add(1)
				time.Sleep(20 * time.Millisecond)
				return 7, nil
			})
			if err != nil || val.(int) != 7 {
				t.Errorf("flight: %v %v", val, err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("singleflight ran %d times, want 1", calls.Load())
	}
}
