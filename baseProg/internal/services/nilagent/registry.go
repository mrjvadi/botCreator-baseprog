package nilagent

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"time"
	"unsafe"
)

// Service is the nil shared agent service. One logical agent,
// project-scoped and stateful; every project connects with its own
// credential, scope, and quota.
type Service struct {
	mu        sync.Mutex
	projects  map[string]Project
	configs   map[string]ProjectConfig // registered config per project (conflict detection)
	manifests map[string]Manifest
	store     *store
	quota     *quotaLedger
	providers *providerStore
	audit     *auditLog
	queue     *jobQueue
	model     ModelClient
	confirms  *confirmVerifier
	idem      map[string]*idemCall // project+instance+key -> atomic claim
	crm       *crmStore
	monitor   map[string]MonitorSource
	// impls is the unique tool implementation registry (rounds 5-6):
	// ImplID+ImplVersion -> definition hash + Run identity. A second
	// registration with the same id/version but a different
	// definition or Run is rejected, and a manifest tool is accepted
	// only with a registered ImplID and the same definition hash.
	impls map[string]implRecord
	// instances is the per-project instance registry (round 5):
	// every registered project, config or not, knows its instances;
	// a fabricated instance is never a valid identity inside.
	instances map[string]map[string]bool
}

type implRecord struct {
	hash string
	run  uintptr
	// runFunc retains the exact registered function instance so its
	// identity address can never be freed and reused by a different
	// closure or method value while the registration lives.
	runFunc func(ctx context.Context, args map[string]string) (string, error)
}

// runIdentity is the identity of the exact function instance, not
// of its code (round 6): the funcval address behind a closure or a
// method value carries its captured environment and receiver, so
// probeRunner{"a"}.run and probeRunner{"b"}.run -- same code
// pointer, same ImplID/ImplVersion -- are different implementations
// and are never counted as one. A plain top-level function has one
// static funcval, so re-registering it stays idempotent. A fresh
// method value or closure, even with the same code and receiver, is
// a different, unregistered instance: only the exact registered
// function instance is accepted in a manifest.
func runIdentity(t Tool) uintptr {
	if t.Run == nil {
		return 0
	}
	fn := t.Run
	return *(*uintptr)(unsafe.Pointer(&fn))
}

// RegisterToolImplementation registers one tool implementation in
// the unique implementation registry (LAW-BASEPROG-NIL-08 rounds 5-6).
// Re-registering the identical definition and Run is idempotent; the
// same ImplID+ImplVersion with a different definition or a different
// Run is an explicit conflict, so a confirmation proof for one
// implementation can never approve another behaviour under the same
// identity. A manifest tool must reference a registered ImplID with
// the same definition hash (PutManifest enforces it).
func (s *Service) RegisterToolImplementation(t Tool) error {
	if err := validateTool(t); err != nil {
		return err
	}
	rec := implRecord{hash: ToolDefinitionHash(t), run: runIdentity(t), runFunc: t.Run}
	k := t.ImplID + "\x00" + t.ImplVersion
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.impls[k]; ok {
		if cur.hash != rec.hash || cur.run != rec.run {
			return wrapSentinel(ErrVersion,
				"tool implementation %s version %s already registered with different definition or Run",
				t.ImplID, t.ImplVersion)
		}
		return nil
	}
	s.impls[k] = rec
	return nil
}

// checkManifestImpl enforces the registered-implementation gate for
// one manifest tool: registered ImplID+ImplVersion, same definition
// hash, same Run identity.
func (s *Service) checkManifestImpl(t Tool) error {
	k := t.ImplID + "\x00" + t.ImplVersion
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.impls[k]
	if !ok {
		return wrapSentinel(ErrForbidden,
			"tool %s implementation %s version %s is not registered",
			t.Name, t.ImplID, t.ImplVersion)
	}
	if cur.hash != ToolDefinitionHash(t) || cur.run != runIdentity(t) {
		return wrapSentinel(ErrVersion,
			"tool %s definition or Run differs from registered implementation %s version %s",
			t.Name, t.ImplID, t.ImplVersion)
	}
	return nil
}

