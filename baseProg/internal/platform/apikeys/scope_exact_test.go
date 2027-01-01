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

// Wave-1 API sensitive endpoints require their exact scope
// (LAW-BASEPROG-API-06/08/16).
func TestWave1APIExactScopes(t *testing.T) {
	for _, ep := range [][2]string{
		{"validation", "risk"}, {"links", "create"}, {"links", "disable"},
		{"telegram", "bot-register"}, {"telegram", "send"},
	} {
		serviceLevel := Identity{Scopes: []string{ep[0]}}
		if serviceLevel.Allows(ep[0], ep[1]) {
			t.Fatalf("service-level %s scope granted %s", ep[0], ep[1])
		}
		legacy := Identity{Scopes: []string{"*"}, Legacy: true}
		if legacy.Allows(ep[0], ep[1]) {
			t.Fatalf("legacy * granted %s/%s", ep[0], ep[1])
		}
		exact := Identity{Scopes: []string{ep[0] + "/" + ep[1]}}
		if !exact.Allows(ep[0], ep[1]) {
			t.Fatalf("exact %s/%s scope rejected", ep[0], ep[1])
		}
	}
	// Ordinary endpoints still work with a service-level scope.
	if !(Identity{Scopes: []string{"toolkit"}}).Allows("toolkit", "validate") {
		t.Fatal("toolkit service scope rejected for validate")
	}
}
