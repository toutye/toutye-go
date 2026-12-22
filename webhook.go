package toutye

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// DefaultWebhookTolerance is how far a delivery's timestamp may be from the clock.
const DefaultWebhookTolerance = 300 * time.Second

// VerifyOptions changes how VerifyWebhook checks a delivery. A nil *VerifyOptions uses the defaults.
type VerifyOptions struct {
	Tolerance time.Duration    // default 300 s
	Now       func() time.Time // default time.Now
}

// VerifyWebhook checks a delivery's Toutye-Timestamp and Toutye-Signature headers against the
// raw request body and your endpoint's signing secret, and returns the typed event. It fails
// with a *SignatureError when the signature does not match or the timestamp is too old.
//
//	body, _ := io.ReadAll(r.Body)
//	event, err := toutye.VerifyWebhook(body, r.Header, secret, nil)
func VerifyWebhook(payload []byte, header http.Header, secret string, opts *VerifyOptions) (WebhookEvent, error) {
	return VerifyWebhookSignature(payload, header.Get("Toutye-Timestamp"), header.Get("Toutye-Signature"), secret, opts)
}

// VerifyWebhookSignature is VerifyWebhook with the two header values given directly.
func VerifyWebhookSignature(payload []byte, timestamp, signature, secret string, opts *VerifyOptions) (WebhookEvent, error) {
	tolerance, now := DefaultWebhookTolerance, time.Now
	if opts != nil {
		if opts.Tolerance > 0 {
			tolerance = opts.Tolerance
		}
		if opts.Now != nil {
			now = opts.Now
		}
	}
	timestamp, signature = strings.TrimSpace(timestamp), strings.TrimSpace(signature)
	if timestamp == "" {
		return nil, &SignatureError{Reason: "the Toutye-Timestamp header is missing"}
	}
	if signature == "" {
		return nil, &SignatureError{Reason: "the Toutye-Signature header is missing"}
	}
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return nil, &SignatureError{Reason: "the Toutye-Timestamp header is not a whole number of seconds"}
	}
	age := now().Sub(time.Unix(ts, 0))
	if age < 0 {
		age = -age
	}
	if age > tolerance {
		return nil, &SignatureError{Reason: "the timestamp is outside the tolerance"}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	expected := []byte(hex.EncodeToString(mac.Sum(nil)))
	ok := false
	for _, part := range strings.Split(signature, ",") {
		part = strings.TrimSpace(part)
		if v, found := strings.CutPrefix(part, "v1="); found && hmac.Equal([]byte(v), expected) {
			ok = true
		}
	}
	if !ok {
		return nil, &SignatureError{Reason: "no signature matches the payload"}
	}
	return ParseWebhookEvent(payload)
}

// ParseWebhookEvent reads an event without checking its signature. Use VerifyWebhook for deliveries.
func ParseWebhookEvent(payload []byte) (WebhookEvent, error) {
	var head EventHeader
	if err := json.Unmarshal(payload, &head); err != nil {
		return nil, invalidPayload(err)
	}
	var ev WebhookEvent
	switch head.Type {
	case "message.received":
		ev = new(MessageReceivedEvent)
	case "message.sent":
		ev = new(MessageSentEvent)
	case "message.delivered":
		ev = new(MessageDeliveredEvent)
	case "message.read":
		ev = new(MessageReadEvent)
	case "message.failed":
		ev = new(MessageFailedEvent)
	case "conversation.opened":
		ev = new(ConversationOpenedEvent)
	case "conversation.closed":
		ev = new(ConversationClosedEvent)
	case "contact.opted_out":
		ev = new(ContactOptedOutEvent)
	case "contact.opted_in":
		ev = new(ContactOptedInEvent)
	case "contact.erased":
		ev = new(ContactErasedEvent)
	case "contact.block_lifted":
		ev = new(ContactBlockLiftedEvent)
	case "template.status_changed":
		ev = new(TemplateStatusChangedEvent)
	case "campaign.finished":
		ev = new(CampaignFinishedEvent)
	case "number.status_changed":
		ev = new(NumberStatusChangedEvent)
	case "number.quality_changed":
		ev = new(NumberQualityChangedEvent)
	case "wallet.low_balance":
		ev = new(WalletLowBalanceEvent)
	case "wallet.top_up_received":
		ev = new(WalletTopUpReceivedEvent)
	case "endpoint.verification":
		ev = new(EndpointVerificationEvent)
	case "webhook.test":
		ev = new(WebhookTestEvent)
	default:
		ev = new(UnknownEvent)
	}
	if err := json.Unmarshal(payload, ev); err != nil {
		return nil, invalidPayload(err)
	}
	return ev, nil
}

func invalidPayload(err error) error {
	return &Error{Kind: KindAPI, Code: "invalid_payload", Message: "The webhook payload could not be read: " + err.Error(), Err: err}
}

// WebhookEvent is one of the *Event types below; switch on its concrete type.
type WebhookEvent interface {
	EventID() string
	EventType() string
	EventCreated() time.Time
}

