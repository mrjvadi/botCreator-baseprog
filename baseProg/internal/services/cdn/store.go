// Package cdn is this platform's single file-caching/CDN hub. Direct
// uploads and the pull-through cache share one store; every file has a
// credential owner (legacy unowned files are the platform bucket) and
// list/get/delete are owner-only (LAW-BASEPROG-CDN-09). File bytes move
// on the raw listener; metadata endpoints are JSON (CDN-01).
package cdn

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"baseprog/internal/platform/diskcap"
)

var (
	ErrNotFound      = errors.New("cdn: file not found")
	ErrNotOwner      = errors.New("cdn: file belongs to another owner")
	ErrQuotaExceeded = errors.New("cdn: owner storage quota exceeded")
	ErrCorruptMeta   = errors.New("cdn: corrupt file metadata")
)

// PlatformOwner is the bucket for legacy unowned and platform files.
// It mirrors traffic.PlatformOwner without importing the traffic
// package into the store layer.
const PlatformOwner = "platform"

// DefaultOwnerQuotaBytes is the conservative explicit per-owner
// storage quota until the owner decides retention/quota policy
// (court owner decision 3). Config overrides it.
const DefaultOwnerQuotaBytes int64 = 1024 << 20

// Meta is one stored file's metadata sidecar.
type Meta struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	SourceURL   string    `json:"source_url,omitempty"`
	Owner       string    `json:"owner,omitempty"`
	UploadedAt  time.Time `json:"uploaded_at"`
}

// EffectiveOwner maps a legacy empty owner to the platform bucket.
func (m Meta) EffectiveOwner() string {
	if strings.TrimSpace(m.Owner) == "" {
		return PlatformOwner
	}
	return m.Owner
}

// Store keeps files under dir/<first 2 hex chars>/<id> plus a JSON
// sidecar. One Store instance is shared by the JSON endpoints, the
// raw listener and chart (injected by main); there is no second
// store over the same directory.
type Store struct {
	dir     string
	quota   int64
	diskCap int64 // LAW-BASEPROG-DISK-01 service cap; tests shrink it

	// mu guards only the small in-memory state (quota, in-flight
	// reservations, source index). It is never held across a file
	// copy or a directory scan, so a slow streaming upload cannot
	// block list/get/delete or a chart save (round 2).
	mu           sync.Mutex
	index        map[string]Meta // owner+"\x00"+normalized source URL -> meta
	indexInit    bool
	reserved     map[string]int64 // owner -> data bytes reserved by in-flight saves (owner quota)
	reservedDisk int64            // data + meta sidecar bytes reserved by in-flight saves (service disk cap)
	gen          int64            // bumped on every publish/delete; guards quota scans
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("cdn: create storage dir: %w", err)
	}
	s := &Store{dir: dir, quota: DefaultOwnerQuotaBytes, diskCap: diskcap.CapBytes, index: map[string]Meta{}, reserved: map[string]int64{}}
	if n, err := s.SweepOrphans(time.Hour); err != nil {
		log.Printf("cdn: orphan sweep: %v", err)
	} else if n > 0 {
		log.Printf("cdn: swept %d orphan file(s)", n)
	}
	return s, nil
}

// SetQuota sets the per-owner storage quota in bytes. Zero or
// negative restores the conservative default; unlimited storage is
// never a silent default.
func (s *Store) SetQuota(bytes int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if bytes <= 0 {
		bytes = DefaultOwnerQuotaBytes
	}
	s.quota = bytes
}

func (s *Store) Quota() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.quota
}

func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("cdn: generate id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func validID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (s *Store) paths(id string) (dataPath, metaPath string, err error) {
	if !validID(id) {
		return "", "", fmt.Errorf("cdn: invalid id %q", id)
	}
	sub := filepath.Join(s.dir, id[:2])
	return filepath.Join(sub, id), filepath.Join(sub, id+".json"), nil
}