// RegisterProjectInstance registers one instance id in the project's
// own instance registry (round 5). The project must already be
// registered; re-registering the same instance is idempotent.
func (s *Service) RegisterProjectInstance(projectID, instanceID string) error {
	if !validID(instanceID) {
		return ErrBadRequest
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.projects[projectID]; !ok {
		return ErrForbidden
	}
	if s.instances[projectID] == nil {
		s.instances[projectID] = map[string]bool{}
	}
	s.instances[projectID][instanceID] = true
	return nil
}

func New(model ModelClient, sealKey []byte) *Service {
	if model == nil {
		model = &FakeModel{}
	}
	svc := &Service{
		projects: map[string]Project{}, configs: map[string]ProjectConfig{},
		manifests: map[string]Manifest{},
		store:     newStore(), quota: newQuotaLedger(),
		providers: newProviderStore(sealKey), audit: &auditLog{},
		queue: newJobQueue(), model: model, confirms: &confirmVerifier{},
		idem: map[string]*idemCall{},
		crm:  newCRMStore(), monitor: map[string]MonitorSource{},
		impls: map[string]implRecord{}, instances: map[string]map[string]bool{},
	}
	// General catalog tools are registered implementations from the
	// start; a manifest may reference them only with the same hash.
	for _, t := range GeneralTools {
		_ = svc.RegisterToolImplementation(t)
	}
	// PutProvider enforces the registry check internally (rounds
	// 4-6): project() itself now requires an instance registered in
	// that project's own instance registry, config or not, on every
	// internal path; a fabricated instance (inst-999) never stores
	// a key and never reaches any other internal path either.
	svc.store.validateIdentity = func(id Identity) error {
		_, err := svc.project(id)
		return err
	}
	svc.providers.validateIdentity = func(id Identity) error {
		if _, err := svc.project(id); err != nil {
			return err
		}
		svc.mu.Lock()
		defer svc.mu.Unlock()
		if svc.instances[id.ProjectID][id.InstanceID] {
			return nil
		}
		return ErrForbidden
	}
	return svc
}

// RegisterProject adds a new project: project_id, owner, plan, then its
// own credential/ACL edges, manifest approval, simulator contract
// tests, shadow quota, and staged rollout (see doc.go). Unknown plan
// is rejected; re-registering is a conflict, not a silent overwrite.
func (s *Service) RegisterProject(projectID, owner, plan string) (Project, error) {
	if !validID(projectID) || owner == "" {
		return Project{}, ErrBadRequest
	}
	if _, ok := Plans[plan]; !ok {
		return Project{}, ErrUnknownPlan
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.projects[projectID]; exists {
		return Project{}, ErrVersion
	}
	p := Project{ProjectID: projectID, Owner: owner, Plan: plan, CreatedAt: time.Now().UTC()}
	s.projects[projectID] = p
	return p, nil
}

func (s *Service) project(id Identity) (Project, error) {
	if id.InstanceID == "" {
		// Identity always carries an instance from the credential/
		// envelope; an empty instance would merge instances into one
		// shared domain and never reaches any service path (round 3).
		return Project{}, ErrForbidden
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.projects[id.ProjectID]
	if !ok {
		return Project{}, ErrForbidden
	}
	if !s.instances[id.ProjectID][id.InstanceID] {
		// Round 6: only an instance registered in this same
		// project's own instance registry is a valid identity, on
		// every internal path that resolves project() -- Chat,
		// AdminHandle try/status, HandleBus, RunCommand,
		// AuditList, Outbox, EnqueueJob, CRM, RegisterBot,
		// PromoteShared, PutProvider -- not only PutProvider. A
		// fabricated instance (inst-999), and an instance
		// registered only for another project, are rejected here.
		return Project{}, ErrForbidden
	}
	if p.Suspended {
		return Project{}, ErrForbidden
	}
	return p, nil
}

// SuspendProject is the immediate project kill switch.
func (s *Service) SuspendProject(projectID string, suspended bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.projects[projectID]; ok {
		p.Suspended = suspended
		s.projects[projectID] = p
	}
}

// PutManifest validates and stores a project manifest. Never-list
// tools are rejected by normalized concept. Approval is never a bool:
// only a one-time signed proof minted outside the agent, bound to the
// manifest hash, marks it approved; without a valid proof the manifest
// is stored unapproved and its tools do not exist for the model.
func (s *Service) PutManifest(id Identity, m Manifest, approveProof string) (Manifest, error) {
	if !id.Has(ScopeAdmin) {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "manifest.put", Result: "rejected",
			Reason: "scope", Origin: "admin"})
		return Manifest{}, ErrForbidden
	}
	if m.ProjectID != "" && m.ProjectID != id.ProjectID {
		return Manifest{}, ErrBodyIdentity
	}
	if m.InstanceID != "" && m.InstanceID != id.InstanceID {
		return Manifest{}, ErrBodyIdentity
	}
	if _, err := s.project(id); err != nil {
		return Manifest{}, err
	}
	for _, t := range m.Tools {
		if err := validateTool(t); err != nil {
			return Manifest{}, err
		}
		if err := s.checkManifestImpl(t); err != nil {
			_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
				Actor: actorOf(id), Action: "manifest.put", Result: "rejected",
				Reason: "unregistered-or-mismatched-implementation", Origin: "admin"})
			return Manifest{}, err
		}
	}
	m.ProjectID = id.ProjectID
	m.InstanceID = id.InstanceID
	m.Hash = manifestHash(m)
	m.Approved = false
	if approveProof != "" {
		if err := s.confirms.verify(id, approveProof, "manifest.approve", m.Hash, false); err != nil {
			_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
				Actor: actorOf(id), Action: "manifest.approve", Result: "rejected",
				Reason: "confirmation-invalid", Origin: "admin"})
			return Manifest{}, err
		}
		m.Approved = true
	}
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "manifest.put", Target: m.Hash, Result: "ok",
		Reason: map[bool]string{true: "approved", false: "unapproved"}[m.Approved],
		Origin: "admin"}); err != nil {
		return Manifest{}, err
	}
	if approveProof != "" {
		if err := s.confirms.verify(id, approveProof, "manifest.approve", m.Hash, true); err != nil {
			return Manifest{}, err
		}
	}
	s.mu.Lock()
	s.manifests[key(id.ProjectID, id.InstanceID)] = m
	s.mu.Unlock()
	return m, nil
}

// personalDataGate rejects knowledge that looks like personal data
// from shared promotion: owner reference, email, phone-like digit
// runs, a telegram-style handle, a person's name, or a street
// address (LAW-BASEPROG-NIL-04 round 3). Shared knowledge is general
// knowledge only; anything naming or locating a person stays private.
// The gate is deliberately fail-closed on name/address shapes.
var (
	emailLike = regexp.MustCompile(`[^\s@]+@[^\s@]+\.[^\s@]+`)
	phoneLike = regexp.MustCompile(`(\+?\d[\d\s-]{7,}\d)`)
	// Round 4 lowercase/Persian name-and-address shapes.
	// "the customer is ali", "client named sara", "user called reza".
	personIntro = regexp.MustCompile(`(?i)\b(customer|client|user|person|man|woman|boy|girl|owner|member)\s+(is|named|called|name is)\s+\p{L}+`)
	// "my name is ali", "his name is reza rezaei".
	nameIntro = regexp.MustCompile(`(?i)\b(my|his|her|their|your)\s+name\s+is\s+\p{L}+`)
	// Lowercase "ali rezaei, tehran" name,place shape.
	namePlace = regexp.MustCompile(`(?i)^\s*\p{L}+\s+\p{L}+\s*,\s*\p{L}+(\s+\p{L}+)?\s*$`)
	// "rezaei family home", "his home is in tehran", "her house at ...".
	homeLike = regexp.MustCompile(`(?i)(\b(family|his|her|their|my|your)\s+(home|house|apartment|flat|address|residence)\b|\b(home|house|apartment|flat|residence)\s+(is\s+)?(in|at|on)\b|\bfamily\s+(home|house|address)\b)`)
	// Lowercase address list: "ali rezaei, tehran, valiasr 12".
	addressList = regexp.MustCompile(`(?i)^\s*\p{L}+(\s+\p{L}+)?\s*,\s*\p{L}+(\s+\p{L}+)?\s*,\s*\p{L}+(\s+\p{L}+)?\s+\d+\s*$`)
	// Person/place in a known city, any case: "ali in tehran",
	// "home in mashhad", "rezaei family home in tehran".
	cityLike = regexp.MustCompile(`(?i)(\b(customer|client|user|family|home|house|he|she|his|her|their)\b[^.]*\b(in|at|from)\s+(tehran|mashhad|isfahan|esfahan|shiraz|tabriz|karaj|qom|ahvaz|rasht|kerman|yazd|ardabil|zanjan|qazvin|arak|hamadan|urmia|sanandaj|kermanshah|bushehr|valiasr)\b|^\s*\p{L}+\s+\p{L}+\s+(in|at|from)\s+(tehran|mashhad|isfahan|esfahan|shiraz|tabriz|karaj|qom|ahvaz|rasht|kerman|yazd|ardabil|zanjan|qazvin|arak|hamadan|urmia|sanandaj|kermanshah|bushehr|valiasr)\b)`)
	// Persian: name/place with در + city/street, ساکن, خانه/منزل,
	// or a street name with a number. General public knowledge
	// without a person/home/address shape stays shareable.
	addressFaCity = regexp.MustCompile(`(در\s+(تهران|مشهد|اصفهان|شیراز|تبریز|کرج|قم|اهواز|رشت|کرمان|یزد|اردبیل|زنجان|قزوین|اراک|همدان|ارومیه|سنندج|کرمانشاه|بوشهر|گرگان|ساری)\s+(ولیعصر|خیابان|کوچه|محله|شهرک|پلاک|بلوار|میدان)|در\s+\S+\s+(ولیعصر|خیابان|کوچه|پلاک)|^\s*\S+\s+\S+\s+در\s+(تهران|مشهد|اصفهان|شیراز|تبریز|کرج|قم|اهواز|رشت|کرمان|یزد)\s*$)`)
	addressFaHome = regexp.MustCompile(`((خانه|منزل)(\s+\S+){0,3}\s+در\s+(تهران|مشهد|اصفهان|شیراز|تبریز|کرج|قم|اهواز|رشت|کرمان|یزد)|ساکن|آدرس|نشانی|محل زندگی)`)
	streetFaNum   = regexp.MustCompile(`(ولیعصر|خیابان|کوچه|بلوار|میدان)\s+[^\s]*\s*\d`)
	// "customer Ali Rezaei", "Mr. Smith", "نام: علی" style name mentions.
	nameLike  = regexp.MustCompile(`(?i:\b(customer|client|mr|mrs|ms|miss|dr)\.?)\s+\p{Lu}\p{Ll}+(\s+\p{Lu}\p{Ll}+)?`)
	nameLabel = regexp.MustCompile(`(?i)\b(name|نام|نام خانوادگی)\s*[:：]`)
	// "lives in Tehran street 12", "address: ...", "خیابان ... پلاک 12".
	addressLike = regexp.MustCompile(`(?i)(\b(lives?|living|resides?|address|postal|zip)\b|\b(street|avenue|road|alley|boulevard|st\.|ave\.)\s+\d|\d+\s+\p{L}+\s+(street|avenue|road|alley|boulevard)\b)`)
	addressFa   = regexp.MustCompile(`(خیابان|کوچه|پلاک|نشانی|آدرس|محله|شهرک)`)
	// Two consecutive capitalized words mid-sentence look like a
	// person's name (e.g. "Ali Rezaei").
	capitalName = regexp.MustCompile(`\b\p{Lu}\p{Ll}+\s+\p{Lu}\p{Ll}+\b`)
)

