// Package toutye is the official Go client for the Toutye API: send and receive
// WhatsApp messages, manage contacts, templates and campaigns, and verify webhooks.
//
//	client, err := toutye.NewClient("") // reads TOUTYE_API_KEY
//	msg, err := client.Messages.Send(ctx, &toutye.MessageSendParams{
//		To:   toutye.String("+2250700000000"),
//		Type: "text",
//		Text: &toutye.TextContent{Body: "Your order is on its way."},
//	})
package toutye

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	mrand "math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Version is the version of this library.
const Version = "1.0.0"

const (
	// DefaultBaseURL is the production API address.
	DefaultBaseURL = "https://api.toutye.com"
	// StagingBaseURL is the staging API address.
	StagingBaseURL = "https://api.staging.toutye.com"
	// DefaultTimeout is the time one attempt may take.
	DefaultTimeout = 30 * time.Second
	// DefaultMaxRetries is how many times a failed request is tried again.
	DefaultMaxRetries = 2
)

const userAgent = "toutye-go/" + Version

// Client calls the Toutye API. It is safe for concurrent use.
type Client struct {
	apiKey     string
	baseURL    string
	timeout    time.Duration
	maxRetries int
	httpClient *http.Client
	sleep      func(context.Context, time.Duration) error

	Messages         *MessagesService
	Contacts         *ContactsService
	Conversations    *ConversationsService
	Templates        *TemplatesService
	Campaigns        *CampaignsService
	Files            *FilesService
	Account          *AccountService
	Numbers          *NumbersService
	Wallet           *WalletService
	Pricing          *PricingService
	WebhookEndpoints *WebhookEndpointsService
	Events           *EventsService
}

// Option changes how a Client is built.
type Option func(*Client)

// WithBaseURL sets the API address (default https://api.toutye.com).
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") } }

// WithTimeout sets the time one attempt may take (default 30 s).
func WithTimeout(d time.Duration) Option { return func(c *Client) { c.timeout = d } }

// WithMaxRetries sets how many times a failed request is tried again (default 2).
func WithMaxRetries(n int) Option {
	return func(c *Client) {
		if n < 0 {
			n = 0
		}
		c.maxRetries = n
	}
}

// WithHTTPClient sets the HTTP client that carries requests.
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// NewClient builds a Client. An empty apiKey reads the TOUTYE_API_KEY environment variable.
func NewClient(apiKey string, opts ...Option) (*Client, error) {
	if apiKey == "" {
		apiKey = os.Getenv("TOUTYE_API_KEY")
	}
	if apiKey == "" {
		return nil, errors.New("toutye: no API key: pass one to NewClient or set TOUTYE_API_KEY")
	}
	c := &Client{
		apiKey:     apiKey,
		baseURL:    DefaultBaseURL,
		timeout:    DefaultTimeout,
		maxRetries: DefaultMaxRetries,
		httpClient: http.DefaultClient,
		sleep:      sleepCtx,
	}
	for _, o := range opts {
		o(c)
	}
	c.Messages = &MessagesService{c}
	c.Contacts = &ContactsService{c}
	c.Conversations = &ConversationsService{c}
	c.Templates = &TemplatesService{c}
	c.Campaigns = &CampaignsService{c}
	c.Files = &FilesService{c}
	c.Account = &AccountService{c}
	c.Numbers = &NumbersService{c}
	c.Wallet = &WalletService{c}
	c.Pricing = &PricingService{c}
	c.WebhookEndpoints = &WebhookEndpointsService{c}
	c.Events = &EventsService{c}
	return c, nil
}

// RequestOption changes one request.
type RequestOption func(*requestConfig)

type requestConfig struct{ idempotencyKey string }

// WithIdempotencyKey sends an Idempotency-Key header: the same key acts once, and
// the request may be retried safely.
func WithIdempotencyKey(key string) RequestOption {
	return func(r *requestConfig) { r.idempotencyKey = key }
}

func applyOptions(opts []RequestOption) requestConfig {
	var r requestConfig
	for _, o := range opts {
		o(&r)
	}
	return r
}