// NormalizeSourceURL is the pull-through cache key form: scheme and
// host lowercased, default port and fragment dropped. Query stays:
// it can identify a different object.
func NormalizeSourceURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return strings.TrimSpace(raw)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	u.Host = host
	u.Fragment = ""
	u.RawFragment = ""
	return u.String()
}

func indexKey(owner, sourceURL string) string {
	if owner == "" {
		owner = PlatformOwner
	}
	return owner + "\x00" + NormalizeSourceURL(sourceURL)
}

// Save stores a platform-bucket file (legacy/internal callers).
func (s *Store) Save(data []byte, filename, contentType, sourceURL string) (Meta, error) {
	return s.SaveWithOwner(data, filename, contentType, sourceURL, PlatformOwner)
}

func (s *Store) SaveWithOwner(data []byte, filename, contentType, sourceURL, owner string) (Meta, error) {
	return s.saveReader(strings.NewReader(string(data)), int64(len(data)), filename, contentType, sourceURL, owner)
}

// SaveReaderWithOwner streams r to disk (never whole-file in memory),
// enforcing the owner quota before the file becomes visible.
func (s *Store) SaveReaderWithOwner(r io.Reader, filename, contentType, sourceURL, owner string) (Meta, error) {
	return s.saveReader(r, -1, filename, contentType, sourceURL, owner)
}

