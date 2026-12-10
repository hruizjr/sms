// Package delivery sends status callbacks (Phase 4 Group 12, decision log §30). It runs in the dispatcher process
// (G12-8), so the data plane delivers callbacks and the portals never wait on a customer's server.
//
// Each cycle walks every organization. Pending deliveries of disabled endpoints are failed (endpoint_disabled);
// due deliveries of enabled endpoints are claimed with a lease (one transaction), sent concurrently with a bounded
// number of workers and no transaction open (AGENTS.md §7.8), and their outcome is recorded in a second
// transaction. A crash between the two leaves the delivery pending; it is sent again when the lease ends, which is
// why callbacks are delivered at least once and carry an event ID for deduplication (G12-3).
//
// A callback is a POST of a JSON body, signed as in the Standard Webhooks convention (webhook.Sign, G12-5). Any
// 2xx response within the timeout is success; anything else is retried with exponential backoff and jitter until
// webhook.RetryWindow after the event was recorded. Redirects are not followed and every address the client
// connects to is checked (webhook.DialControl, G12-6). Environment proxy settings are ignored.
package delivery

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/hruizjr/sms/backend/internal/database"
	"github.com/hruizjr/sms/backend/internal/database/sqlcgen"
	"github.com/hruizjr/sms/backend/internal/messaging"
	"github.com/hruizjr/sms/backend/internal/tenancy"
	"github.com/hruizjr/sms/backend/internal/webhook"
)

// Defaults (G12-3, G12-8). They are engineering values, not customer commitments, except the retry window.
const (
	DefaultPollInterval = time.Second
	DefaultBatchSize    = 50
	DefaultConcurrency  = 8
	DefaultTimeout      = 10 * time.Second
	// MaxTimeout is the longest per-attempt timeout allowed (G12-3).
	MaxTimeout = 10 * time.Second
	// RetryBaseDelay and RetryMaxDelay shape the backoff between attempts (G12-3).
	RetryBaseDelay = 30 * time.Second
	RetryMaxDelay  = time.Hour
	// maxResponseBytes is how much of a response body is read (and discarded) before the connection is closed.
	maxResponseBytes = 4 << 10
	userAgent        = "sms-platform-webhooks/1"
)

// Failure classes stored in webhook_deliveries.last_error.
const (
	errTimeout            = "timeout"
	errConnection         = "connection_error"
	errTLS                = "tls_error"
	errBlockedDestination = "blocked_destination"
	errRedirect           = "redirect"
	errHTTPStatus         = "http_status"
	errInternal           = "internal_error"
)

// Config configures a Deliverer.
type Config struct {
	PollInterval time.Duration
	BatchSize    int
	Concurrency  int
	// Timeout bounds one attempt, from connecting to reading the response headers (at most MaxTimeout).
	Timeout time.Duration
	// AllowPrivateDestinations permits private, loopback and link-local addresses (local development and tests
	// only, refused in production by the configuration, G12-6).
	AllowPrivateDestinations bool
}

// Stats counts what one cycle did.
type Stats struct {
	Claimed, Delivered, Retried, Failed, Disabled int
}

// Deliverer sends status callbacks. Create it with New.
type Deliverer struct {
	db     *database.DB
	cipher *webhook.Cipher
	cfg    Config
	client *http.Client
	logger *slog.Logger
	// now and jitter are replaceable in tests. jitter returns a factor in [0.5, 1) applied to backoff delays.
	now    func() time.Time
	jitter func() float64
}

