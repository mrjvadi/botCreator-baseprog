package apikeys

import "testing"

// LAW-BASEPROG-STT-06/07 round 2: music/voice-search requires its
// exact scope; a service-level music scope (or legacy "*") must not
// grant the voice endpoint.
func TestVoiceSearchRequiresExactScope(t *testing.T) {
	serviceLevel := Identity{Scopes: []string{"music"}}
	if serviceLevel.Allows("music", "voice-search") {
		t.Fatal("service-level music scope granted voice-search")
	}
	if !serviceLevel.Allows("music", "search") {
		t.Fatal("service-level music scope lost ordinary endpoints")
	}
	legacy := Identity{Scopes: []string{"*"}}
	if legacy.Allows("music", "voice-search") {
		t.Fatal("legacy * granted voice-search")
	}
	exact := Identity{Scopes: []string{"music/voice-search"}}
	if !exact.Allows("music", "voice-search") {
		t.Fatal("exact music/voice-search scope rejected")
	}
	if exact.Allows("music", "search") {
		t.Fatal("exact voice-search scope granted search")
	}
}
