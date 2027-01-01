package news

import (
	stdhtml "html"
	"net/url"
	"strings"
)

// License modes (LAW-BASEPROG-NEWS-22). The mode alone never grants full
// text: publisher_policy and licensed_account_terms additionally need the
// explicit per-feed grant recorded in the catalog (allow_full_text /
// allow_image), which the operator sets only from a written publisher
// policy or the licensed account terms. discovery, metadata, empty and
// unknown modes are fail-closed metadata-only: headline, short summary
// and link, no extraction, no stored image.
const (
	LicenseDiscovery            = "discovery"
	LicenseMetadata             = "metadata"
	LicensePublisherPolicy      = "publisher_policy"
	LicenseLicensedAccountTerms = "licensed_account_terms"
)

const (
	maxTitleRunes     = 512
	maxPublisherRunes = 200
	maxSummaryRunes   = 320
)

// normalizeLicenseMode lower-cases a catalog value; anything unrecognized
// becomes metadata (fail-closed), never a grant.
func normalizeLicenseMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case LicenseDiscovery:
		return LicenseDiscovery
	case LicensePublisherPolicy:
		return LicensePublisherPolicy
	case LicenseLicensedAccountTerms:
		return LicenseLicensedAccountTerms
	default:
		return LicenseMetadata
	}
}

func knownLicenseMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case LicenseDiscovery, LicenseMetadata, LicensePublisherPolicy, LicenseLicensedAccountTerms:
		return true
	}
	return false
}

// fullTextAllowed reports whether stored/served full text is permitted.
// Licensed providers are never scraped to obtain it (see processCandidate);
// their full text may only come from the provider API response itself.
func fullTextAllowed(mode string, grant bool) bool {
	if !grant {
		return false
	}
	mode = normalizeLicenseMode(mode)
	return mode == LicensePublisherPolicy || mode == LicenseLicensedAccountTerms
}

func imageAllowed(mode string, grant bool) bool {
	return fullTextAllowed(mode, grant)
}

// enforceLicense strips anything the article's license does not permit.
// It runs on write (Store.UpsertAll) and on every read path, so legacy
// documents stored before NEWS-22 cannot leak full text or images.
func enforceLicense(a Article) Article {
	a.LicenseMode = normalizeLicenseMode(a.LicenseMode)
	if a.Attribution == "" {
		a.Attribution = a.Publisher
	}
	a.Title = plainText(a.Title, maxTitleRunes)
	a.Publisher = plainText(a.Publisher, maxPublisherRunes)
	a.Attribution = plainText(a.Attribution, maxPublisherRunes)
	a.Summary = plainText(a.Summary, maxSummaryRunes)
	if validArticleURL(a.URL) == "" {
		a.URL = ""
	}
	if validArticleURL(a.CanonicalURL) == "" {
		a.CanonicalURL = ""
	}
	if validArticleURL(a.DiscoveryURL) == "" {
		a.DiscoveryURL = ""
	}
	if !fullTextAllowed(a.LicenseMode, a.FullTextAllowed) {
		a.ContentText = ""
		a.ContentHTML = ""
		if a.ExtractionStatus == ExtractionExtracted {
			a.ExtractionStatus = ExtractionMetadataOnly
		}
	}
	if !imageAllowed(a.LicenseMode, a.ImageAllowed) {
		a.Image = MediaRef{}
	} else if a.Image.OriginalURL != "" && validArticleURL(a.Image.OriginalURL) == "" {
		a.Image = MediaRef{}
	}
	return a
}

// enforceSummary is enforceLicense for the summary view: it runs on
// every summary read, including Redis cache hits, so a cached or legacy
// summary can never serve an ungranted image, markup title, unsafe URL
// or a summary over 320 runes (NEWS-22).
func enforceSummary(s ArticleSummary) ArticleSummary {
	s.LicenseMode = normalizeLicenseMode(s.LicenseMode)
	if s.Attribution == "" {
		s.Attribution = s.Publisher
	}
	s.Title = plainText(s.Title, maxTitleRunes)
	s.Publisher = plainText(s.Publisher, maxPublisherRunes)
	s.Attribution = plainText(s.Attribution, maxPublisherRunes)
	s.Summary = plainText(s.Summary, maxSummaryRunes)
	if validArticleURL(s.URL) == "" {
		s.URL = ""
	}
	if !fullTextAllowed(s.LicenseMode, s.FullTextAllowed) && s.ExtractionStatus == ExtractionExtracted {
		s.ExtractionStatus = ExtractionMetadataOnly
	}
	if !imageAllowed(s.LicenseMode, s.ImageAllowed) {
		s.Image = MediaRef{}
	} else if s.Image.OriginalURL != "" && validArticleURL(s.Image.OriginalURL) == "" {
		s.Image = MediaRef{}
	}
	return s
}

// validArticleURL returns the normalized URL only for absolute http/https
// URLs with a host and no embedded credentials; anything else (javascript:,
// data:, file:, scheme-relative, userinfo) returns "" and must not be
// stored or served (D2-P1-13).
func validArticleURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n<>\"'") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return ""
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return normalizeArticleURL(raw)
}

// plainText strips markup, unescapes entities, collapses whitespace and
// caps length in runes. Titles and publishers are served as plain text
// only, never as markup a consumer could inject (D2-P1-13).
func plainText(s string, maxRunes int) string {
	s = stripMarkup(stdhtml.UnescapeString(s))
	s = strings.Join(strings.Fields(s), " ")
	if maxRunes > 0 {
		if r := []rune(s); len(r) > maxRunes {
			s = strings.TrimSpace(string(r[:maxRunes]))
		}
	}
	return s
}

// contentHTMLFromText renders the served HTML view from the one stored
// copy (ContentText). The dual text+HTML storage is gone (record
// optimization, D2-P2-17): HTML is derived on read, escaped, paragraph
// per blank-line block.
func contentHTMLFromText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	var b strings.Builder
	for _, para := range strings.Split(text, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		b.WriteString("<p>")
		b.WriteString(stdhtml.EscapeString(para))
		b.WriteString("</p>")
	}
	return b.String()
}
