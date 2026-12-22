# Toutye Go library

The official Go client for the [Toutye API](https://toutye.com): send and receive WhatsApp messages, manage contacts, templates and campaigns, and verify webhooks.

Go 1.23 or newer. Standard library only.

## Install

```sh
go get github.com/toutye/toutye-go
```

```go
import "github.com/toutye/toutye-go" // package toutye
```

## Send a text

```go
client, err := toutye.NewClient("tt_live_...") // or "" to read TOUTYE_API_KEY
if err != nil {
	log.Fatal(err)
}

msg, err := client.Messages.Send(ctx, &toutye.MessageSendParams{
	To:   toutye.String("+2250700000000"),
	Type: "text",
	Text: &toutye.TextContent{Body: "Your order is on its way."},
})
fmt.Println(msg.ID, msg.Status) // msg_... queued
```

Every send carries an `Idempotency-Key`: yours, or a new one. A retried send never goes out twice. Give your own to make a send safe across restarts:

```go
client.Messages.Send(ctx, params, toutye.WithIdempotencyKey("order-1234-shipped"))
```

`SendBatch` sends many messages in one call. The call's key covers each message by its place in the list, so the same list with the same key sends once; a message may also carry its own `IdempotencyKey`.

## Send a template

```go
templates, _ := client.Templates.List(ctx, &toutye.TemplateListParams{Status: toutye.String("approved")})

msg, err := client.Messages.Send(ctx, &toutye.MessageSendParams{
	To:   toutye.String("+2250700000000"),
	Type: "template",
	Template: &toutye.TemplateContent{
		Name:       "order_shipped",
		Language:   "fr",
		Parameters: []string{"Awa", "1234"},
	},
})
```

## Iterate a list

Lists are newest first. `List` returns one page (`Limit`, `Before`, `BeforeID`) with `HasMore`; `ListAutoPaging` walks every page while `HasMore` is true:

```go
for m, err := range client.Messages.ListAutoPaging(ctx, &toutye.MessageListParams{Direction: toutye.String("in")}) {
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(m.CreatedAt, m.From, m.Type)
}
```

Numbers and webhook endpoints are not paged: their `ListAutoPaging` makes one call. A conversation from `Conversations.Get` holds its latest messages; when its `HasMore` is true, ask for the older ones with `Messages.List` and `ConversationID`, `Before` and `BeforeID`, from the first message you have.

## Verify a webhook

Toutye signs every delivery. Read the raw body, then verify it with your endpoint's signing secret:

```go
http.HandleFunc("/toutye/webhook", func(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	event, err := toutye.VerifyWebhook(body, r.Header, os.Getenv("TOUTYE_WEBHOOK_SECRET"), nil)
	if err != nil {
		http.Error(w, "bad signature", http.StatusBadRequest)
		return
	}
	switch e := event.(type) {
	case *toutye.EndpointVerificationEvent:
		w.Write([]byte(e.Data.Challenge)) // proves the address is yours
		return
	case *toutye.MessageReceivedEvent:
		fmt.Println(e.Data.From, "wrote", e.Data.Type)
	case *toutye.MessageDeliveredEvent:
		fmt.Println(e.Data.MessageID, "delivered")
	}
	w.WriteHeader(http.StatusOK)
})
```

When you add the address or press Verify, Toutye posts `endpoint.verification`: answer 200 with its `challenge`, as above, or the address stays unverified and gets no events.

`VerifyWebhook` checks `Toutye-Signature` (HMAC-SHA256 of `<timestamp>.<body>`, one or two `v1=` values while a secret changes) in constant time, and refuses a `Toutye-Timestamp` more than 5 minutes from your clock (`&toutye.VerifyOptions{Tolerance: ...}` changes it). A failure is a `*toutye.SignatureError`. Event types this version does not know come back as `*toutye.UnknownEvent`. The same event keeps its `EventID()` when retried: skip ids you have seen. On `*toutye.ContactErasedEvent`, erase your own copy of that person too.

## Errors

Every failed call returns a `*toutye.Error`:

```go
_, err := client.Messages.Get(ctx, "msg_x")
var e *toutye.Error
if errors.As(err, &e) {
	fmt.Println(e.Kind, e.StatusCode, e.Code, e.Message, e.Field, e.RequestID)
}
if toutye.IsNotFound(err) { /* ... */ }
```

| Kind | When | Helper |
|---|---|---|
| `KindValidation` | 400, 422 | `IsValidation` |
| `KindAuthentication` | 401 | `IsAuthentication` |
| `KindPermission` | 403 | `IsPermission` |
| `KindNotFound` | 404 | `IsNotFound` |
| `KindConflict` | 409 | `IsConflict` |
| `KindRateLimit` | 429, with `RetryAfter` | `IsRateLimit` |
| `KindServer` | 5xx | `IsServer` |
| `KindConnection` | no answer | `IsConnection` |
| `KindAPI` | any other answer, like 402 (wallet empty) | |

`Message` is the API's own words; build on `Code`. Quote `RequestID` to Toutye support.

## Options

```go
client, err := toutye.NewClient("tt_test_...",
	toutye.WithTimeout(10*time.Second),        // per attempt; default 30 s
	toutye.WithMaxRetries(3),                  // default 2
	toutye.WithHTTPClient(myHTTPClient),       // default http.DefaultClient
)
```

Retries: 429 (after its `Retry-After`), 5xx and connection errors are tried again with growing waits, for GET, DELETE, `Messages.Send` and `Messages.SendBatch`. Other POSTs and PATCH are never retried.

Money is in micros (`int64`): 1,000,000 micros = 1 unit of your wallet currency.

## Examples

- `examples/send`: sends a text and waits for `delivered`.
- `examples/check`: reads the account, numbers, recent messages and a price, and shows an error.

```sh
TOUTYE_API_KEY=... TOUTYE_TO=+2250700000000 go run ./examples/send
```

## Licence

MIT
