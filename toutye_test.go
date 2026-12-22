package toutye

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is an http.RoundTripper that records requests and answers from a script.
type fake struct {
	mu      sync.Mutex
	reqs    []*http.Request
	bodies  [][]byte
	answers []func(*http.Request) (*http.Response, error)
}

func (f *fake) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var b []byte
	if r.Body != nil {
		b, _ = io.ReadAll(r.Body)
	}
	f.reqs = append(f.reqs, r)
	f.bodies = append(f.bodies, b)
	i := len(f.reqs) - 1
	if i >= len(f.answers) {
		i = len(f.answers) - 1
	}
	return f.answers[i](r)
}

func reply(status int, body string, headers ...string) func(*http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		h := http.Header{"Content-Type": {"application/json"}}
		for i := 0; i+1 < len(headers); i += 2 {
			h.Set(headers[i], headers[i+1])
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
}

func netFail() func(*http.Request) (*http.Response, error) {
	return func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") }
}

func newTest(t *testing.T, answers ...func(*http.Request) (*http.Response, error)) (*Client, *fake, *[]time.Duration) {
	t.Helper()
	f := &fake{answers: answers}
	c, err := NewClient("tt_test_abc", WithBaseURL("https://api.example.test/"), WithHTTPClient(&http.Client{Transport: f}))
	if err != nil {
		t.Fatal(err)
	}
	var waits []time.Duration
	c.sleep = func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }
	return c, f, &waits
}

const messageJSON = `{"id":"msg_1","conversationId":null,"contactId":"ct_1","from":"num_1","to":"+2250700000000","direction":"out","type":"text","content":{"body":"hi"},"status":"queued","error":null,"category":"service","priceMicros":0,"source":"api","clientRef":null,"scheduledAt":null,"sentAt":null,"deliveredAt":null,"readAt":null,"failedAt":null,"erasedAt":null,"createdAt":"2026-12-09T10:00:00.000Z","unknownField":1}`

func TestNewClientKey(t *testing.T) {
	t.Setenv("TOUTYE_API_KEY", "")
	if _, err := NewClient(""); err == nil {
		t.Fatal("want an error without a key")
	}
	t.Setenv("TOUTYE_API_KEY", "tt_env")
	c, err := NewClient("")
	if err != nil || c.apiKey != "tt_env" || c.baseURL != DefaultBaseURL || c.timeout != 30*time.Second || c.maxRetries != 2 {
		t.Fatalf("defaults wrong: %+v %v", c, err)
	}
}