func personalDataGate(rec Record) error {
	text := normalizeFaText(rec.Text)
	if rec.OwnerRef != "" || emailLike.MatchString(text) ||
		phoneLike.MatchString(text) || strings.Contains(text, "@") ||
		nameLike.MatchString(text) || nameLabel.MatchString(text) ||
		addressLike.MatchString(text) || addressFa.MatchString(text) ||
		capitalName.MatchString(text) ||
		personIntro.MatchString(text) || nameIntro.MatchString(text) ||
		namePlace.MatchString(text) || homeLike.MatchString(text) ||
		addressList.MatchString(text) || cityLike.MatchString(text) ||
		addressFaCity.MatchString(text) || addressFaHome.MatchString(text) ||
		streetFaNum.MatchString(text) || faNameCityNumber(text) ||
		addressTailNumber(text) || personalCooccurrence(text) {
		return wrapSentinel(ErrForbidden, "personal data cannot be promoted to shared knowledge")
	}
	return nil
}

// normalizeFaText folds Arabic-script variants (yeh/kaf/teh
// marbuta, diacritics, ZWNJ) so Persian name/address shapes match
// in either spelling (round 4).
func normalizeFaText(s string) string {
	// Persian/Arabic digits and the Persian comma fold to ASCII so
	// a number or address list cannot hide behind them (round 5).
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= '۰' && r <= '۹':
			return '0' + (r - '۰')
		case r >= '٠' && r <= '٩':
			return '0' + (r - '٠')
		case r == '،':
			return ','
		}
		return r
	}, s)
	r := strings.NewReplacer(
		"ي", "ی", "ك", "ک", "ة", "ه", "ؤ", "و", "إ", "ا", "أ", "ا",
		"\u200c", " ", "\u064b", "", "\u064c", "", "\u064d", "",
		"\u064e", "", "\u064f", "", "\u0650", "", "\u0651", "",
		"\u0652", "",
	)
	return r.Replace(s)
}

// faNameCityNumber catches the Persian shape "<words> در <place>
// <words> <number>" (علی رضایی در تهران ولیعصر 12) and its
// variants, without blocking general Persian knowledge that merely
// mentions a city or a number.
func faNameCityNumber(text string) bool {
	fields := strings.Fields(text)
	hasDigit := false
	for _, f := range fields {
		for _, r := range f {
			if r >= '0' && r <= '9' {
				hasDigit = true
			}
		}
	}
	if !hasDigit {
		return false
	}
	for i, f := range fields {
		if f == "در" && i >= 1 && i+1 < len(fields) {
			// A place word right after در, with more address
			// material and a number: name + city + street + no.
			// "آب در 100 درجه" has the number right after در and
			// is not this shape.
			next := fields[i+1]
			isNum := true
			for _, r := range next {
				if r < '0' || r > '9' {
					isNum = false
				}
			}
			if !isNum && len(fields) >= 4 {
				return true
			}
		}
	}
	return false
}

// addressTailNumber catches a lowercase address tail with no verb
// or unit: "ali rezaei tehran valiasr 12". General facts with a
// verb/unit ("water boils at 100 degrees") are not this shape.
func addressTailNumber(text string) bool {
	fields := strings.Fields(strings.TrimSpace(strings.ToLower(text)))
	if len(fields) < 4 {
		return false
	}
	last := fields[len(fields)-1]
	for _, r := range last {
		if r < '0' || r > '9' {
			return false
		}
	}
	verbsUnits := map[string]bool{
		"is": true, "are": true, "was": true, "were": true,
		"boils": true, "equals": true, "has": true, "have": true,
		"degrees": true, "degree": true, "celsius": true, "km": true,
		"meters": true, "metres": true, "percent": true, "years": true,
		"year": true, "days": true, "hours": true, "minutes": true,
		"seconds": true, "kg": true, "grams": true, "liters": true,
		"at": true, "in": true, "of": true, "the": true, "a": true,
	}
	for _, f := range fields[:len(fields)-1] {
		if verbsUnits[strings.Trim(f, ",.")] {
			return false
		}
	}
	return true
}