func (s *Store) saveReader(r io.Reader, knownSize int64, filename, contentType, sourceURL, owner string) (Meta, error) {
	if owner == "" {
		owner = PlatformOwner
	}
	// The meta sidecar is part of the real disk total, so its exact
	// byte count is reserved together with the data bytes (round 3,
	// inspector REJECT checkpoint 78: reserving data alone let an
	// exact-to-cap save publish its sidecar past the cap). The id
	// and timestamp are fixed before reserving, so the sidecar size
	// is exact for a known size and an exact ceiling (same fields,
	// size at its largest possible value) for an unknown size. The
	// sidecar counts toward the service disk cap only, never toward
	// the owner's storage quota, which stays data bytes.
	id, err := newID()
	if err != nil {
		return Meta{}, err
	}
	uploadedAt := time.Now().UTC()
	if uploadedAt.Nanosecond()%10 == 0 {
		// RFC3339Nano trims trailing zeros; a nonzero last digit
		// keeps the sidecar timestamp at a fixed 9 fractional
		// digits, so the reserved sidecar size is exact and an
		// exact-to-cap save is admitted to the byte.
		uploadedAt = uploadedAt.Add(time.Nanosecond)
	}
	metaFor := func(size int64) Meta {
		return Meta{ID: id, Filename: filename, ContentType: contentType, Size: size,
			SourceURL: sourceURL, Owner: owner, UploadedAt: uploadedAt}
	}
	sidecarLen := func(size int64) int64 {
		b, err := json.Marshal(metaFor(size))
		if err != nil {
			return 0 // Meta marshals infallibly; reconcile below re-checks exact bytes
		}
		return int64(len(b))
	}
	// Reserve up front, before any byte lands on disk; the copy
	// itself runs with no store lock held. A known size reserves
	// exactly itself plus its sidecar. An unknown size reserves a
	// capped allowance (the smaller of the owner's remaining quota
	// and the service disk cap's remaining bytes after its sidecar,
	// counting every other in-flight reservation) and the copy is
	// limited to that allowance, so a crossing stream is rejected
	// before writing past the cap, never copied first and deleted
	// after (LAW-BASEPROG-DISK-01).
	reserved := int64(0)     // data bytes claimed (owner quota)
	reservedDisk := int64(0) // data + sidecar bytes claimed (disk cap)
	allowance := knownSize
	if knownSize >= 0 {
		disk, err := s.reserveExact(owner, knownSize, sidecarLen(knownSize))
		if err != nil {
			return Meta{}, err
		}
		reserved, reservedDisk = knownSize, disk
	} else {
		allow, disk, err := s.reserveAllowance(owner, sidecarLen)
		if err != nil {
			return Meta{}, err
		}
		allowance, reserved, reservedDisk = allow, allow, disk
	}
	release := func() {
		if reserved > 0 || reservedDisk > 0 {
			s.releaseReservation(owner, reserved, reservedDisk)
			reserved, reservedDisk = 0, 0
		}
	}
	defer release()
	dataPath, metaPath, err := s.paths(id)
	if err != nil {
		return Meta{}, err
	}
	if err := os.MkdirAll(filepath.Dir(dataPath), 0o700); err != nil {
		return Meta{}, fmt.Errorf("cdn: create shard dir: %w", err)
	}
	// Exclusive create: an id collision can never overwrite a file.
	// The file is invisible to list/get until the meta sidecar is
	// published, so copying outside the lock exposes nothing.
	f, err := os.OpenFile(dataPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Meta{}, fmt.Errorf("cdn: create file: %w", err)
	}
	// The copy never writes past the reserved allowance: an
	// unknown-size stream is limited to it and one probe byte
	// detects overflow without writing it.
	copyFrom := r
	if knownSize < 0 {
		copyFrom = io.LimitReader(r, allowance)
	}
	size, copyErr := io.Copy(f, copyFrom)
	if copyErr == nil && knownSize < 0 && size == allowance {
		var probe [1]byte
		if n, _ := r.Read(probe[:]); n > 0 {
			copyErr = fmt.Errorf("%w: stream exceeds reserved allowance %d (owner quota or disk cap)", ErrQuotaExceeded, allowance)
		}
	}
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(dataPath)
		if copyErr != nil {
			return Meta{}, fmt.Errorf("cdn: write file: %w", copyErr)
		}
		return Meta{}, fmt.Errorf("cdn: write file: %w", closeErr)
	}
	// Reconcile the reservation with the exact published total
	// (data + exact sidecar bytes) before the sidecar lands: a
	// stream that grew past its declared size, or a sidecar larger
	// than its ceiling, claims the difference atomically first and
	// is rejected invisible if it no longer fits; unused allowance
	// is released. After this, reservedDisk equals the exact real
	// bytes this save will add, so the disk total can never cross
	// the cap at publish.
	meta := metaFor(size)
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		os.Remove(dataPath)
		return Meta{}, fmt.Errorf("cdn: marshal meta: %w", err)
	}
	dataExtra := size - reserved
	if dataExtra < 0 {
		dataExtra = 0
	}
	diskExtra := size + int64(len(metaBytes)) - reservedDisk
	if diskExtra < 0 {
		diskExtra = 0
	}
	if dataExtra > 0 || diskExtra > 0 {
		if err := s.reserveExtra(owner, dataExtra, diskExtra); err != nil {
			os.Remove(dataPath)
			return Meta{}, err
		}
		reserved += dataExtra
		reservedDisk += diskExtra
	}
	if size < reserved {
		s.releaseReservation(owner, reserved-size, 0)
		reserved = size
	}
	if total := size + int64(len(metaBytes)); total < reservedDisk {
		s.releaseReservation(owner, 0, reservedDisk-total)
		reservedDisk = total
	}
	if err := writeFileAtomic(metaPath, metaBytes); err != nil {
		os.Remove(dataPath)
		return Meta{}, fmt.Errorf("cdn: write meta: %w", err)
	}
	if sourceURL != "" {
		s.ensureIndex()
		s.mu.Lock()
		s.index[indexKey(owner, sourceURL)] = meta
		s.mu.Unlock()
	}
	// The reservation is released by the deferred release: until
	// then used+reserved double-counts this file briefly, which is
	// conservative (never over-admits).
	return meta, nil
}