// New returns a Deliverer.
func New(db *database.DB, cipher *webhook.Cipher, cfg Config, logger *slog.Logger) (*Deliverer, error) {
	if cipher == nil {
		return nil, webhook.ErrUnavailable
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = DefaultPollInterval
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = DefaultBatchSize
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = DefaultConcurrency
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.Timeout > MaxTimeout {
		return nil, fmt.Errorf("webhook timeout %s exceeds %s", cfg.Timeout, MaxTimeout)
	}
	dialer := &net.Dialer{Timeout: cfg.Timeout}
	if !cfg.AllowPrivateDestinations {
		dialer.Control = webhook.DialControl
	}
	transport := &http.Transport{
		Proxy:                 nil, // callbacks go directly to the customer's server
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   cfg.Timeout,
		ResponseHeaderTimeout: cfg.Timeout,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   cfg.Concurrency,
		IdleConnTimeout:       90 * time.Second,
		ForceAttemptHTTP2:     true,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   cfg.Timeout,
		// Redirects are not followed (G12-3): a 3xx response is a failed attempt.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Deliverer{
		db: db, cipher: cipher, cfg: cfg, client: client, logger: logger, now: time.Now,
		jitter: func() float64 { return 0.5 + rand.Float64()/2 }, //nolint:gosec // G404: backoff jitter, not security
	}, nil
}

// Run delivers callbacks until ctx is done, then waits for attempts in flight and closes idle connections.
func (d *Deliverer) Run(ctx context.Context) error {
	defer d.client.CloseIdleConnections()
	ticker := time.NewTicker(d.cfg.PollInterval)
	defer ticker.Stop()
	for {
		if _, err := d.RunOnce(ctx); err != nil && ctx.Err() == nil {
			d.logger.ErrorContext(ctx, "callback delivery cycle failed", slog.String("error", err.Error()))
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

// RunOnce runs one cycle over every organization. A failing organization is logged and does not stop the others.
func (d *Deliverer) RunOnce(ctx context.Context) (Stats, error) {
	var stats Stats
	tenants := tenancy.NewRepository(d.db.Pool())
	var after tenancy.ID
	for {
		page, err := tenants.List(ctx, after, tenancy.MaxPageSize)
		if err != nil {
			return stats, fmt.Errorf("list tenants: %w", err)
		}
		for _, t := range page {
			if err := d.runTenant(ctx, t.ID, &stats); err != nil {
				if ctx.Err() != nil {
					return stats, ctx.Err()
				}
				d.logger.ErrorContext(ctx, "callback delivery failed", slog.String("tenant_id", t.ID.String()), slog.String("error", err.Error()))
			}
		}
		if len(page) < tenancy.MaxPageSize {
			return stats, nil
		}
		after = page[len(page)-1].ID
	}
}

// request is one claimed delivery, ready to send.
type request struct {
	id           pgtype.UUID
	attempt      int32
	expiresAt    time.Time
	url          string
	eventID      string
	body         []byte
	sealedSecret []byte
}

func (d *Deliverer) runTenant(ctx context.Context, tenantID tenancy.ID, stats *Stats) error {
	var reqs []request
	err := d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgtype.UUID{Bytes: tenantID, Valid: true}
		n, err := q.FailPendingWebhookDeliveriesOfDisabledEndpoints(ctx, tid)
		if err != nil {
			return err
		}
		stats.Disabled += int(n)
		ids, err := q.ClaimDueWebhookDeliveries(ctx, sqlcgen.ClaimDueWebhookDeliveriesParams{
			TenantID: tid, BatchSize: int32(d.cfg.BatchSize), LeaseSeconds: d.lease().Seconds(), //nolint:gosec // G115: small configured value
		})
		if err != nil || len(ids) == 0 {
			return err
		}
		rows, err := q.GetWebhookDeliveryRequests(ctx, sqlcgen.GetWebhookDeliveryRequestsParams{TenantID: tid, Ids: ids})
		if err != nil {
			return err
		}
		reqs = make([]request, 0, len(rows))
		for _, r := range rows {
			body, err := payload(r)
			if err != nil {
				return err
			}
			reqs = append(reqs, request{
				id: r.ID, attempt: r.AttemptCount, expiresAt: r.ExpiresAt, url: r.Url,
				eventID: webhook.EventID(r.EventID.Bytes).String(), body: body, sealedSecret: r.SecretCiphertext,
			})
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("claim deliveries: %w", err)
	}
	stats.Claimed += len(reqs)

	// Send with bounded concurrency; the outcomes are recorded together afterwards.
	outcomes := make([]outcome, len(reqs))
	sem := make(chan struct{}, d.cfg.Concurrency)
	var wg sync.WaitGroup
	for i := range reqs {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			defer func() {
				if r := recover(); r != nil {
					d.logger.Error("callback attempt panicked", slog.String("tenant_id", tenantID.String()), slog.Any("panic", r))
					outcomes[i] = outcome{class: errInternal}
				}
			}()
			outcomes[i] = d.send(ctx, tenantID, reqs[i])
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		// Shutting down: the claimed deliveries are sent again after their lease.
		return nil
	}
	return d.record(ctx, tenantID, reqs, outcomes, stats)
}

// lease is how long a claimed delivery is reserved for its attempt: longer than the attempt can take.
func (d *Deliverer) lease() time.Duration { return d.cfg.Timeout + 20*time.Second }

// outcome is the result of one attempt: success, or the failure class and, when a response arrived, its status.
type outcome struct {
	ok     bool
	status int
	class  string
}

func (d *Deliverer) send(ctx context.Context, tenantID tenancy.ID, r request) outcome {
	secret, err := d.cipher.Open(tenantID, r.sealedSecret)
	if err != nil {
		d.logger.ErrorContext(ctx, "callback secret cannot be decrypted", slog.String("tenant_id", tenantID.String()), slog.String("error", err.Error()))
		return outcome{class: errInternal}
	}
	ctx, cancel := context.WithTimeout(ctx, d.cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.url, bytes.NewReader(r.body))
	if err != nil {
		return outcome{class: errBlockedDestination}
	}
	if req.URL.Scheme != "https" && !d.cfg.AllowPrivateDestinations {
		return outcome{class: errBlockedDestination}
	}
	ts := d.now().Unix()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("webhook-id", r.eventID)
	req.Header.Set("webhook-timestamp", strconv.FormatInt(ts, 10))
	req.Header.Set("webhook-signature", webhook.Sign(secret, r.eventID, ts, r.body))
	resp, err := d.client.Do(req)
	if err != nil {
		return outcome{class: classify(err)}
	}
	defer func() { _ = resp.Body.Close() }()                                // the body is discarded; a close error changes nothing
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes)) // the content is not used
	switch {
	case resp.StatusCode >= 200 && resp.StatusCode <= 299:
		return outcome{ok: true, status: resp.StatusCode}
	case resp.StatusCode >= 300 && resp.StatusCode <= 399:
		return outcome{status: resp.StatusCode, class: errRedirect}
	}
	return outcome{status: resp.StatusCode, class: errHTTPStatus}
}

// classify maps a client error to a failure class.
func classify(err error) string {
	var netErr net.Error
	var certErr *tls.CertificateVerificationError
	var recordErr tls.RecordHeaderError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	switch {
	case errors.Is(err, webhook.ErrBlockedDestination):
		return errBlockedDestination
	case errors.As(err, &certErr), errors.As(err, &recordErr), errors.As(err, &unknownAuth), errors.As(err, &hostErr):
		return errTLS
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &netErr) && netErr.Timeout():
		return errTimeout
	}
	return errConnection
}

// record stores the outcomes of one batch. A stale outcome (the delivery was claimed again after its lease) is
// ignored by the attempt-count fence.
func (d *Deliverer) record(ctx context.Context, tenantID tenancy.ID, reqs []request, outcomes []outcome, stats *Stats) error {
	return d.db.InTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		tid := pgtype.UUID{Bytes: tenantID, Valid: true}
		for i, r := range reqs {
			o := outcomes[i]
			var status *int32
			if o.status != 0 {
				s := int32(o.status) //nolint:gosec // G115: an HTTP status code
				status = &s
			}
			if o.ok {
				if _, err := q.MarkWebhookDeliveryDelivered(ctx, sqlcgen.MarkWebhookDeliveryDeliveredParams{
					TenantID: tid, ID: r.id, AttemptCount: r.attempt, LastResponseStatus: status,
				}); err != nil {
					return err
				}
				stats.Delivered++
				continue
			}
			delay := d.backoff(int(r.attempt))
			if _, err := q.ScheduleWebhookDeliveryRetry(ctx, sqlcgen.ScheduleWebhookDeliveryRetryParams{
				TenantID: tid, ID: r.id, AttemptCount: r.attempt, LastResponseStatus: status, LastError: &o.class,
				RetryAfterSeconds: delay.Seconds(),
			}); err != nil {
				return err
			}
			if d.now().Add(delay).Before(r.expiresAt) {
				stats.Retried++
			} else {
				stats.Failed++
			}
		}
		return nil
	})
}