// personalCooccurrence is the round 5 shared gate: a person's name
// co-occurring with a place, home, apartment, or address, in
// English or Persian, is personal data and never shares. Shapes:
// "ali rezaei's apartment is near valiasr in tehran", "the apartment
// of ali rezaei is in tehran", "sara ahmadi near ahmadabad mashhad",
// Persian name + نزدیک/آپارتمان/خانه/زندگی + place, name with the
// Persian comma address list, and name + street + Persian-digit
// number (digits already folded). General public knowledge with a
// place but no person name ("valiasr street is in tehran", "تهران
// پایتخت ایران است") stays shareable.
func personalCooccurrence(text string) bool {
	lower := strings.ToLower(text)
	lower = strings.ReplaceAll(lower, "'s ", " ")
	lower = strings.ReplaceAll(lower, "’s ", " ")
	fields := strings.FieldsFunc(lower, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			r >= '\u0600' && r <= '\u06ff')
	})
	if len(fields) < 2 {
		return false
	}
	place := map[string]bool{
		// English home/address/place indicators and nouns.
		"apartment": true, "flat": true, "home": true, "house": true,
		"residence": true, "address": true, "near": true, "nearby": true,
		"street": true, "avenue": true, "road": true, "alley": true,
		"boulevard": true, "district": true, "neighborhood": true,
		"neighbourhood": true, "valiasr": true, "ahmadabad": true,
		"tehran": true, "mashhad": true, "isfahan": true, "esfahan": true,
		"shiraz": true, "tabriz": true, "karaj": true, "qom": true,
		"ahvaz": true, "rasht": true, "kerman": true, "yazd": true,
		"ardabil": true, "zanjan": true, "qazvin": true, "arak": true,
		"hamadan": true, "urmia": true, "sanandaj": true,
		"kermanshah": true, "bushehr": true, "gorgan": true, "sari": true,
		// Persian home/address/place indicators and nouns.
		"آپارتمان": true, "خانه": true, "منزل": true, "نزدیک": true,
		"ساکن": true, "زندگی": true, "آدرس": true, "نشانی": true,
		"خیابان": true, "کوچه": true, "بلوار": true, "میدان": true,
		"پلاک": true, "محله": true, "شهرک": true, "ولیعصر": true,
		"احمدآباد": true, "تهران": true, "مشهد": true, "اصفهان": true,
		"شیراز": true, "تبریز": true, "کرج": true, "قم": true,
		"اهواز": true, "رشت": true, "کرمان": true, "یزد": true,
		"اردبیل": true, "زنجان": true, "قزوین": true, "اراک": true,
		"همدان": true, "ارومیه": true, "سنندج": true, "کرمانشاه": true,
		"بوشهر": true, "گرگان": true, "ساری": true,
	}
	homeNoun := map[string]bool{
		"apartment": true, "flat": true, "home": true, "house": true,
		"residence": true, "address": true,
		"آپارتمان": true, "خانه": true, "منزل": true, "آدرس": true, "نشانی": true,
	}
	// Tokens that never count as part of a person name: function
	// words, place nouns, geography, and common public-knowledge
	// vocabulary.
	notName := map[string]bool{}
	for k := range place {
		notName[k] = true
	}
	for _, w := range []string{
		"the", "a", "an", "is", "are", "was", "were", "of", "in", "at",
		"on", "and", "or", "to", "from", "by", "with", "for", "has",
		"have", "had", "its", "it", "this", "that", "my", "his", "her",
		"their", "your", "our", "he", "she", "they", "we", "you",
		"capital", "city", "town", "village", "province", "country",
		"tower", "mountain", "mount", "river", "lake", "sea", "ocean",
		"park", "museum", "university", "school", "hospital",
		"building", "bridge", "square", "place", "area", "region",
		"iran", "long", "public", "general", "known", "famous",
		// Round 6 geography: "the persian gulf is near iran" is
		// healthy public knowledge, not a located person.
		"persian", "gulf", "caspian", "arabian", "strait", "bay",
		"island", "islands", "desert", "valley", "plain", "forest",
		"continent", "peninsula", "channel", "harbor", "harbour",
		"port", "خلیج", "فارس", "جزیره", "کویر", "دشت", "جنگل",
		"main", "central", "north", "south", "east", "west",
		"large", "small", "new", "old", "modern", "private",
		"family", "lives", "living", "resides", "located",
		"situated", "based", "placed", "positioned",
		"peak", "volcano", "glacier", "waterfall", "canyon",
		"plateau", "واقع", "مستقر", "نزدیکی", "قله", "رودخانه",
		// Round 8 plural generic geography nouns, both sides:
		// "alborz mountains are near tehran" is geography, not a
		// located person; Persian plurals likewise.
		"mountains", "hills", "hill", "rivers", "lakes", "seas",
		"oceans", "gulfs", "deserts", "valleys", "forests",
		"ranges", "range", "peaks", "volcanoes", "volcanos",
		"glaciers", "waterfalls", "canyons", "plateaus",
		"plateaux", "continents", "peninsulas", "straits",
		"bays", "channels", "harbors", "harbours", "ports",
		"cliffs", "cliff", "coasts", "coast", "shores", "shore",
		"beaches", "beach", "کوهها", "کوههای", "جزیرهها",
		"جزیرههای", "رودها", "رودهای", "دریاچهها", "دریاچههای",
		"دریاها", "دریاهای", "خلیجها", "خلیجهای", "جنگلها",
		"جنگلهای", "دشتها", "دشتهای", "کویرها", "کویرهای",
		"تنگهها", "تنگههای", "آبشارها", "آبشارهای", "فلاتها",
		"فلاتهای", "قلهها", "قلههای", "آتشفشانها", "آتشفشانهای",
		"اقیانوسها", "اقیانوسهای", "بندرها", "بندرهای", "تپه",
		"تپهها", "تپههای", "ساحل", "سواحل", "رشته", "ها", "های",
		"هایی",
		"دریاچه", "تنگه", "آتشفشان", "آبشار", "فلات", "اقیانوس",
		"بندر", "شبه",
		"در", "از", "به", "با", "و", "است", "بود", "می", "کند",
		"میکند", "شهر", "پایتخت", "ایران", "عمومی", "معروف",
		"بزرگ", "اصلی", "جدید", "قدیمی", "شمال", "جنوب", "شرق", "غرب",
		"مرکز", "منطقه", "استان", "کشور", "رود", "کوه", "دریا",
		"دانشگاه", "مدرسه", "بیمارستان", "ساختمان", "پل", "پارک",
	} {
		notName[w] = true
	}
	nameLike := func(tok string) bool {
		if notName[tok] || len([]rune(tok)) < 2 {
			return false
		}
		for _, r := range tok {
			if r >= '0' && r <= '9' {
				return false
			}
		}
		return true
	}
	// Round 7 geography distinction, structural first: a proper
	// name glued to a generic geography noun on either side is a
	// geography subject, not a person ("mount damavand", "kish
	// island", "جزیره کیش", "کوه دماوند", "خلیج فارس"). The explicit
	// known-geography proper-name list in LAW-BASEPROG-NIL-04
	// round 7 covers the bare name ("damavand is near tehran").
	knownGeo := map[string]bool{
		"damavand": true, "kish": true, "caspian": true,
		"alborz": true, "zagros": true, "karun": true,
		"دماوند": true, "کیش": true, "خزر": true, "البرز": true,
		"زاگرس": true, "کارون": true,
	}
	geoGeneric := map[string]bool{
		"mount": true, "mountain": true, "island": true,
		"islands": true, "sea": true, "ocean": true, "gulf": true,
		"lake": true, "river": true, "desert": true, "valley": true,
		"forest": true, "peninsula": true, "strait": true,
		"bay": true, "channel": true, "harbor": true,
		"harbour": true, "port": true, "peak": true,
		"volcano": true, "glacier": true, "waterfall": true,
		"canyon": true, "plateau": true, "continent": true,
		"جزیره": true, "کوه": true, "خلیج": true, "دریا": true,
		"دریاچه": true, "رود": true, "رودخانه": true, "قله": true,
		"کویر": true, "دشت": true, "جنگل": true, "تنگه": true,
		"آتشفشان": true, "آبشار": true, "فلات": true,
		"اقیانوس": true, "بندر": true, "شبه": true,
		// Round 8 plural generic geography nouns (singular and
		// plural, English and Persian, either side of the proper
		// name): mountains/hills/rivers/lakes/seas/islands and
		// کوه‌ها/جزیره‌ها/رودها shapes are geography subjects.
		"mountains": true, "hills": true, "hill": true,
		"rivers": true, "lakes": true, "seas": true,
		"oceans": true, "gulfs": true, "deserts": true,
		"valleys": true, "forests": true, "ranges": true,
		"range": true, "peaks": true, "volcanoes": true,
		"volcanos": true, "glaciers": true, "waterfalls": true,
		"canyons": true, "plateaus": true, "plateaux": true,
		"continents": true, "peninsulas": true, "straits": true,
		"bays": true, "channels": true, "harbors": true,
		"harbours": true, "ports": true, "cliffs": true,
		"cliff": true, "coasts": true, "coast": true,
		"shores": true, "shore": true, "beaches": true,
		"beach": true, "کوهها": true, "کوههای": true,
		"جزیرهها": true, "جزیرههای": true, "رودها": true,
		"رودهای": true, "دریاچهها": true, "دریاچههای": true,
		"دریاها": true, "دریاهای": true, "خلیجها": true,
		"خلیجهای": true, "جنگلها": true, "جنگلهای": true,
		"دشتها": true, "دشتهای": true, "کویرها": true,
		"کویرهای": true, "تنگهها": true, "تنگههای": true,
		"آبشارها": true, "آبشارهای": true, "فلاتها": true,
		"فلاتهای": true, "قلهها": true, "قلههای": true,
		"آتشفشانها": true, "آتشفشانهای": true,
		"اقیانوسها": true, "اقیانوسهای": true, "بندرها": true,
		"بندرهای": true, "تپه": true, "تپهها": true,
		"تپههای": true, "ساحل": true, "سواحل": true,
		"رشته": true,
	}
	geoExcluded := func(i int) bool {
		if knownGeo[fields[i]] || geoGeneric[fields[i]] {
			return true
		}
		if i > 0 && geoGeneric[fields[i-1]] {
			return true
		}
		if i+1 < len(fields) && geoGeneric[fields[i+1]] {
			return true
		}
		return false
	}
	hasPlace := false
	for _, f := range fields {
		if place[f] {
			hasPlace = true
			break
		}
	}
	if !hasPlace {
		return false
	}
	// Two consecutive name-like tokens next to any place/home/
	// address indicator: a person name located somewhere.
	for i := 0; i+1 < len(fields); i++ {
		if nameLike(fields[i]) && nameLike(fields[i+1]) &&
			!geoExcluded(i) && !geoExcluded(i+1) {
			return true
		}
	}
	// A single name attached to a home noun, either order or with
	// "of": "ali apartment", "apartment of ali", "خانه علی".
	for i, f := range fields {
		if !homeNoun[f] {
			continue
		}
		if i > 0 && nameLike(fields[i-1]) {
			return true
		}
		if i+1 < len(fields) && nameLike(fields[i+1]) {
			return true
		}
		if i+2 < len(fields) && fields[i+1] == "of" && nameLike(fields[i+2]) {
			return true
		}
	}
	// Round 6: a single located name. One name token next to near/
	// نزدیک, a street, or a city locates a person just like a
	// two-token name: "ali near valiasr in tehran", "sara near
	// ahmadabad mashhad", "ali near baker street", "علی نزدیک
	// ولیعصر تهران", "سارا نزدیک احمدآباد مشهد". A street-name
	// token itself ("baker street", "خیابان باکری") is a place
	// name, not a person, and geography ("the persian gulf is
	// near iran", "خلیج فارس نزدیک ایران است") has no name
	// candidate at all, so both stay shareable.
	streetNounEn := map[string]bool{
		"street": true, "avenue": true, "road": true, "alley": true,
		"boulevard": true,
	}
	streetNounFa := map[string]bool{
		"خیابان": true, "کوچه": true, "بلوار": true, "میدان": true,
	}
	candidate := func(i int) bool {
		if i < 0 || i >= len(fields) || !nameLike(fields[i]) ||
			geoExcluded(i) {
			return false
		}
		if i+1 < len(fields) && streetNounEn[fields[i+1]] {
			return false // baker street: place name, not a person
		}
		if i > 0 && streetNounFa[fields[i-1]] {
			return false // خیابان باکری: place name, not a person
		}
		return true
	}
	nearTok := map[string]bool{
		"near": true, "nearby": true, "نزدیک": true, "کنار": true,
	}
	cityPlace := map[string]bool{
		"tehran": true, "mashhad": true, "isfahan": true,
		"esfahan": true, "shiraz": true, "tabriz": true,
		"karaj": true, "qom": true, "ahvaz": true, "rasht": true,
		"kerman": true, "yazd": true, "ardabil": true,
		"zanjan": true, "qazvin": true, "arak": true,
		"hamadan": true, "urmia": true, "sanandaj": true,
		"kermanshah": true, "bushehr": true, "gorgan": true,
		"sari": true, "valiasr": true, "ahmadabad": true,
		"تهران": true, "مشهد": true, "اصفهان": true, "شیراز": true,
		"تبریز": true, "کرج": true, "قم": true, "اهواز": true,
		"رشت": true, "کرمان": true, "یزد": true, "اردبیل": true,
		"زنجان": true, "قزوین": true, "اراک": true, "همدان": true,
		"ارومیه": true, "سنندج": true, "کرمانشاه": true,
		"بوشهر": true, "گرگان": true, "ساری": true,
		"ولیعصر": true, "احمدآباد": true,
	}
	for i, f := range fields {
		if nearTok[f] {
			// Name before near (allowing a copula: "ali is near
			// valiasr") with located content after it.
			before := i - 1
			for before >= 0 && (fields[before] == "is" ||
				fields[before] == "are" || fields[before] == "was" ||
				fields[before] == "were" || fields[before] == "است" ||
				fields[before] == "located" ||
				fields[before] == "situated" ||
				fields[before] == "based" ||
				fields[before] == "placed" ||
				fields[before] == "positioned" ||
				fields[before] == "واقع" || fields[before] == "مستقر") {
				before--
			}
			if candidate(before) && i+1 < len(fields) {
				return true
			}
			// Name right after near: "near ali", "نزدیک علی".
			if candidate(i + 1) {
				return true
			}
		}
		// Single name in/at/from a city, or beside a city/street
		// place token: "ali in tehran", "علی در تهران",
		// "sara mashhad", "علی تهران".
		if candidate(i) {
			if i+2 < len(fields) &&
				(fields[i+1] == "in" || fields[i+1] == "at" ||
					fields[i+1] == "from" || fields[i+1] == "در") &&
				cityPlace[fields[i+2]] {
				return true
			}
			if i+1 < len(fields) && cityPlace[fields[i+1]] {
				return true
			}
			if i > 0 && cityPlace[fields[i-1]] {
				return true
			}
		}
	}
	// Round 7: a single name located by a verb/preposition phrase,
	// English and Persian: "ali is located near valiasr", "ali on
	// baker street", "ali at baker street", "ali is situated on
	// baker street", "علی در خیابان ولیعصر است", "علی واقع در
	// ولیعصر", "علی در نزدیکی ولیعصر است". The subject must be a
	// person candidate (geography subjects above are excluded, so
	// "mount damavand is located near tehran" and "جزیره کیش واقع
	// در ایران است" stay shareable) and the phrase must land on a
	// place: near/close to/next to with content, or on/at/in/در/بر
	// plus a known place, a street phrase, or نزدیکی.
	skipLocated := map[string]bool{
		"is": true, "are": true, "was": true, "were": true,
		"است": true, "بود": true, "located": true,
		"situated": true, "based": true, "placed": true,
		"positioned": true, "واقع": true, "مستقر": true,
	}
	for i := range fields {
		if !candidate(i) {
			continue
		}
		j := i + 1
		for j < len(fields) && skipLocated[fields[j]] {
			j++
		}
		if j >= len(fields) {
			continue
		}
		if nearTok[fields[j]] && j+1 < len(fields) {
			return true
		}
		if (fields[j] == "close" || fields[j] == "next") &&
			j+2 < len(fields) && fields[j+1] == "to" {
			return true
		}
		if fields[j] == "on" || fields[j] == "at" ||
			fields[j] == "in" || fields[j] == "در" ||
			fields[j] == "بر" {
			k := j + 1
			if k >= len(fields) {
				continue
			}
			if (fields[k] == "نزدیکی" || fields[k] == "نزدیک" ||
				fields[k] == "کنار") && k+1 < len(fields) {
				return true
			}
			if cityPlace[fields[k]] {
				return true
			}
			if k+1 < len(fields) && streetNounEn[fields[k+1]] {
				return true
			}
			if streetNounFa[fields[k]] && k+1 < len(fields) {
				return true
			}
		}
	}
	return false
}

