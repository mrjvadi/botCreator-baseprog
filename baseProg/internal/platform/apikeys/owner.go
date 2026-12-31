package apikeys

import (
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidOwner is returned when a credential owner is reserved or
// malformed. LAW-BASEPROG-TRAFFIC-04/15 and A2-P1-01: the platform
// bucket owner is reserved for baseprog's own background traffic; a
// customer key must never be able to claim it (that would read platform
// usage and bypass the traffic gate), and the same holds for the other
// internal bucket names. Owner identity comes from the credential
// record only, never from a request body.
var ErrInvalidOwner = errors.New("apikeys: invalid or reserved owner")

// reservedOwners are internal bucket names no customer credential may
// claim, compared case-insensitively after trimming.
var reservedOwners = map[string]bool{
	"platform":   true, // traffic platform/background bucket
	"legacy":     true, // legacy-key bucket
	"baseprog":   true,
	"creatorbot": true,
	"system":     true,
	"internal":   true,
	"admin":      true,
	"operator":   true,
	"traffic":    true,
}

// IsReservedOwner reports whether owner names an internal bucket.
func IsReservedOwner(owner string) bool {
	return reservedOwners[strings.ToLower(strings.TrimSpace(owner))]
}

// ValidateOwner checks a customer credential owner: non-empty, at most
// 64 chars, letters/digits plus '.', '_', '-' and '@' (no separators
// such as ':', '/' or whitespace that could smuggle a second identity
// into a key, index or subject), and not a reserved bucket name.
// It returns the trimmed owner.
func ValidateOwner(owner string) (string, error) {
	owner = strings.TrimSpace(owner)
	if owner == "" || len(owner) > 64 {
		return "", fmt.Errorf("%w: %q", ErrInvalidOwner, owner)
	}
	if IsReservedOwner(owner) {
		return "", fmt.Errorf("%w: %q is reserved", ErrInvalidOwner, owner)
	}
	for _, r := range owner {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' || r == '@'
		if !ok {
			return "", fmt.Errorf("%w: %q", ErrInvalidOwner, owner)
		}
	}
	return owner, nil
}
