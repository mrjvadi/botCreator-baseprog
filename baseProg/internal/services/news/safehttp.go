package news

import "baseprog/internal/platform/safehttp"

// The SSRF-safe fetcher lives in platform/safehttp (LAW-EDGE-09, one
// shared pattern); these aliases keep news call sites unchanged.
type (
	safeHTTPConfig  = safehttp.Config
	safeHTTPClient  = safehttp.Client
	safeResponse    = safehttp.Response
	httpStatusError = safehttp.HTTPStatusError
)

const (
	maxDocumentBytes = safehttp.MaxDocumentBytes
	maxImageBytes    = 10 << 20
)

var (
	newSafeHTTPClient = safehttp.NewClient
	safeRequestError  = safehttp.RequestError
)