// scanUsage measures, in one walk, the owner's stored bytes (meta
// Size) and the store's real disk bytes: every regular file under
// dir, so data files, meta sidecars, audit.log and files without
// meta (orphans, in-flight copies) all count toward the service
// disk cap (LAW-BASEPROG-DISK-01 round 2).
func (s *Store) scanUsage(owner string) (ownerUsed, diskUsed int64, err error) {
	err = filepath.WalkDir(s.dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		diskUsed += info.Size()
		if filepath.Ext(d.Name()) == ".json" && filepath.Dir(path) != s.dir {
			b, err := os.ReadFile(path)
			if err != nil {
				return nil // vanishing sidecar; its bytes already counted
			}
			var m Meta
			if json.Unmarshal(b, &m) == nil && m.EffectiveOwner() == owner {
				ownerUsed += m.Size
			}
		}
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("cdn: measure storage dir: %w", err)
	}
	return ownerUsed, diskUsed, nil
}

// DiskUsageReport is the cdn service disk report from the same real
// measurement the guard enforces (all files plus in-flight
// reservations); the periodic reporter logs it and WarnIfNeeded
// fires at 80 percent.
func (s *Store) DiskUsageReport() (diskcap.Report, error) {
	_, diskUsed, err := s.scanUsage("")
	if err != nil {
		return diskcap.Report{}, err
	}
	s.mu.Lock()
	reserved := s.reservedDisk
	s.mu.Unlock()
	return diskcap.ReportFor("cdn", diskUsed+reserved), nil
}

// Reservation accounting is two-dimensional: data bytes claim the
// owner's storage quota, and data + meta sidecar bytes claim the
// service disk cap (LAW-BASEPROG-DISK-01 round 3). The sidecar of a
// new file is reserved before any byte lands, so publishing it can
// never push the real disk total past the cap; an exact-to-cap save
// (data + sidecar exactly filling the remaining bytes) is admitted
// and one byte more is rejected.
//
// claim atomically decides and records one reservation: the
// directory scan runs outside mu and a generation counter bumped on
// every publish/delete/release makes the scan+claim pair atomic in
// effect (if anything changed while scanning, the scan is redone
// instead of claiming against stale used bytes). decide runs under
// mu with the scanned totals and returns the data claim (owner
// quota) and disk claim (data + sidecar) to record, or an error to
// reject with nothing claimed. In-flight copy bytes counted in the
// scan and in reservations double-count briefly, which is
// conservative (never over-admits).
func (s *Store) claim(owner string, decide func(used, diskUsed, ownerReserved, totalDiskReserved int64) (dataClaim, diskClaim int64, err error)) (int64, int64, error) {
	for {
		s.mu.Lock()
		gen := s.gen
		s.mu.Unlock()
		used, diskUsed, err := s.scanUsage(owner)
		if err != nil {
			return 0, 0, err
		}
		diskcap.WarnIfNeeded("cdn", diskUsed)
		s.mu.Lock()
		if s.gen != gen {
			s.mu.Unlock()
			continue
		}
		if s.reserved == nil {
			s.reserved = map[string]int64{}
		}
		dataClaim, diskClaim, derr := decide(used, diskUsed, s.reserved[owner], s.reservedDisk)
		if derr != nil {
			s.mu.Unlock()
			return 0, 0, derr
		}
		s.reserved[owner] += dataClaim
		s.reservedDisk += diskClaim
		s.mu.Unlock()
		return dataClaim, diskClaim, nil
	}
}

// reserveExact claims a known-size save: data bytes against the
// owner quota and data + exact sidecar bytes against the whole
// service disk cap (real disk bytes plus every owner's in-flight
// disk reservation), checked under mu so concurrent claims
// serialize and cannot jointly cross the cap.
func (s *Store) reserveExact(owner string, data, sidecar int64) (diskClaim int64, err error) {
	if data < 0 || sidecar < 0 {
		return 0, fmt.Errorf("cdn: negative reservation")
	}
	_, disk, err := s.claim(owner, func(used, diskUsed, ownerReserved, totalDiskReserved int64) (int64, int64, error) {
		if err := diskcap.CheckCap(s.diskCap, diskUsed+totalDiskReserved, data+sidecar); err != nil {
			return 0, 0, err
		}
		if used+ownerReserved+data > s.quota {
			return 0, 0, fmt.Errorf("%w: owner %q uses %d of %d bytes", ErrQuotaExceeded, owner, used+ownerReserved, s.quota)
		}
		return data, data + sidecar, nil
	})
	return disk, err
}