// PromoteShared promotes one knowledge record to shared scope. It
// requires all of: the record in the caller project+instance, the
// personal-data gate, a signed external confirmation, a signed consent
// proof from the origin project, and an audit record. A write flag
// alone never shares (PutRecord forces Shared=false).
func (s *Service) PromoteShared(id Identity, recID, confirmProof, consentProof string) error {
	if !id.Has(ScopeAdmin) {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "knowledge.share", Target: recID,
			Result: "rejected", Reason: "scope", Origin: "admin"})
		return ErrForbidden
	}
	audit := func(result, reason string) error {
		return s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "knowledge.share", Target: recID,
			Result: result, Reason: reason, Origin: "admin"})
	}
	if _, err := s.project(id); err != nil {
		_ = audit("rejected", "unregistered-project")
		return err
	}
	rec, err := s.store.GetRecord(id, "knowledge", recID)
	if err != nil || rec.ProjectID != id.ProjectID || rec.InstanceID != id.InstanceID {
		_ = audit("rejected", "not-own-knowledge")
		return ErrNotFound
	}
	if err := personalDataGate(rec); err != nil {
		_ = audit("rejected", "personal-data-gate")
		return err
	}
	if err := s.confirms.verify(id, confirmProof, "knowledge.share", SharedConfirmArgs(rec), false); err != nil {
		_ = audit("rejected", "confirmation-invalid")
		return err
	}
	if err := s.confirms.verify(id, consentProof, "knowledge.share.consent", SharedConfirmArgs(rec), false); err != nil {
		_ = audit("rejected", "origin-consent-invalid")
		return err
	}
	if err := audit("started", ""); err != nil {
		return err
	}
	if err := s.confirms.verify(id, confirmProof, "knowledge.share", SharedConfirmArgs(rec), true); err != nil {
		return err
	}
	if err := s.confirms.verify(id, consentProof, "knowledge.share.consent", SharedConfirmArgs(rec), true); err != nil {
		return err
	}
	s.store.mu.Lock()
	k := key(rec.ProjectID, rec.InstanceID, rec.Kind, rec.ID)
	cur := s.store.records[k]
	cur.Shared = true
	s.store.records[k] = cur
	s.store.mu.Unlock()
	return audit("ok", "")
}

