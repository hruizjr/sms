// Package m360 is the provider adapter for M360's SMS API ("One API"), Phase 4 Group 9 (decision log
// §27, ADR-0012 as extended on 2026-12-09).
//
// Everything here comes from M360's official documentation, "One API Technical Documentation"
// (M360-L3-AP-001, revision 1.2.3, 2024-12-20; confidential, kept outside Git). The SMS facts the
// adapter relies on are summarized in docs/integrations/m360/integration-note.md, which cites the
// document's sections. Behaviour the document does not state is marked TODO(telco-confirm) and
// handled conservatively.
//
// Until M360 approves the service application and the owner approves production use (gates PG-1,
// PG-9), the adapter is used only against the M360-compatible simulator (package m360sim):
// configuration refuses production and refuses M360's own hosts (decision G9-5). Results are
// "verified against the M360-compatible simulator", never against M360.
//
// The adapter
//   - submits one recipient per request to POST {base}/v4/sms/send and classifies every outcome
//     (submit.go, decision G9-9);
//   - receives M360's delivery-report webhook in Run and hands normalized receipts to the engine's
//     receipt sink (dlr.go, decisions G9-2, G9-4, G9-10).
//
// It never logs request bodies (they carry the app key and secret, the recipient and the message
// text) or delivery-report bodies (they carry the recipient).
package m360

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hruizjr/sms/backend/internal/messaging/provider"
)

// ID is the provider identifier stored with every submission attempt and receipt.
const ID = "m360"

// Basis cites the documentation the declared capabilities come from.
const Basis = "M360 One API Technical Documentation, M360-L3-AP-001 rev. 1.2.3 (2024-12-20); Appendix C, §4.4"

// MaxSegments is M360's documented maximum: 1,530 characters with dcs 0 or 1 and 670 with dcs 3 or 8
// (Appendix C), which is 10 segments of 153 or 67 characters (decision G9-3).
const MaxSegments = 10

// SendPath is the documented SMS send endpoint (§4.1 a).
const SendPath = "/v4/sms/send"

// DLRPathPrefix is the path prefix of the delivery-report webhook; the secret token follows it
// (decision G9-4). The full URL is configured in M360's Client Dashboard.
const DLRPathPrefix = "/m360/dlr/"

// MinDLRTokenLength is the minimum length of the webhook's secret path token.
const MinDLRTokenLength = 32

// Documented data coding schemes (Appendix C).
const (
	dcsGSM7 = 0 // SMSC default alphabet
	dcsUCS2 = 8 // UCS-2
)

// Config configures the adapter.
type Config struct {
	// BaseURL is the scheme and host of the M360 API, for example "http://127.0.0.1:8090" for the
	// M360-compatible simulator. The adapter appends SendPath.
	BaseURL string
	// AppKey and AppSecret are the client application's credentials (§2.1). They are sent as body
	// fields, as documented, and never logged.
	AppKey    string
	AppSecret string
	// DLRListenAddr is the address the delivery-report webhook listens on (for example ":8091").
	// Empty disables the webhook: Run then only waits for ctx.
	DLRListenAddr string
	// DLRToken is the secret path token of the webhook (at least MinDLRTokenLength characters).
	DLRToken string
	// DLRAllowedSources, if not empty, restricts the webhook to these source address ranges. The
	// address checked is the TCP peer, so a proxy in front of the webhook must not be used with it.
	DLRAllowedSources []netip.Prefix
	// HTTPClient sends submissions; nil uses a client without its own timeout (every submission
	// carries the dispatcher's deadline in its context).
	HTTPClient *http.Client
	// Logger receives operator-visible warnings (codes only, never bodies); nil discards them.
	Logger *slog.Logger
}

// Adapter implements provider.Provider for M360. It is safe for concurrent use.
type Adapter struct {
	cfg      Config
	client   *http.Client
	sendURL  string
	logger   *slog.Logger
	counters counters
}

var _ provider.Provider = (*Adapter)(nil)

// New validates cfg and returns an adapter. It opens no connection and starts nothing.
func New(cfg Config) (*Adapter, error) {
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("m360: base URL must be an http or https URL with a host and no path")
	}
	if cfg.AppKey == "" || cfg.AppSecret == "" {
		return nil, errors.New("m360: app key and app secret are required")
	}
	if cfg.DLRListenAddr != "" && len(cfg.DLRToken) < MinDLRTokenLength {
		return nil, fmt.Errorf("m360: the delivery-report token must have at least %d characters", MinDLRTokenLength)
	}
	if strings.ContainsAny(cfg.DLRToken, "/?#% ") {
		return nil, errors.New("m360: the delivery-report token must not contain '/', '?', '#', '%' or spaces")
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{
			// Never follow redirects: an unexpected redirect is treated as an undocumented answer.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Adapter{
		cfg:     cfg,
		client:  client,
		sendURL: strings.TrimSuffix(u.Scheme+"://"+u.Host, "/") + SendPath,
		logger:  logger,
	}, nil
}

// ID implements provider.Provider.
func (a *Adapter) ID() string { return ID }

// Capabilities implements provider.Provider. Values M360's documentation does not state are
// SupportUnknown and treated conservatively by the engine (decision log §15, S4).
func (a *Adapter) Capabilities() provider.Capabilities {
	return provider.Capabilities{
		DeliveryReceipts:   provider.SupportYes,     // DLR webhook, §4.4
		StatusQuery:        provider.SupportUnknown, // no status query API is documented
		DuplicateDetection: provider.SupportUnknown, // TODO(telco-confirm): is a repeated request_id rejected?
		EncodingGSM7:       provider.SupportYes,     // dcs 0, Appendix C
		EncodingUCS2:       provider.SupportYes,     // dcs 8, Appendix C
		MaxSegments:        MaxSegments,
		Basis:              Basis,
	}
}

// Stats is a snapshot of the adapter's counters, for tests and operator diagnostics.
type Stats struct {
	ReportsStored       int64 // delivery reports stored through the sink
	ReportsIgnored      int64 // reports acknowledged but not stored (other channel, unknown status)
	ReportsRefused      int64 // requests refused (authentication, method, size, malformed body)
	ReportsSinkFailures int64 // reports the sink could not store (answered 503 so M360 retries)
}

type counters struct {
	stored, ignored, refused, sinkFailures atomic.Int64
}

// Stats returns a snapshot of the counters.
func (a *Adapter) Stats() Stats {
	return Stats{
		ReportsStored:       a.counters.stored.Load(),
		ReportsIgnored:      a.counters.ignored.Load(),
		ReportsRefused:      a.counters.refused.Load(),
		ReportsSinkFailures: a.counters.sinkFailures.Load(),
	}
}

// reportTimeout bounds the handling of one delivery report: M360 expects an answer within 10
// seconds (§4.4), so the adapter must answer before that.
const reportTimeout = 8 * time.Second