// EventHeader is what every event carries. The same event keeps its ID across retries.
type EventHeader struct {
	ID       string    `json:"id"`
	Type     string    `json:"type"`
	Created  time.Time `json:"created"`
	Livemode bool      `json:"livemode"` // false for the free trial or a test
}

func (h EventHeader) EventID() string         { return h.ID }
func (h EventHeader) EventType() string       { return h.Type }
func (h EventHeader) EventCreated() time.Time { return h.Created }

// UnknownEvent is an event type this version does not know; Data is left as read.
type UnknownEvent struct {
	EventHeader
	Data map[string]any `json:"data"`
}

// MessageReceivedData is a message a contact sent you.
type MessageReceivedData struct {
	MessageID      string         `json:"messageId"`
	ConversationID string         `json:"conversationId"`
	NumberID       string         `json:"numberId"` // your number that got it
	From           string         `json:"from"`     // empty when the person shares no phone
	Name           *string        `json:"name"`
	UserID         *string        `json:"userId"`
	Username       *string        `json:"username"`
	Type           string         `json:"type"`
	Content        map[string]any `json:"content"`
	At             time.Time      `json:"at"`
}

// MessageSentData is a message that reached WhatsApp.
type MessageSentData struct {
	MessageID      string    `json:"messageId"`
	ConversationID *string   `json:"conversationId"`
	To             *string   `json:"to"`
	CampaignID     *string   `json:"campaignId"`
	NumberID       string    `json:"numberId"`
	ClientRef      *string   `json:"clientRef"`
	At             time.Time `json:"at"`
}

// MessageDeliveredData is a message delivered to the phone.
type MessageDeliveredData MessageSentData

// MessageReadData is a message the person read.
type MessageReadData MessageSentData

// MessageFailedError says why a message failed.
type MessageFailedError struct {
	Code    *string `json:"code"`
	Message *string `json:"message"`
}