// backoff is the delay before the attempt after attempt number n (1-based): RetryBaseDelay doubled per attempt, at
// most RetryMaxDelay, times the jitter.
func (d *Deliverer) backoff(n int) time.Duration {
	delay := RetryBaseDelay
	for i := 1; i < n && delay < RetryMaxDelay; i++ {
		delay *= 2
	}
	delay = min(delay, RetryMaxDelay)
	return time.Duration(float64(delay) * d.jitter())
}

// event is the JSON body of a callback (G12-5).
type event struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	CreatedAt time.Time `json:"created_at"`
	Data      any       `json:"data"`
}

// statusData is the data of a message.status_changed event: the same fields and values as the public API's
// message, without its text.
type statusData struct {
	MessageID       string        `json:"message_id"`
	ClientReference *string       `json:"client_reference"`
	To              string        `json:"to"`
	SenderID        string        `json:"sender_id"`
	BlastID         *string       `json:"blast_id"`
	Status          string        `json:"status"`
	StatusCategory  string        `json:"status_category"`
	StatusReason    *statusReason `json:"status_reason"`
	StatusUpdatedAt time.Time     `json:"status_updated_at"`
}

type statusReason struct {
	Code        string `json:"code"`
	Description string `json:"description"`
}

// payload builds the body of one delivery from its event.
func payload(r sqlcgen.GetWebhookDeliveryRequestsRow) ([]byte, error) {
	ev := event{ID: webhook.EventID(r.EventID.Bytes).String(), Type: r.EventType, CreatedAt: r.EventCreatedAt.UTC()}
	switch r.EventType {
	case webhook.EventTest:
		ev.Data = struct{}{}
	case webhook.EventMessageStatusChanged:
		if r.Status == nil || r.StatusUpdatedAt == nil || r.Destination == nil || r.SenderID == nil || !r.MessageID.Valid {
			return nil, fmt.Errorf("status event %s is incomplete", ev.ID)
		}
		status := messaging.Status(*r.Status)
		data := statusData{
			MessageID: messaging.MessageID(r.MessageID.Bytes).String(), ClientReference: r.ClientReference,
			To: *r.Destination, SenderID: *r.SenderID, Status: string(status), StatusCategory: string(status.Category()),
			StatusUpdatedAt: r.StatusUpdatedAt.UTC(),
		}
		if r.BlastID.Valid {
			b := messaging.BlastID(r.BlastID.Bytes).String()
			data.BlastID = &b
		}
		if r.StatusReason != nil {
			reason := messaging.Reason(*r.StatusReason)
			data.StatusReason = &statusReason{Code: string(reason), Description: reason.Description()}
		}
		ev.Data = data
	default:
		return nil, fmt.Errorf("event %s has unknown type %q", ev.ID, r.EventType)
	}
	return json.Marshal(ev)
}