// UpdateSharedRecord is the only way to change a shared record:
// explicit admin scope, personal-data gate on the new content, signed
// external confirmation and origin consent bound to the new content,
// and audit before/after. The record stays shared; a plain PutRecord
// rewrite of a shared record is refused in the store.
func (s *Service) UpdateSharedRecord(id Identity, rec Record, confirmProof, consentProof string) error {
	return s.changeShared(id, rec, true, confirmProof, consentProof)
}

// UnshareRecord is the only way a record leaves shared scope:
// explicit admin scope, signed external confirmation and origin
// consent bound to the record, and audit before/after. It never
// happens silently as a side effect of a rewrite.
func (s *Service) UnshareRecord(id Identity, recID, confirmProof, consentProof string) error {
	if !id.Has(ScopeAdmin) {
		return ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		return err
	}
	cur, err := s.store.GetRecord(id, "knowledge", recID)
	if err != nil || cur.ProjectID != id.ProjectID || cur.InstanceID != id.InstanceID || !cur.Shared {
		return ErrNotFound
	}
	return s.changeShared(id, cur, false, confirmProof, consentProof)
}

func (s *Service) changeShared(id Identity, rec Record, stayShared bool, confirmProof, consentProof string) error {
	action := "knowledge.share.update"
	if !stayShared {
		action = "knowledge.unshare"
	}
	audit := func(result, reason string) error {
		return s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: action, Target: rec.ID,
			Result: result, Reason: reason, Origin: "admin"})
	}
	if !id.Has(ScopeAdmin) {
		_ = audit("rejected", "scope")
		return ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		_ = audit("rejected", "unregistered-project")
		return err
	}
	cur, err := s.store.GetRecord(id, "knowledge", rec.ID)
	if err != nil || cur.ProjectID != id.ProjectID || cur.InstanceID != id.InstanceID || !cur.Shared {
		_ = audit("rejected", "not-own-shared-knowledge")
		return ErrNotFound
	}
	rec.ProjectID = id.ProjectID
	rec.InstanceID = id.InstanceID
	rec.Kind = "knowledge"
	if stayShared {
		if err := personalDataGate(rec); err != nil {
			_ = audit("rejected", "personal-data-gate")
			return err
		}
	}
	if err := s.confirms.verify(id, confirmProof, action, SharedConfirmArgs(rec), false); err != nil {
		_ = audit("rejected", "confirmation-invalid")
		return err
	}
	if err := s.confirms.verify(id, consentProof, action+".consent", SharedConfirmArgs(rec), false); err != nil {
		_ = audit("rejected", "origin-consent-invalid")
		return err
	}
	if err := audit("started", ""); err != nil {
		return err
	}
	if err := s.confirms.verify(id, confirmProof, action, SharedConfirmArgs(rec), true); err != nil {
		return err
	}
	if err := s.confirms.verify(id, consentProof, action+".consent", SharedConfirmArgs(rec), true); err != nil {
		return err
	}
	rec.Shared = stayShared
	rec.CreatedAt = cur.CreatedAt
	s.store.putRecordGated(rec)
	return audit("ok", "")
}