// reserveExtra claims the reconciled difference after a copy (data
// growth past the declared size and/or exact sidecar over its
// ceiling) before publishing; either dimension may be zero.
func (s *Store) reserveExtra(owner string, dataExtra, diskExtra int64) error {
	_, _, err := s.claim(owner, func(used, diskUsed, ownerReserved, totalDiskReserved int64) (int64, int64, error) {
		if err := diskcap.CheckCap(s.diskCap, diskUsed+totalDiskReserved, diskExtra); err != nil {
			return 0, 0, err
		}
		if used+ownerReserved+dataExtra > s.quota {
			return 0, 0, fmt.Errorf("%w: owner %q uses %d of %d bytes", ErrQuotaExceeded, owner, used+ownerReserved, s.quota)
		}
		return dataExtra, diskExtra, nil
	})
	return err
}

// reserveAllowance claims the largest allowance an unknown-size
// stream may write: the smaller of the owner's remaining quota and
// the disk cap's remaining bytes after reserving the new file's
// meta sidecar. sidecarLen(size) is the exact sidecar byte count
// for a file of that size, so the allowance is solved exactly:
// allowance + sidecarLen(allowance) fills the remaining disk bytes
// to the byte when the disk cap is the binding limit (the digit
// count of size inside the sidecar is the only size dependence, so
// iterating to a fixed point is exact). Nothing fitting is a
// rejection before any byte is written.
func (s *Store) reserveAllowance(owner string, sidecarLen func(size int64) int64) (allowance, diskClaim int64, err error) {
	return s.claim(owner, func(used, diskUsed, ownerReserved, totalDiskReserved int64) (int64, int64, error) {
		quotaLeft := s.quota - used - ownerReserved
		diskLeft := s.diskCap - diskUsed - totalDiskReserved
		allow := quotaLeft
		if diskLeft < allow {
			allow = diskLeft
		}
		for {
			sidecar := sidecarLen(allow)
			next := quotaLeft
			if diskLeft-sidecar < next {
				next = diskLeft - sidecar
			}
			if next == allow {
				break
			}
			allow = next
			if allow < 0 {
				break
			}
		}
		if allow <= 0 {
			if diskLeft-sidecarLen(0) <= 0 {
				return 0, 0, fmt.Errorf("%w: service=cdn used=%d incoming=%d cap=%d", diskcap.ErrCapExceeded, diskUsed+totalDiskReserved, sidecarLen(0)+1, s.diskCap)
			}
			return 0, 0, fmt.Errorf("%w: owner %q uses %d of %d bytes", ErrQuotaExceeded, owner, used+ownerReserved, s.quota)
		}
		return allow, allow + sidecarLen(allow), nil
	})
}

func (s *Store) releaseReservation(owner string, data, disk int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reserved[owner] -= data; s.reserved[owner] <= 0 {
		delete(s.reserved, owner)
	}
	s.reservedDisk -= disk
	if s.reservedDisk < 0 {
		s.reservedDisk = 0
	}
	s.gen++
}

func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// OwnerUsage returns stored bytes for one owner.
func (s *Store) OwnerUsage(owner string) (int64, error) {
	files, err := s.scanFiles()
	if err != nil {
		return 0, err
	}
	var used int64
	for _, m := range files {
		if m.EffectiveOwner() == owner {
			used += m.Size
		}
	}
	return used, nil
}

