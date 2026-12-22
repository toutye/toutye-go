package toutye

import (
	"context"
	"iter"
	"net/http"
	"net/url"
	"time"
)

// TextContent is the body of a text message.
type TextContent struct {
	Body       string `json:"body"`
	PreviewURL *bool  `json:"previewUrl,omitempty"`
}

// MediaContent is an image, video, audio, document or sticker: an uploaded FileID or a public Link.
type MediaContent struct {
	FileID   string `json:"fileId,omitempty"`
	Link     string `json:"link,omitempty"`
	Caption  string `json:"caption,omitempty"`
	Filename string `json:"filename,omitempty"` // documents only
}

// LocationContent is a place on the map.
type LocationContent struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Name      string  `json:"name,omitempty"`
	Address   string  `json:"address,omitempty"`
}

// ReactionContent is an emoji on one of the conversation's messages.
type ReactionContent struct {
	MessageID string `json:"messageId"`
	Emoji     string `json:"emoji"`
}

// TemplateContent names a template (ID, or Name with Language) and its values.
type TemplateContent struct {
	ID         string           `json:"id,omitempty"`
	Name       string           `json:"name,omitempty"`
	Language   string           `json:"language,omitempty"`
	Parameters []string         `json:"parameters,omitempty"`
	Components []map[string]any `json:"components,omitempty"`
}

// MarketingConsent states that a person agreed to marketing. Not with a test key.
type MarketingConsent struct {
	Note string     `json:"note"`         // how they agreed: where, and to what
	At   *time.Time `json:"at,omitempty"` // when they agreed; default now
}

// MessageSendParams is one message to send. Type is required, with the matching content field.
type MessageSendParams struct {
	From           *string           `json:"from,omitempty"`
	To             *string           `json:"to,omitempty"`
	ConversationID *string           `json:"conversationId,omitempty"`
	Type           string            `json:"type"`
	Text           *TextContent      `json:"text,omitempty"`
	Image          *MediaContent     `json:"image,omitempty"`
	Video          *MediaContent     `json:"video,omitempty"`
	Audio          *MediaContent     `json:"audio,omitempty"`
	Document       *MediaContent     `json:"document,omitempty"`
	Sticker        *MediaContent     `json:"sticker,omitempty"`
	Location       *LocationContent  `json:"location,omitempty"`
	Contacts       []map[string]any  `json:"contacts,omitempty"`
	Interactive    map[string]any    `json:"interactive,omitempty"`
	Reaction       *ReactionContent  `json:"reaction,omitempty"`
	Template       *TemplateContent  `json:"template,omitempty"`
	ScheduledAt    *time.Time        `json:"scheduledAt,omitempty"`
	Consent        *MarketingConsent `json:"consent,omitempty"`
	ClientRef      *string           `json:"clientRef,omitempty"`
	IdempotencyKey *string           `json:"idempotencyKey,omitempty"`
}

// inUTC is a copy with its times in UTC, as the API takes them.
func (p MessageSendParams) inUTC() MessageSendParams {
	p.ScheduledAt = utc(p.ScheduledAt)
	if p.Consent != nil {
		p.Consent = &MarketingConsent{Note: p.Consent.Note, At: utc(p.Consent.At)}
	}
	return p
}

// MessageSendBatchParams is up to the account's batch limit of messages.
type MessageSendBatchParams struct {
	Messages []MessageSendParams `json:"messages"`
}

// MessageListParams filters messages.list. All fields are optional.
type MessageListParams struct {
	Limit          *int
	Before         *time.Time // the createdAt of the last item you have
	BeforeID       *string    // with Before: the id of that item
	Status         *string
	Direction      *string // "in" or "out"
	From           *string // a number id
	ConversationID *string
	ContactID      *string
	ClientRef      *string
	Since          *time.Time
}

func (p *MessageListParams) values() url.Values {
	q := query{}
	if p != nil {
		q.integer("limit", p.Limit)
		q.time("before", p.Before)
		q.str("beforeId", p.BeforeID)
		q.str("status", p.Status)
		q.str("direction", p.Direction)
		q.str("from", p.From)
		q.str("conversationId", p.ConversationID)
		q.str("contactId", p.ContactID)
		q.str("clientRef", p.ClientRef)
		q.time("since", p.Since)
	}
	return url.Values(q)
}

// MessagesService sends and reads messages.
type MessagesService struct{ c *Client }

// Send sends one message (messages.send). It always carries an Idempotency-Key — yours
// (WithIdempotencyKey or params.IdempotencyKey) or a new one — so a retry never sends twice.
func (s *MessagesService) Send(ctx context.Context, params *MessageSendParams, opts ...RequestOption) (*Message, error) {
	rc := applyOptions(opts)
	body := params.inUTC()
	key := rc.idempotencyKey
	if key == "" && body.IdempotencyKey != nil {
		key = *body.IdempotencyKey
	}
	if key == "" {
		key = newUUID()
	}
	if body.IdempotencyKey != nil {
		body.IdempotencyKey = &key // the API reads the body's key first
	}
	out := new(Message)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/messages", body: &body, idemKey: key}, out)
}

// SendBatch sends many messages in one call (messages.sendBatch). The call's Idempotency-Key — yours
// or a new one — covers each message by its place in the list, so the same list with the same key
// sends once. A message with its own IdempotencyKey keeps it.
func (s *MessagesService) SendBatch(ctx context.Context, params *MessageSendBatchParams, opts ...RequestOption) (*BatchAnswer, error) {
	rc := applyOptions(opts)
	body := MessageSendBatchParams{Messages: make([]MessageSendParams, len(params.Messages))}
	for i, m := range params.Messages {
		body.Messages[i] = m.inUTC()
	}
	key := rc.idempotencyKey
	if key == "" {
		key = newUUID()
	}
	out := new(BatchAnswer)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/messages/batch", body: &body, idemKey: key}, out)
}

// List returns one page of messages, newest first (messages.list).
func (s *MessagesService) List(ctx context.Context, params *MessageListParams, opts ...RequestOption) (*MessageList, error) {
	out := new(MessageList)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/messages", query: params.values()}, out)
}

// ListAutoPaging walks every page of messages.list, newest first.
func (s *MessagesService) ListAutoPaging(ctx context.Context, params *MessageListParams, opts ...RequestOption) iter.Seq2[Message, error] {
	p := MessageListParams{}
	if params != nil {
		p = *params
	}
	return autoPage(func(cur pageCursor) ([]Message, bool, error) {
		p.Before, p.BeforeID = cur.before, cur.beforeID
		l, err := s.List(ctx, &p, opts...)
		if err != nil {
			return nil, false, err
		}
		return l.Data, l.HasMore, nil
	}, pageCursor{p.Before, p.BeforeID}, func(m Message) (time.Time, string) { return m.CreatedAt, m.ID })
}

// Get returns one message (messages.get).
func (s *MessagesService) Get(ctx context.Context, id string, opts ...RequestOption) (*Message, error) {
	out := new(Message)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/messages/" + pathID(id)}, out)
}

// Cancel cancels a message before it goes to WhatsApp (messages.cancel).
func (s *MessagesService) Cancel(ctx context.Context, id string, opts ...RequestOption) (*Message, error) {
	out := new(Message)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/messages/" + pathID(id) + "/cancel"}, out)
}

// Erase erases a message's content (messages.erase).
func (s *MessagesService) Erase(ctx context.Context, id string, opts ...RequestOption) (*Message, error) {
	out := new(Message)
	return out, s.c.do(ctx, request{method: http.MethodDelete, path: "/v1/messages/" + pathID(id)}, out)
}