// ApplyLivePolicyExport installs the versioned owner policy export.
// Only a signed external proof bound to the export hash can flip the
// server-side sample label to live; customer policy.put never can.
func (s *Service) ApplyLivePolicyExport(id Identity, p Policy, proof string) (Policy, error) {
	if !id.Has(ScopePolicy) && !id.Has(ScopeAdmin) {
		return Policy{}, ErrForbidden
	}
	if _, err := s.project(id); err != nil {
		return Policy{}, err
	}
	// Versioned export contract: positive strictly-increasing version,
	// non-empty owner rules, and a section hash that matches the
	// content when the export carries one. A stale or inconsistent
	// export is rejected before any proof is consumed.
	if p.Version <= 0 || strings.TrimSpace(p.Rules) == "" {
		return Policy{}, wrapSentinel(ErrBadRequest, "live policy export needs version and owner rules")
	}
	if p.ExportHash != "" && p.ExportHash != PolicyExportHash(p) {
		return Policy{}, wrapSentinel(ErrBadRequest, "live policy export hash mismatch")
	}
	if version, _, _, live := s.store.livePolicyState(id); live && p.Version <= version {
		return Policy{}, wrapSentinel(ErrVersion, "stale live policy export version")
	}
	if err := s.confirms.verify(id, proof, "policy.live-export", PolicyExportConfirmArgs(p), false); err != nil {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "policy.live-export", Result: "rejected",
			Reason: "confirmation-invalid", Origin: "admin"})
		return Policy{}, err
	}
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "policy.live-export", Result: "started", Origin: "admin"}); err != nil {
		return Policy{}, err
	}
	if err := s.confirms.verify(id, proof, "policy.live-export", PolicyExportConfirmArgs(p), true); err != nil {
		return Policy{}, err
	}
	out, err := s.store.applyLivePolicy(id, p)
	if err != nil {
		_ = s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
			Actor: actorOf(id), Action: "policy.live-export", Result: "rejected",
			Reason: "stale-or-inconsistent-export", Origin: "admin"})
		return Policy{}, err
	}
	if err := s.audit.Append(AuditEntry{ProjectID: id.ProjectID, InstanceID: id.InstanceID,
		Actor: actorOf(id), Action: "policy.live-export", Result: "ok", Origin: "admin"}); err != nil {
		return Policy{}, err
	}
	return out, nil
}

// ProjectConfig is one consumer project registration from real config
// (BASEPROG_NIL_PROJECTS_FILE): project, owner, plan, and the explicit
// scopes its own credential may use. The credential itself is the
// per-project NKey seed held by that project; its public key lives in
// the bus registry and the server ACL is generated from these scopes.
type ProjectConfig struct {
	ProjectID string   `json:"project_id"`
	Owner     string   `json:"owner"`
	Plan      string   `json:"plan"`
	Scopes    []string `json:"scopes"`
	// Instances are the project's instance ids. Each instance gets
	// its own bus credential identity (project--instance) and the
	// signed envelope carries the instance; a config without
	// instances is incomplete and rejected (round 3).
	Instances []string `json:"instances"`
}

var consumerScopes = map[string]bool{
	ScopeChat: true, ScopeRead: true, ScopePolicy: true,
	ScopeSettings: true, ScopeCRM: true,
}

// ParseProjectConfigs validates the project registry config. Unknown
// plans, duplicate projects, empty scope sets, and admin scope in a
// consumer registration are rejected fail-closed.
func ParseProjectConfigs(raw []byte) ([]ProjectConfig, error) {
	var cfgs []ProjectConfig
	if err := json.Unmarshal(raw, &cfgs); err != nil {
		return nil, wrapSentinel(ErrBadRequest, "project registry config invalid")
	}
	if len(cfgs) == 0 {
		return nil, wrapSentinel(ErrBadRequest, "project registry config empty")
	}
	seen := map[string]bool{}
	seenIdentity := map[string]bool{}
	for _, c := range cfgs {
		if !validID(c.ProjectID) || c.Owner == "" || seen[c.ProjectID] {
			return nil, wrapSentinel(ErrBadRequest, "project registry entry invalid or duplicate")
		}
		seen[c.ProjectID] = true
		if _, ok := Plans[c.Plan]; !ok {
			return nil, ErrUnknownPlan
		}
		if len(c.Scopes) == 0 {
			return nil, wrapSentinel(ErrBadRequest, "project %s needs explicit scopes", c.ProjectID)
		}
		seenScope := map[string]bool{}
		for _, sc := range c.Scopes {
			if !consumerScopes[sc] {
				return nil, wrapSentinel(ErrBadRequest, "project %s scope %s not a consumer scope", c.ProjectID, sc)
			}
			if seenScope[sc] {
				return nil, wrapSentinel(ErrBadRequest, "project %s duplicate scope %s", c.ProjectID, sc)
			}
			seenScope[sc] = true
		}
		if len(c.Instances) == 0 {
			return nil, wrapSentinel(ErrBadRequest, "project %s needs explicit instances", c.ProjectID)
		}
		seenInst := map[string]bool{}
		for _, inst := range c.Instances {
			if !validID(inst) || seenInst[inst] {
				return nil, wrapSentinel(ErrBadRequest, "project %s instance %q invalid or duplicate", c.ProjectID, inst)
			}
			seenInst[inst] = true
			identity := c.ProjectID + "--" + inst
			if seenIdentity[identity] {
				return nil, wrapSentinel(ErrBadRequest,
					"credential identity %s collides across projects", identity)
			}
			seenIdentity[identity] = true
		}
	}
	return cfgs, nil
}

// validateProjectConfig is the single config validation used by
// both ParseProjectConfigs-shaped input and direct
// RegisterProjectConfig (round 4): valid project/instance ids
// without the "--" separator, owner, known plan, non-empty
// duplicate-free consumer scopes (admin/empty rejected), and
// non-empty duplicate-free valid instances.
func validateProjectConfig(c ProjectConfig) error {
	if !validID(c.ProjectID) || c.Owner == "" {
		return ErrBadRequest
	}
	if _, ok := Plans[c.Plan]; !ok {
		return ErrUnknownPlan
	}
	if len(c.Scopes) == 0 {
		return wrapSentinel(ErrBadRequest, "project %s needs explicit scopes", c.ProjectID)
	}
	seenScope := map[string]bool{}
	for _, sc := range c.Scopes {
		if !consumerScopes[sc] {
			return wrapSentinel(ErrBadRequest, "project %s scope %s not a consumer scope", c.ProjectID, sc)
		}
		if seenScope[sc] {
			return wrapSentinel(ErrBadRequest, "project %s duplicate scope %s", c.ProjectID, sc)
		}
		seenScope[sc] = true
	}
	if len(c.Instances) == 0 {
		return wrapSentinel(ErrBadRequest, "project %s needs explicit instances", c.ProjectID)
	}
	seenInst := map[string]bool{}
	for _, inst := range c.Instances {
		if !validID(inst) || seenInst[inst] {
			return wrapSentinel(ErrBadRequest, "project %s instance %q invalid or duplicate", c.ProjectID, inst)
		}
		seenInst[inst] = true
	}
	return nil
}

// DefaultProjectConfigs is the single named consumer used when no
// registry config file is configured; a second project is added by
// config, never by code change.
func DefaultProjectConfigs() []ProjectConfig {
	return []ProjectConfig{{ProjectID: "creatorbot", Owner: "owner", Plan: "pro",
		Scopes:    []string{ScopeChat, ScopeRead, ScopePolicy, ScopeSettings, ScopeCRM},
		Instances: []string{"main"}}}
}