func (s *Store) Open(id string) (path string, meta Meta, err error) {
	dataPath, metaPath, err := s.paths(id)
	if err != nil {
		return "", Meta{}, err
	}
	metaBytes, err := os.ReadFile(metaPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", Meta{}, ErrNotFound
	}
	if err != nil {
		return "", Meta{}, fmt.Errorf("cdn: read meta: %w", err)
	}
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return "", Meta{}, fmt.Errorf("%w: decode meta", ErrCorruptMeta)
	}
	// A tampered sidecar never redirects serving to another id.
	if meta.ID != id {
		return "", Meta{}, fmt.Errorf("%w: meta id mismatch", ErrCorruptMeta)
	}
	if _, err := os.Stat(dataPath); errors.Is(err, os.ErrNotExist) {
		return "", Meta{}, ErrNotFound
	}
	return dataPath, meta, nil
}

func (s *Store) GetMeta(id string) (Meta, error) {
	_, meta, err := s.Open(id)
	return meta, err
}

// GetMetaForOwner returns meta only to its owner; another owner's
// file is indistinguishable from missing to the caller.
func (s *Store) GetMetaForOwner(id, owner string) (Meta, error) {
	meta, err := s.GetMeta(id)
	if err != nil {
		return Meta{}, err
	}
	if meta.EffectiveOwner() != owner {
		return Meta{}, ErrNotFound
	}
	return meta, nil
}

