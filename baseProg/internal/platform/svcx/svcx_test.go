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

// Checkpoint 96 probe: a panicking leader frees the key and every
// waiter; a later call with the same key runs fresh.
func TestRound2FlightPanicFreesWaiters(t *testing.T) {
	var f Flight
	started := make(chan struct{})
	release := make(chan struct{})
	leaderDone := make(chan error, 1)
	go func() {
		_, err := f.Do(context.Background(), "k", func() (any, error) {
			close(started)
			<-release
			panic("boom")
		})
		leaderDone <- err
	}()
	<-started
	waiterDone := make(chan error, 1)
	go func() {
		_, err := f.Do(context.Background(), "k", func() (any, error) { return 1, nil })
		waiterDone <- err
	}()
	time.Sleep(20 * time.Millisecond)
	close(release)
	for name, ch := range map[string]chan error{"leader": leaderDone, "waiter": waiterDone} {
		select {
		case err := <-ch:
			if err == nil {
				t.Fatalf("%s got nil error from panicking leader", name)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%s locked by panicking leader", name)
		}
	}
	val, err := f.Do(context.Background(), "k", func() (any, error) { return 7, nil })
	if err != nil || val.(int) != 7 {
		t.Fatalf("fresh call after panic: %v %v", val, err)
	}
}