// RegisterProjectConfig registers one config project in the service.
// Re-registering the identical config is idempotent; re-registering
// with a different owner, plan, scope set, or instance set is an
// explicit conflict error with an audit record, never silently
// ignored (LAW-BASEPROG-NIL-03/08 round 3).
func (s *Service) RegisterProjectConfig(c ProjectConfig) error {
	if err := validateProjectConfig(c); err != nil {
		_ = s.audit.Append(AuditEntry{ProjectID: c.ProjectID, Actor: "registry",
			Action: "project.register", Result: "rejected",
			Reason: "invalid-config", Origin: "admin"})
		return err
	}
	s.mu.Lock()
	// Credential identity collision across registered projects is
	// rejected here too (round 4), so one credential can never
	// carry the union ACL of two projects.
	for otherID, other := range s.configs {
		if otherID == c.ProjectID {
			continue
		}
		for _, inst := range c.Instances {
			for _, otherInst := range other.Instances {
				if c.ProjectID+"--"+inst == otherID+"--"+otherInst {
					s.mu.Unlock()
					_ = s.audit.Append(AuditEntry{ProjectID: c.ProjectID, Actor: "registry",
						Action: "project.register", Result: "rejected",
						Reason: "credential-identity-collision", Origin: "admin"})
					return wrapSentinel(ErrVersion,
						"credential identity %s--%s collides with project %s", c.ProjectID, inst, otherID)
				}
			}
		}
	}
	if existing, ok := s.configs[c.ProjectID]; ok {
		same := existing.Owner == c.Owner && existing.Plan == c.Plan &&
			sameStringSet(existing.Scopes, c.Scopes) &&
			sameStringSet(existing.Instances, c.Instances)
		s.mu.Unlock()
		if same {
			return nil
		}
		_ = s.audit.Append(AuditEntry{ProjectID: c.ProjectID, Actor: "registry",
			Action: "project.register", Result: "rejected",
			Reason: "config-conflict", Origin: "admin"})
		return wrapSentinel(ErrVersion, "project %s already registered with different config", c.ProjectID)
	}
	if _, exists := s.projects[c.ProjectID]; exists {
		// Registered outside config (direct RegisterProject): adopting
		// it into config with a different owner/plan is a conflict.
		p := s.projects[c.ProjectID]
		if p.Owner != c.Owner || p.Plan != c.Plan {
			s.mu.Unlock()
			_ = s.audit.Append(AuditEntry{ProjectID: c.ProjectID, Actor: "registry",
				Action: "project.register", Result: "rejected",
				Reason: "config-conflict", Origin: "admin"})
			return wrapSentinel(ErrVersion, "project %s already registered with different config", c.ProjectID)
		}
		s.configs[c.ProjectID] = c
		s.registerInstancesLocked(c)
		s.mu.Unlock()
		return nil
	}
	s.projects[c.ProjectID] = Project{ProjectID: c.ProjectID, Owner: c.Owner,
		Plan: c.Plan, CreatedAt: time.Now().UTC()}
	s.configs[c.ProjectID] = c
	s.registerInstancesLocked(c)
	s.mu.Unlock()
	return s.audit.Append(AuditEntry{ProjectID: c.ProjectID, Actor: "registry",
		Action: "project.register", Result: "ok", Origin: "admin"})
}

// sameStringSet is a multiset comparison (round 4): duplicate
// elements are seen, so [nil.chat nil.read] -> [nil.chat nil.chat]
// and [inst-1 inst-2] -> [inst-1 inst-1] are a conflict, never
// silently idempotent. Order alone still does not matter.
func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	counts := map[string]int{}
	for _, v := range a {
		counts[v]++
	}
	for _, v := range b {
		counts[v]--
		if counts[v] < 0 {
			return false
		}
	}
	return true
}

// registerInstancesLocked records config instances in the project
// instance registry. Caller holds s.mu.
func (s *Service) registerInstancesLocked(c ProjectConfig) {
	if s.instances[c.ProjectID] == nil {
		s.instances[c.ProjectID] = map[string]bool{}
	}
	for _, inst := range c.Instances {
		s.instances[c.ProjectID][inst] = true
	}
}

// ProjectInstances returns the registered instance ids of a project.
func (s *Service) ProjectInstances(projectID string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.configs[projectID]; ok {
		return append([]string(nil), c.Instances...)
	}
	var out []string
	for inst := range s.instances[projectID] {
		out = append(out, inst)
	}
	return out
}

// AdminProjectFromScopes resolves the admin target project only from
// signed nil.admin:<project> scopes. It never defaults to creatorbot:
// no admin scope, or several without an explicit requested project
// among them, is rejected.
func AdminProjectFromScopes(scopes map[string]bool, requested string) (string, error) {
	var projects []string
	for sc := range scopes {
		if strings.HasPrefix(sc, ScopeAdmin+":") {
			projects = append(projects, strings.TrimPrefix(sc, ScopeAdmin+":"))
		}
	}
	if requested != "" {
		for _, p := range projects {
			if p == requested {
				return p, nil
			}
		}
		return "", ErrForbidden
	}
	if len(projects) == 1 {
		return projects[0], nil
	}
	return "", ErrForbidden
}

// toolsFor returns the tools offered to the model for this project:
// enabled general tools + approved manifest tools, capped in count.
func (s *Service) toolsFor(id Identity) []Tool {
	if _, err := s.project(id); err != nil {
		// Round 6: no catalog for a fabricated instance either.
		return nil
	}
	settings := s.store.GetSettings(id)
	var out []Tool
	for _, t := range GeneralTools {
		if enabled, set := settings.EnabledTools[t.Name]; set && !enabled {
			continue
		}
		out = append(out, t)
	}
	s.mu.Lock()
	if m, ok := s.manifests[key(id.ProjectID, id.InstanceID)]; ok && m.Approved {
		out = append(out, m.Tools...)
	}
	s.mu.Unlock()
	if len(out) > 32 {
		out = out[:32]
	}
	return out
}

// findTool returns the tool and, for a manifest tool, the full
// manifest hash the confirmation proof must be bound to ("" for a
// general catalog tool, whose definition hash still binds the proof).
func (s *Service) findTool(id Identity, name string) (Tool, string, bool) {
	for _, t := range s.toolsFor(id) {
		if t.Name == name {
			s.mu.Lock()
			defer s.mu.Unlock()
			if m, ok := s.manifests[key(id.ProjectID, id.InstanceID)]; ok && m.Approved {
				for _, mt := range m.Tools {
					if mt.Name == name {
						return t, m.Hash, true
					}
				}
			}
			return t, "", true
		}
	}
	return Tool{}, "", false
}

// manifestToolOtherInstance reports whether an approved manifest
// tool of this name exists for another instance of the same
// project. It is never offered or executed here (round 4); Chat
// rejects it as a confirmation/scope failure so a proof minted for
// the other instance cannot execute it on this one either.
func (s *Service) manifestToolOtherInstance(id Identity, name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, m := range s.manifests {
		if k == key(id.ProjectID, id.InstanceID) || !m.Approved ||
			m.ProjectID != id.ProjectID {
			continue
		}
		for _, mt := range m.Tools {
			if mt.Name == name {
				return true
			}
		}
	}
	return false
}