// UnmarshalJSON reads a code sent as text or as a number.
func (e *MessageFailedError) UnmarshalJSON(b []byte) error {
	var raw struct {
		Code    json.RawMessage `json:"code"`
		Message *string         `json:"message"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*e = MessageFailedError{Message: raw.Message}
	if len(raw.Code) == 0 || string(raw.Code) == "null" {
		return nil
	}
	code := string(raw.Code)
	if raw.Code[0] == '"' {
		if err := json.Unmarshal(raw.Code, &code); err != nil {
			return err
		}
	}
	e.Code = &code
	return nil
}

// MessageFailedData is a message that failed.
type MessageFailedData struct {
	MessageID      string             `json:"messageId"`
	ConversationID *string            `json:"conversationId"`
	To             *string            `json:"to"`
	CampaignID     *string            `json:"campaignId"`
	NumberID       string             `json:"numberId"`
	ClientRef      *string            `json:"clientRef"`
	At             time.Time          `json:"at"`
	Error          MessageFailedError `json:"error"`
}

// ConversationOpenedData is a conversation opened again.
type ConversationOpenedData struct {
	ConversationID string  `json:"conversationId"`
	ContactID      string  `json:"contactId"`
	NumberID       string  `json:"numberId"`
	By             *string `json:"by"`
}

// ConversationClosedData is a conversation closed.
type ConversationClosedData struct {
	ConversationID string  `json:"conversationId"`
	ContactID      string  `json:"contactId"`
	NumberID       string  `json:"numberId"`
	By             *string `json:"by"`
}

// ContactOptedOutData is a contact who stopped marketing.
type ContactOptedOutData struct {
	ContactID           string   `json:"contactId"`
	Phone               string   `json:"phone"` // empty when the person shares no phone
	Source              string   `json:"source"`
	CancelledMessageIDs []string `json:"cancelledMessageIds,omitempty"`
	LinkID              *string  `json:"linkId,omitempty"`
}

// ContactOptedInData is a contact who accepted marketing.
type ContactOptedInData ContactOptedOutData

// ContactErasedData is a person whose data was erased. Erase your own copy too.
type ContactErasedData struct {
	ContactID string `json:"contactId"`
}

// ContactBlockLiftedData is a contact whose "Do not message" your team lifted.
type ContactBlockLiftedData struct {
	ContactID string `json:"contactId"`
	Phone     string `json:"phone"` // empty when the person shares no phone
	Source    string `json:"source"`
	Consent   string `json:"consent"` // granted, or unknown: they must agree again before marketing
}

// TemplateStatusChangedData is a template Meta reviewed or changed.
type TemplateStatusChangedData struct {
	TemplateID     string  `json:"templateId"`
	Name           string  `json:"name"`
	Language       string  `json:"language"`
	Status         string  `json:"status"`
	PreviousStatus string  `json:"previousStatus"`
	Category       string  `json:"category"`
	Quality        *string `json:"quality"`
	Reason         *string `json:"reason"`
}

// CampaignFinishedData is a campaign that finished.
type CampaignFinishedData struct {
	CampaignID string             `json:"campaignId"`
	Name       string             `json:"name"`
	Totals     map[string]float64 `json:"totals"`
	CostMicros int64              `json:"costMicros"`
}

// NumberStatusChangedData is a number whose status changed.
type NumberStatusChangedData struct {
	NumberID string  `json:"numberId"`
	Phone    string  `json:"phone"`
	Status   string  `json:"status"`
	Event    *string `json:"event,omitempty"`
	Name     *string `json:"name,omitempty"`
}

// NumberQualityChangedData is a number whose quality rating or limit changed.
type NumberQualityChangedData struct {
	NumberID       string  `json:"numberId"`
	Phone          string  `json:"phone"`
	Quality        *string `json:"quality"`
	Previous       *string `json:"previous,omitempty"`
	MessagingLimit *string `json:"messagingLimit"`
	Event          *string `json:"event,omitempty"`
}

// WalletLowBalanceData is a wallet under its alert threshold.
type WalletLowBalanceData struct {
	BalanceMicros   int64  `json:"balanceMicros"`
	ThresholdMicros int64  `json:"thresholdMicros"`
	Currency        string `json:"currency"`
}

// WalletTopUpReceivedData is money added to the wallet.
type WalletTopUpReceivedData struct {
	PaymentID    string `json:"paymentId"`
	AmountMicros int64  `json:"amountMicros"`
	Currency     string `json:"currency"`
	Automatic    bool   `json:"automatic"`
}

// EndpointVerificationData is the challenge sent to a new endpoint.
type EndpointVerificationData struct {
	Challenge string `json:"challenge"`
}

// MessageReceivedEvent is "message.received".
type MessageReceivedEvent struct {
	EventHeader
	Data MessageReceivedData `json:"data"`
}

// MessageSentEvent is "message.sent".
type MessageSentEvent struct {
	EventHeader
	Data MessageSentData `json:"data"`
}

// MessageDeliveredEvent is "message.delivered".
type MessageDeliveredEvent struct {
	EventHeader
	Data MessageDeliveredData `json:"data"`
}

// MessageReadEvent is "message.read".
type MessageReadEvent struct {
	EventHeader
	Data MessageReadData `json:"data"`
}

// MessageFailedEvent is "message.failed".
type MessageFailedEvent struct {
	EventHeader
	Data MessageFailedData `json:"data"`
}

// ConversationOpenedEvent is "conversation.opened".
type ConversationOpenedEvent struct {
	EventHeader
	Data ConversationOpenedData `json:"data"`
}

// ConversationClosedEvent is "conversation.closed".
type ConversationClosedEvent struct {
	EventHeader
	Data ConversationClosedData `json:"data"`
}

// ContactOptedOutEvent is "contact.opted_out".
type ContactOptedOutEvent struct {
	EventHeader
	Data ContactOptedOutData `json:"data"`
}

// ContactOptedInEvent is "contact.opted_in".
type ContactOptedInEvent struct {
	EventHeader
	Data ContactOptedInData `json:"data"`
}

// ContactErasedEvent is "contact.erased".
type ContactErasedEvent struct {
	EventHeader
	Data ContactErasedData `json:"data"`
}

// ContactBlockLiftedEvent is "contact.block_lifted".
type ContactBlockLiftedEvent struct {
	EventHeader
	Data ContactBlockLiftedData `json:"data"`
}

// TemplateStatusChangedEvent is "template.status_changed".
type TemplateStatusChangedEvent struct {
	EventHeader
	Data TemplateStatusChangedData `json:"data"`
}

// CampaignFinishedEvent is "campaign.finished".
type CampaignFinishedEvent struct {
	EventHeader
	Data CampaignFinishedData `json:"data"`
}

// NumberStatusChangedEvent is "number.status_changed".
type NumberStatusChangedEvent struct {
	EventHeader
	Data NumberStatusChangedData `json:"data"`
}

// NumberQualityChangedEvent is "number.quality_changed".
type NumberQualityChangedEvent struct {
	EventHeader
	Data NumberQualityChangedData `json:"data"`
}

// WalletLowBalanceEvent is "wallet.low_balance".
type WalletLowBalanceEvent struct {
	EventHeader
	Data WalletLowBalanceData `json:"data"`
}

// WalletTopUpReceivedEvent is "wallet.top_up_received".
type WalletTopUpReceivedEvent struct {
	EventHeader
	Data WalletTopUpReceivedData `json:"data"`
}

// EndpointVerificationEvent is "endpoint.verification", sent when an endpoint is created or verified.
type EndpointVerificationEvent struct {
	EventHeader
	Data EndpointVerificationData `json:"data"`
}

// WebhookTestData is a test sent from the Toutye app; nothing happened.
type WebhookTestData struct {
	Message string `json:"message"`
}

// WebhookTestEvent is "webhook.test", sent from the Toutye app to try an endpoint.
type WebhookTestEvent struct {
	EventHeader
	Data WebhookTestData `json:"data"`
}