// ensureIndex builds the source-URL index once, scanning outside
// mu so first use cannot stall saves/deletes.
func (s *Store) ensureIndex() {
	s.mu.Lock()
	if s.indexInit {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	files, err := s.scanFiles()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.indexInit {
		return
	}
	s.indexInit = true
	if err != nil {
		return
	}
	for _, m := range files {
		if m.SourceURL != "" {
			key := indexKey(m.EffectiveOwner(), m.SourceURL)
			if _, ok := s.index[key]; !ok {
				s.index[key] = m
			}
		}
	}
}

// FindBySourceURLForOwner is the owner-scoped pull-through lookup.
func (s *Store) FindBySourceURLForOwner(rawURL, owner string) (Meta, bool, error) {
	s.ensureIndex()
	s.mu.Lock()
	m, ok := s.index[indexKey(owner, rawURL)]
	s.mu.Unlock()
	if !ok {
		return Meta{}, false, nil
	}
	if _, err := s.GetMeta(m.ID); err != nil {
		s.mu.Lock()
		delete(s.index, indexKey(owner, rawURL))
		s.mu.Unlock()
		return Meta{}, false, nil
	}
	return m, true, nil
}

// FindBySourceURL keeps the platform-bucket lookup for internal
// callers; customer fetch uses the owner-scoped form.
func (s *Store) FindBySourceURL(rawURL string) (Meta, bool, error) {
	return s.FindBySourceURLForOwner(rawURL, PlatformOwner)
}

// Delete removes a file regardless of owner: internal/platform path
// only (chart deletes its own files via DeleteForOwner). Customer
// endpoints must use DeleteForOwner.
func (s *Store) Delete(id string) error {
	_, err := s.deleteAs(id, "", true)
	return err
}

// DeleteForOwner deletes only the caller's own file. Deleting a
// missing id is idempotent; deleting another owner's id is
// ErrNotFound and the file survives.
func (s *Store) DeleteForOwner(id, owner string) (bool, error) {
	return s.deleteAs(id, owner, false)
}

func (s *Store) deleteAs(id, owner string, internal bool) (bool, error) {
	dataPath, metaPath, err := s.paths(id)
	if err != nil {
		return false, err
	}
	meta, merr := s.GetMeta(id)
	if merr == ErrNotFound {
		// Idempotent: also clear a lone data orphan for this id.
		os.Remove(dataPath)
		return false, nil
	}
	if merr != nil {
		return false, merr
	}
	if !internal && meta.EffectiveOwner() != owner {
		return false, ErrNotFound
	}
	// Audit is fail-closed: the audit file is opened for append
	// BEFORE anything is removed. If it cannot be opened (broken
	// audit.log, full disk, permissions) the delete is refused
	// with an explicit error and the file survives — a delete is
	// never silently unaudited (round 2).
	audit, err := os.OpenFile(filepath.Join(s.dir, "audit.log"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return false, fmt.Errorf("cdn: audit delete %s: %w", id, err)
	}
	defer audit.Close()
	// Meta first: a crash leaves a sweepable data orphan, never a
	// listed file whose bytes are gone.
	if err := os.Remove(metaPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("cdn: delete meta: %w", err)
	}
	if err := os.Remove(dataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("cdn: delete file: %w", err)
	}
	s.mu.Lock()
	s.gen++
	if meta.SourceURL != "" {
		delete(s.index, indexKey(meta.EffectiveOwner(), meta.SourceURL))
	}
	s.mu.Unlock()
	if err := writeAuditDelete(audit, meta, owner, internal); err != nil {
		// The file is gone but the audit write failed after the
		// pre-open succeeded: say so explicitly, never pretend.
		return true, fmt.Errorf("cdn: audit delete %s: %w", id, err)
	}
	return true, nil
}

// writeAuditDelete appends one JSON line per delete and syncs it;
// the audit file is never rewritten or truncated by the store.
func writeAuditDelete(f *os.File, meta Meta, actor string, internal bool) error {
	if actor == "" {
		actor = PlatformOwner
	}
	rec := map[string]any{
		"at": time.Now().UTC(), "action": "delete", "id": meta.ID,
		"owner": meta.EffectiveOwner(), "actor": actor, "internal": internal,
		"size": meta.Size,
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// List returns every file newest first (internal/platform view).
func (s *Store) List() ([]Meta, error) {
	return s.scanFiles()
}

// ListForOwner returns only the caller's files, newest first.
func (s *Store) ListForOwner(owner string) ([]Meta, error) {
	all, err := s.List()
	if err != nil {
		return nil, err
	}
	out := make([]Meta, 0, len(all))
	for _, m := range all {
		if m.EffectiveOwner() == owner {
			out = append(out, m)
		}
	}
	return out, nil
}

// scanFiles reads every meta sidecar. It takes no store lock: a
// file being copied has no sidecar yet and is simply absent, and a
// sidecar vanishing mid-scan is skipped.
func (s *Store) scanFiles() ([]Meta, error) {
	shards, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("cdn: list storage dir: %w", err)
	}
	var out []Meta
	for _, shard := range shards {
		if !shard.IsDir() {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(s.dir, shard.Name()))
		if err != nil {
			log.Printf("cdn: list shard %s: %v", shard.Name(), err)
			continue
		}
		for _, e := range entries {
			if filepath.Ext(e.Name()) != ".json" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(s.dir, shard.Name(), e.Name()))
			if err != nil {
				log.Printf("cdn: read meta %s: %v", e.Name(), err)
				continue
			}
			var m Meta
			if err := json.Unmarshal(b, &m); err != nil {
				log.Printf("cdn: corrupt meta %s skipped", e.Name())
				continue
			}
			if m.ID != strings.TrimSuffix(e.Name(), ".json") {
				log.Printf("cdn: meta id mismatch %s skipped", e.Name())
				continue
			}
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UploadedAt.After(out[j].UploadedAt) })
	return out, nil
}

// SweepOrphans removes data files without a sidecar and sidecars
// without data, older than minAge (a live writer is never swept).
func (s *Store) SweepOrphans(minAge time.Duration) (int, error) {
	// No store lock: minAge is what protects a live writer.
	shards, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, err
	}
	cutoff := time.Now().Add(-minAge)
	removed := 0
	for _, shard := range shards {
		if !shard.IsDir() {
			continue
		}
		dir := filepath.Join(s.dir, shard.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		names := map[string]bool{}
		for _, e := range entries {
			names[e.Name()] = true
		}
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || info.ModTime().After(cutoff) {
				continue
			}
			name := e.Name()
			orphan := false
			if strings.HasSuffix(name, ".json") {
				orphan = !names[strings.TrimSuffix(name, ".json")]
			} else if validID(name) {
				orphan = !names[name+".json"]
			}
			if orphan && os.Remove(filepath.Join(dir, name)) == nil {
				removed++
			}
		}
	}
	return removed, nil
}