type request struct {
	method      string
	path        string
	query       url.Values
	body        any    // JSON body
	raw         []byte // raw body (files.upload)
	contentType string
	idemKey     string
}

func (c *Client) do(ctx context.Context, r request, out any) error {
	var payload []byte
	contentType := ""
	if r.raw != nil {
		payload, contentType = r.raw, r.contentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
	} else if r.body != nil {
		b, err := json.Marshal(r.body)
		if err != nil {
			return fmt.Errorf("toutye: encode request: %w", err)
		}
		payload, contentType = b, "application/json"
	}
	u := c.baseURL + r.path
	if len(r.query) > 0 {
		u += "?" + r.query.Encode()
	}
	retryable := r.method == http.MethodGet || r.method == http.MethodDelete || r.idemKey != ""
	for attempt := 0; ; attempt++ {
		status, header, body, err := c.once(ctx, r.method, u, payload, contentType, r.idemKey)
		if err == nil && status < 300 {
			if out == nil || len(body) == 0 {
				return nil
			}
			if jerr := json.Unmarshal(body, out); jerr != nil {
				return &Error{Kind: KindAPI, StatusCode: status, Code: "invalid_response", Message: "The answer could not be read: " + jerr.Error(), RequestID: header.Get("X-Request-Id"), Err: jerr}
			}
			return nil
		}
		var apiErr *Error
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			apiErr = &Error{Kind: KindConnection, Code: "connection_error", Message: err.Error(), Err: err}
		} else {
			apiErr = errorFromResponse(status, header, body)
		}
		again := retryable && attempt < c.maxRetries && (apiErr.Kind == KindConnection || status == 429 || status >= 500)
		if !again {
			return apiErr
		}
		wait := backoff(attempt + 1)
		if header != nil {
			if d, ok := parseRetryAfter(header.Get("Retry-After")); ok {
				wait = d
			}
		}
		if serr := c.sleep(ctx, wait); serr != nil {
			return serr
		}
	}
}

func (c *Client) once(ctx context.Context, method, u string, payload []byte, contentType, idemKey string) (int, http.Header, []byte, error) {
	actx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(actx, method, u, body)
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	res, err := c.httpClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return 0, nil, nil, err
	}
	return res.StatusCode, res.Header, b, nil
}

func backoff(n int) time.Duration {
	d := math.Min(0.5*math.Pow(2, float64(n-1)), 8)
	return time.Duration(d * (0.75 + 0.25*mrand.Float64()) * float64(time.Second))
}

const maxRetryAfter = 60 * time.Second

func parseRetryAfter(v string) (time.Duration, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	var d time.Duration
	if s, err := strconv.Atoi(v); err == nil {
		d = time.Duration(s) * time.Second
	} else if t, err := http.ParseTime(v); err == nil {
		d = time.Until(t)
	} else {
		return 0, false
	}
	if d < 0 {
		d = 0
	}
	if d > maxRetryAfter {
		d = maxRetryAfter
	}
	return d, true
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func pathID(id string) string { return url.PathEscape(id) }

// String returns a pointer to v.
func String(v string) *string { return &v }

// Bool returns a pointer to v.
func Bool(v bool) *bool { return &v }

// Int returns a pointer to v.
func Int(v int) *int { return &v }

// Int64 returns a pointer to v.
func Int64(v int64) *int64 { return &v }

// Float64 returns a pointer to v.
func Float64(v float64) *float64 { return &v }

// Time returns a pointer to v.
func Time(v time.Time) *time.Time { return &v }

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// query helpers
type query url.Values

func (q query) str(k string, v *string) {
	if v != nil {
		url.Values(q).Set(k, *v)
	}
}
func (q query) integer(k string, v *int) {
	if v != nil {
		url.Values(q).Set(k, strconv.Itoa(*v))
	}
}
func (q query) time(k string, v *time.Time) {
	if v != nil {
		url.Values(q).Set(k, formatTime(*v))
	}
}
func (q query) boolean(k string, v *bool) {
	if v != nil {
		url.Values(q).Set(k, strconv.FormatBool(*v))
	}
}