func TestSendBuildsRequest(t *testing.T) {
	c, f, _ := newTest(t, reply(202, messageJSON))
	at := time.Date(2026, 12, 24, 9, 0, 0, 0, time.FixedZone("x", 2*3600))
	m, err := c.Messages.Send(context.Background(), &MessageSendParams{
		To: String("+2250700000000"), Type: "text", Text: &TextContent{Body: "hi", PreviewURL: Bool(false)}, ScheduledAt: &at,
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "msg_1" || m.To == nil || *m.To != "+2250700000000" || m.ConversationID != nil || m.CreatedAt.Year() != 2026 || *m.PriceMicros != 0 {
		t.Fatalf("decoded wrong: %+v", m)
	}
	r := f.reqs[0]
	if r.Method != "POST" || r.URL.String() != "https://api.example.test/v1/messages" {
		t.Fatalf("url %s %s", r.Method, r.URL)
	}
	for k, v := range map[string]string{"Authorization": "Bearer tt_test_abc", "User-Agent": "toutye-go/" + Version, "Content-Type": "application/json", "Accept": "application/json"} {
		if r.Header.Get(k) != v {
			t.Errorf("%s = %q", k, r.Header.Get(k))
		}
	}
	if len(r.Header.Get("Idempotency-Key")) != 36 {
		t.Errorf("no generated Idempotency-Key: %q", r.Header.Get("Idempotency-Key"))
	}
	want := `{"to":"+2250700000000","type":"text","text":{"body":"hi","previewUrl":false},"scheduledAt":"2026-12-24T07:00:00Z"}`
	if string(f.bodies[0]) != want {
		t.Errorf("body\n got %s\nwant %s", f.bodies[0], want)
	}
	if !at.Equal(time.Date(2026, 12, 24, 7, 0, 0, 0, time.UTC)) || at.Location().String() != "x" {
		t.Error("caller's time was changed")
	}
}

func TestSendIdempotencyKeySources(t *testing.T) {
	c, f, _ := newTest(t, reply(202, messageJSON))
	ctx := context.Background()
	_, _ = c.Messages.Send(ctx, &MessageSendParams{Type: "text", Text: &TextContent{Body: "a"}}, WithIdempotencyKey("mine"))
	_, _ = c.Messages.Send(ctx, &MessageSendParams{Type: "text", Text: &TextContent{Body: "a"}, IdempotencyKey: String("body-key")})
	if f.reqs[0].Header.Get("Idempotency-Key") != "mine" || f.reqs[1].Header.Get("Idempotency-Key") != "body-key" {
		t.Fatalf("keys: %q %q", f.reqs[0].Header.Get("Idempotency-Key"), f.reqs[1].Header.Get("Idempotency-Key"))
	}
}

func TestSendRetriesWithSameKey(t *testing.T) {
	c, f, waits := newTest(t, reply(503, `{"error":{"code":"paused","message":"Paused."}}`), netFail(), reply(202, messageJSON))
	if _, err := c.Messages.Send(context.Background(), &MessageSendParams{Type: "text", Text: &TextContent{Body: "a"}}); err != nil {
		t.Fatal(err)
	}
	if len(f.reqs) != 3 {
		t.Fatalf("attempts = %d", len(f.reqs))
	}
	k := f.reqs[0].Header.Get("Idempotency-Key")
	for i, r := range f.reqs {
		if r.Header.Get("Idempotency-Key") != k || !bytes.Equal(f.bodies[i], f.bodies[0]) {
			t.Fatal("retry changed the key or the body")
		}
	}
	if len(*waits) != 2 || (*waits)[0] < 375*time.Millisecond || (*waits)[0] > 500*time.Millisecond || (*waits)[1] < 750*time.Millisecond || (*waits)[1] > time.Second {
		t.Fatalf("waits %v", *waits)
	}
}

func TestOneKeyCoversABatch(t *testing.T) {
	answer := `{"accepted":1,"refused":1,"results":[{"index":0,"ok":true,"message":` + messageJSON + `},{"index":1,"ok":false,"error":{"code":"to_missing","message":"Give to.","field":"to"}}]}`
	c, f, _ := newTest(t, reply(500, `{}`), reply(200, answer))
	in := &MessageSendBatchParams{Messages: []MessageSendParams{{Type: "text", Text: &TextContent{Body: "a"}}, {Type: "text", IdempotencyKey: String("k2")}}}
	a, err := c.Messages.SendBatch(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if a.Accepted != 1 || a.Results[0].Message.ID != "msg_1" || a.Results[1].Error.Field != "to" || a.Results[1].OK {
		t.Fatalf("answer %+v", a)
	}
	key := f.reqs[0].Header.Get("Idempotency-Key")
	if len(f.reqs) != 2 || len(key) != 36 || f.reqs[1].Header.Get("Idempotency-Key") != key || !bytes.Equal(f.bodies[0], f.bodies[1]) {
		t.Fatal("batch not retried with the same body and header key")
	}
	if want := `{"messages":[{"type":"text","text":{"body":"a"}},{"type":"text","idempotencyKey":"k2"}]}`; string(f.bodies[0]) != want {
		t.Fatalf("body %s", f.bodies[0])
	}
	// The same batch with the caller's key is the same request, so the API sends it once.
	for range 2 {
		_, _ = c.Messages.SendBatch(context.Background(), in, WithIdempotencyKey("monday"))
	}
	if f.reqs[2].Header.Get("Idempotency-Key") != "monday" || f.reqs[3].Header.Get("Idempotency-Key") != "monday" || !bytes.Equal(f.bodies[2], f.bodies[3]) {
		t.Fatal("the caller's key does not cover the batch")
	}
}

func TestNoRetryForPlainPostAndPatch(t *testing.T) {
	c, f, _ := newTest(t, reply(503, `{"error":{"code":"down","message":"Down."}}`))
	_, err := c.Contacts.Create(context.Background(), &ContactCreateParams{Phone: "+1"})
	if !IsServer(err) || len(f.reqs) != 1 || f.reqs[0].Header.Get("Idempotency-Key") != "" {
		t.Fatalf("POST retried or wrong error: %v %d", err, len(f.reqs))
	}
	_, err = c.Contacts.Update(context.Background(), "ct_1", &ContactUpdateParams{Name: String("A")})
	if !IsServer(err) || len(f.reqs) != 2 || f.reqs[1].Method != "PATCH" {
		t.Fatalf("PATCH retried: %d", len(f.reqs))
	}
	_, err = c.Contacts.Create(context.Background(), &ContactCreateParams{Phone: "+1"}, WithIdempotencyKey("k"))
	if len(f.reqs) != 3 || !IsServer(err) {
		t.Fatalf("the API reads no key here, yet the POST was retried: %d attempts", len(f.reqs)-2)
	}
}

func TestRetryAfterHonouredAndExhausted(t *testing.T) {
	c, f, waits := newTest(t, reply(429, `{"error":{"code":"rate_limited","message":"Too many requests."}}`, "Retry-After", "7"))
	_, err := c.Account.Get(context.Background())
	var e *Error
	if !errors.As(err, &e) || e.Kind != KindRateLimit || e.RetryAfter != 7*time.Second || e.Message != "Too many requests." {
		t.Fatalf("error %#v", err)
	}
	if len(f.reqs) != 3 || len(*waits) != 2 || (*waits)[0] != 7*time.Second {
		t.Fatalf("attempts %d waits %v", len(f.reqs), *waits)
	}
	c2, f2, _ := newTest(t, reply(429, `{}`))
	c2.maxRetries = 0
	_, _ = c2.Account.Get(context.Background())
	if len(f2.reqs) != 1 {
		t.Fatal("max retries 0 still retried")
	}
}

func TestNoRetryOn4xx(t *testing.T) {
	c, f, _ := newTest(t, reply(404, `{"error":{"code":"not_found","message":"This message was not found."}}`, "X-Request-Id", "req_9"))
	_, err := c.Messages.Get(context.Background(), "msg_x")
	var e *Error
	if !errors.As(err, &e) || !IsNotFound(err) || e.StatusCode != 404 || e.Code != "not_found" || e.Message != "This message was not found." || e.RequestID != "req_9" || len(f.reqs) != 1 {
		t.Fatalf("%#v attempts %d", e, len(f.reqs))
	}
	if err.Error() != "toutye: 404 not_found: This message was not found." {
		t.Fatal(err.Error())
	}
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		status int
		kind   ErrorKind
		is     func(error) bool
	}{
		{400, KindValidation, IsValidation}, {422, KindValidation, IsValidation}, {401, KindAuthentication, IsAuthentication},
		{403, KindPermission, IsPermission}, {404, KindNotFound, IsNotFound}, {409, KindConflict, IsConflict},
		{429, KindRateLimit, IsRateLimit}, {500, KindServer, IsServer}, {502, KindServer, IsServer}, {402, KindAPI, nil}, {413, KindAPI, nil},
	}
	for _, tc := range cases {
		c, _, _ := newTest(t, reply(tc.status, `{"error":{"code":"c","message":"m","field":"to"}}`))
		c.maxRetries = 0
		_, err := c.Contacts.Update(context.Background(), "x", &ContactUpdateParams{})
		var e *Error
		if !errors.As(err, &e) || e.Kind != tc.kind || e.Field != "to" || e.Code != "c" || e.StatusCode != tc.status || (tc.is != nil && !tc.is(err)) {
			t.Errorf("%d: %#v", tc.status, err)
		}
	}
	c, _, _ := newTest(t, reply(502, `<html>Bad gateway</html>`))
	c.maxRetries = 0
	_, err := c.Account.Get(context.Background())
	var e *Error
	if !errors.As(err, &e) || e.Code != "http_error" || e.Message != "HTTP 502: <html>Bad gateway</html>" {
		t.Fatalf("%#v", err)
	}
	c, f, _ := newTest(t, netFail())
	_, err = c.Account.Get(context.Background())
	if !IsConnection(err) || !errors.As(err, &e) || e.Code != "connection_error" || e.StatusCode != 0 || len(f.reqs) != 3 {
		t.Fatalf("%#v %d", err, len(f.reqs))
	}
}

func TestQueryAndPaths(t *testing.T) {
	c, f, _ := newTest(t, reply(200, `{"data":[]}`))
	ctx := context.Background()
	before := time.Date(2026, 12, 9, 12, 0, 0, 500_000_000, time.FixedZone("y", -5*3600))
	_, _ = c.Messages.List(ctx, &MessageListParams{Limit: Int(10), Before: &before, Direction: String("in"), ClientRef: String("a b")})
	_, _ = c.Pricing.Quote(ctx, &PriceQuoteParams{To: "+1", Category: "service", InServiceWindow: Bool(true)})
	_, _ = c.Contacts.Get(ctx, "ct/1")
	_, _ = c.Templates.List(ctx, nil)
	_, _ = c.Conversations.Get(ctx, "cv_1", &ConversationGetParams{Limit: Int(5)})
	got := []string{}
	for _, r := range f.reqs {
		got = append(got, r.Method+" "+r.URL.String())
	}
	want := []string{
		"GET https://api.example.test/v1/messages?before=2026-12-09T17%3A00%3A00.5Z&clientRef=a+b&direction=in&limit=10",
		"GET https://api.example.test/v1/pricing/quote?category=service&inServiceWindow=true&to=%2B1",
		"GET https://api.example.test/v1/contacts/ct%2F1",
		"GET https://api.example.test/v1/templates",
		"GET https://api.example.test/v1/conversations/cv_1?limit=5",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if f.reqs[0].Header.Get("Content-Type") != "" || len(f.bodies[0]) != 0 {
		t.Fatal("GET carried a body")
	}
}

func TestFilesUploadRawBytes(t *testing.T) {
	c, f, _ := newTest(t, reply(201, `{"id":"file_1","name":"menu.pdf","mime":"application/pdf","size":3,"scan":"clean"}`))
	file, err := c.Files.Upload(context.Background(), &FileUploadParams{Name: "menu.pdf", Content: []byte("%PD"), ContentType: "application/pdf"})
	if err != nil || file.Size != 3 {
		t.Fatal(err)
	}
	r := f.reqs[0]
	if r.URL.String() != "https://api.example.test/v1/files?name=menu.pdf" || r.Header.Get("Content-Type") != "application/pdf" || string(f.bodies[0]) != "%PD" {
		t.Fatalf("%s %s %q", r.URL, r.Header.Get("Content-Type"), f.bodies[0])
	}
}

func TestFileTypeFromName(t *testing.T) {
	c, f, _ := newTest(t, reply(201, `{}`))
	for name, want := range map[string]string{"photo.JPG": "image/jpeg", "voice.ogg": "audio/ogg", "note": "application/octet-stream"} {
		_, _ = c.Files.Upload(context.Background(), &FileUploadParams{Name: name})
		if got := f.reqs[len(f.reqs)-1].Header.Get("Content-Type"); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestNewCalls(t *testing.T) {
	c, f, _ := newTest(t, reply(200, `{"id":"x","deleted":true,"eventsNotSent":3,"erasedAt":"2026-12-09T10:00:00.000Z","phone":null}`))
	ctx := context.Background()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.FixedZone("x", 3600))
	_, _ = c.Campaigns.Cancel(ctx, "k")
	_, _ = c.Contacts.List(ctx, &ContactListParams{Erased: Bool(true)})
	_, _ = c.Contacts.Update(ctx, "c", &ContactUpdateParams{Name: String("Awa"), Fields: map[string]string{"city": "Man"}, RemoveFields: []string{"shoe"}})
	_, _ = c.Messages.Send(ctx, &MessageSendParams{Type: "text", Consent: &MarketingConsent{Note: "at the counter", At: &at}})
	d, _ := c.WebhookEndpoints.Delete(ctx, "w")
	p, _ := c.Contacts.Get(ctx, "c")
	got := []string{}
	for i, r := range f.reqs[:4] {
		got = append(got, r.Method+" "+r.URL.RequestURI()+" "+string(f.bodies[i]))
	}
	want := []string{
		"POST /v1/campaigns/k/cancel ",
		"GET /v1/contacts?erased=true ",
		`PATCH /v1/contacts/c {"name":"Awa","fields":{"city":"Man","shoe":null}}`,
		`POST /v1/messages {"type":"text","consent":{"note":"at the counter","at":"2026-12-01T08:00:00Z"}}`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(got, "\n"))
	}
	if d.EventsNotSent != 3 || p.ErasedAt == nil || p.Phone != "" {
		t.Fatalf("%+v %+v", d, p)
	}
}

func page(hasMore bool, ids ...string) func(*http.Request) (*http.Response, error) {
	items := []string{}
	for i, id := range ids {
		items = append(items, fmt.Sprintf(`{"id":%q,"createdAt":"2026-12-09T10:00:%02d.000Z"}`, id, 50-i*10-len(id)))
	}
	return reply(200, fmt.Sprintf(`{"data":[%s],"hasMore":%v}`, strings.Join(items, ","), hasMore))
}

func TestAutoPaging(t *testing.T) {
	// hasMore drives the walk; the cursor is the last item's createdAt and id.
	c, f, _ := newTest(t, page(true, "a", "b"), page(false, "c"), page(false, "never"))
	var ids []string
	for m, err := range c.Messages.ListAutoPaging(context.Background(), &MessageListParams{Limit: Int(2), Status: String("delivered")}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	if strings.Join(ids, ",") != "a,b,c" || len(f.reqs) != 2 {
		t.Fatalf("ids %v requests %d", ids, len(f.reqs))
	}
	q0, q1 := f.reqs[0].URL.Query(), f.reqs[1].URL.Query()
	if q0.Has("before") || q0.Has("beforeId") || q1.Get("before") != "2026-12-09T10:00:39Z" || q1.Get("beforeId") != "b" || q1.Get("status") != "delivered" || q1.Get("limit") != "2" {
		t.Fatalf("cursor: %s / %s", f.reqs[0].URL.RawQuery, f.reqs[1].URL.RawQuery)
	}

	// A limit above the server's most: pages shorter than the limit continue while hasMore.
	c, f, _ = newTest(t, page(true, "a", "b"), page(true, "c"), page(false, "dd"), page(false, "never"))
	n := 0
	for _, err := range c.Contacts.ListAutoPaging(context.Background(), &ContactListParams{Limit: Int(1000), Tag: String("vip")}) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 4 || len(f.reqs) != 3 || f.reqs[2].URL.Query().Get("beforeId") != "c" || f.reqs[2].URL.Query().Get("tag") != "vip" {
		t.Fatalf("walk past the server's most: %d items %d requests", n, len(f.reqs))
	}

	// Templates and campaigns are paged too; numbers and webhook endpoints are one call.
	c, f, _ = newTest(t, page(true, "a"), page(false, "b"), page(true, "a"), page(false, "b"), page(false, "n"))
	n = 0
	for range c.Templates.ListAutoPaging(context.Background(), &TemplateListParams{Status: String("approved")}) {
		n++
	}
	for range c.Campaigns.ListAutoPaging(context.Background(), nil) {
		n++
	}
	for range c.Numbers.ListAutoPaging(context.Background()) {
		n++
	}
	if n != 5 || len(f.reqs) != 5 || f.reqs[1].URL.Query().Get("beforeId") != "a" || f.reqs[1].URL.Query().Get("status") != "approved" || f.reqs[3].URL.Query().Get("beforeId") != "a" {
		t.Fatalf("templates, campaigns, numbers: %d items %d requests", n, len(f.reqs))
	}

	// Stopping early asks no more pages; an error ends the walk.
	c, f, _ = newTest(t, page(true, "a", "b"), page(false, "c"))
	for range c.Contacts.ListAutoPaging(context.Background(), nil) {
		break
	}
	if len(f.reqs) != 1 {
		t.Fatal("asked another page after break")
	}
	c, _, _ = newTest(t, reply(401, `{"error":{"code":"unauthorized","message":"No key."}}`))
	n = 0
	for _, err := range c.Conversations.ListAutoPaging(context.Background(), nil) {
		n++
		if !IsAuthentication(err) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatal("error not yielded once")
	}

	// Events page on `created`; a cursor that does not move stops.
	ev := `{"data":[{"id":"evt_1","type":"message.sent","created":"2026-12-09T10:00:00.000Z","data":{}}],"hasMore":true}`
	c, f, _ = newTest(t, reply(200, ev))
	n = 0
	for _, err := range c.Events.ListAutoPaging(context.Background(), nil) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 2 || len(f.reqs) != 2 || f.reqs[1].URL.Query().Get("before") != "2026-12-09T10:00:00Z" || f.reqs[1].URL.Query().Get("beforeId") != "evt_1" {
		t.Fatalf("events walk: %d items %d requests", n, len(f.reqs))
	}
}

func sign(secret string, ts int64, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(strconv.FormatInt(ts, 10) + "." + body))
	return "v1=" + hex.EncodeToString(m.Sum(nil))
}

func TestVerifyWebhook(t *testing.T) {
	now := time.Unix(1_765_000_000, 0)
	opts := &VerifyOptions{Now: func() time.Time { return now }}
	body := `{"id":"evt_1","type":"message.delivered","created":"2026-12-09T10:00:00.000Z","data":{"messageId":"msg_1","conversationId":null,"to":"+1","campaignId":null,"at":"2026-12-09T10:00:00.000Z"}}`
	ts := now.Unix() - 10
	h := http.Header{}
	h.Set("toutye-timestamp", strconv.FormatInt(ts, 10))
	h.Set("toutye-signature", sign("whsec_a", ts, body))

	ev, err := VerifyWebhook([]byte(body), h, "whsec_a", opts)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := ev.(*MessageDeliveredEvent)
	if !ok || d.Data.MessageID != "msg_1" || d.EventID() != "evt_1" || d.Data.ConversationID != nil || d.Data.At.IsZero() {
		t.Fatalf("%#v", ev)
	}

	// Rotation: two signatures, either secret matches.
	h.Set("Toutye-Signature", sign("whsec_old", ts, body)+", "+sign("whsec_new", ts, body))
	for _, s := range []string{"whsec_old", "whsec_new"} {
		if _, err := VerifyWebhook([]byte(body), h, s, opts); err != nil {
			t.Fatalf("rotated %s: %v", s, err)
		}
	}

	var se *SignatureError
	bad := []struct {
		name            string
		ts, sig, secret string
		body            string
	}{
		{"wrong secret", strconv.FormatInt(ts, 10), sign("whsec_a", ts, body), "whsec_b", body},
		{"changed body", strconv.FormatInt(ts, 10), sign("whsec_a", ts, body), "whsec_a", body + " "},
		{"old", strconv.FormatInt(now.Unix()-301, 10), sign("whsec_a", now.Unix()-301, body), "whsec_a", body},
		{"future", strconv.FormatInt(now.Unix()+301, 10), sign("whsec_a", now.Unix()+301, body), "whsec_a", body},
		{"no timestamp", "", sign("whsec_a", ts, body), "whsec_a", body},
		{"no signature", strconv.FormatInt(ts, 10), "", "whsec_a", body},
		{"bad timestamp", "abc", sign("whsec_a", ts, body), "whsec_a", body},
		{"other scheme", strconv.FormatInt(ts, 10), strings.Replace(sign("whsec_a", ts, body), "v1=", "v0=", 1), "whsec_a", body},
	}
	for _, b := range bad {
		_, err := VerifyWebhookSignature([]byte(b.body), b.ts, b.sig, b.secret, opts)
		if !errors.As(err, &se) || se.Code() != "invalid_signature" {
			t.Errorf("%s: %v", b.name, err)
		}
	}
	// A 300 s old delivery is still inside the tolerance; a wider tolerance accepts older.
	if _, err := VerifyWebhookSignature([]byte(body), strconv.FormatInt(now.Unix()-300, 10), sign("whsec_a", now.Unix()-300, body), "whsec_a", opts); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyWebhookSignature([]byte(body), strconv.FormatInt(now.Unix()-600, 10), sign("whsec_a", now.Unix()-600, body), "whsec_a", &VerifyOptions{Now: opts.Now, Tolerance: time.Hour}); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookEventTypes(t *testing.T) {
	now := time.Now()
	check := func(body string) WebhookEvent {
		t.Helper()
		ev, err := VerifyWebhookSignature([]byte(body), strconv.FormatInt(now.Unix(), 10), sign("s", now.Unix(), body), "s", nil)
		if err != nil {
			t.Fatal(err)
		}
		return ev
	}
	if e, ok := check(`{"id":"evt_2","type":"webhook.test","created":"2026-12-09T10:00:00.000Z","data":{"message":"hi"}}`).(*WebhookTestEvent); !ok || e.Data.Message != "hi" {
		t.Fatal("webhook.test")
	}
	if e, ok := check(`{"id":"evt_5","type":"something.new","created":"2026-12-09T10:00:00.000Z","data":{"x":1}}`).(*UnknownEvent); !ok || e.Data["x"] != float64(1) || e.EventType() != "something.new" {
		t.Fatal("unknown type not kept")
	}
	for in, want := range map[string]string{`131026`: "131026", `"not_confirmed"`: "not_confirmed"} {
		e, ok := check(`{"id":"evt_6","type":"message.failed","created":"2026-12-09T10:00:00.000Z","livemode":true,"data":{"messageId":"m","error":{"code":` + in + `,"message":"No."}}}`).(*MessageFailedEvent)
		if !ok || !e.Livemode || e.Data.Error.Code == nil || *e.Data.Error.Code != want || *e.Data.Error.Message != "No." {
			t.Fatalf("message.failed with code %s: %+v", in, e)
		}
	}
	if e, ok := check(`{"id":"evt_7","type":"contact.erased","created":"2026-12-09T10:00:00.000Z","livemode":false,"data":{"contactId":"c"}}`).(*ContactErasedEvent); !ok || e.Data.ContactID != "c" {
		t.Fatal("contact.erased")
	}
	if e, ok := check(`{"id":"evt_8","type":"contact.block_lifted","created":"2026-12-09T10:00:00.000Z","livemode":true,"data":{"contactId":"c","phone":null,"source":"console","consent":"unknown"}}`).(*ContactBlockLiftedEvent); !ok || e.Data.Consent != "unknown" {
		t.Fatal("contact.block_lifted")
	}
	if e, ok := check(`{"id":"evt_3","type":"endpoint.verification","created":"2026-12-09T10:00:00.000Z","data":{"challenge":"abc"}}`).(*EndpointVerificationEvent); !ok || e.Data.Challenge != "abc" {
		t.Fatal("verification")
	}
	if e, ok := check(`{"id":"evt_4","type":"wallet.low_balance","created":"2026-12-09T10:00:00.000Z","data":{"balanceMicros":9000000000,"thresholdMicros":1,"currency":"XOF"}}`).(*WalletLowBalanceEvent); !ok || e.Data.BalanceMicros != 9_000_000_000 {
		t.Fatal("micros")
	}
	_, err := VerifyWebhookSignature([]byte(`not json`), strconv.FormatInt(now.Unix(), 10), sign("s", now.Unix(), `not json`), "s", nil)
	var e *Error
	if !errors.As(err, &e) || e.Code != "invalid_payload" {
		t.Fatal(err)
	}
}
