package toutye

import "time"

// Pointer fields are null or absent in some answers.

// Message is one WhatsApp message, sent or received.
type Message struct {
	ID             string         `json:"id"`
	ConversationID *string        `json:"conversationId"`
	ContactID      *string        `json:"contactId"`
	From           string         `json:"from"`
	To             *string        `json:"to"`
	Direction      string         `json:"direction"`
	Type           string         `json:"type"`
	Content        map[string]any `json:"content"`
	Status         string         `json:"status"`
	Error          *MessageError  `json:"error"`
	Category       *string        `json:"category"`
	PriceMicros    *int64         `json:"priceMicros"`
	Source         string         `json:"source"`
	ClientRef      *string        `json:"clientRef"`
	ScheduledAt    *time.Time     `json:"scheduledAt"`
	SentAt         *time.Time     `json:"sentAt"`
	DeliveredAt    *time.Time     `json:"deliveredAt"`
	ReadAt         *time.Time     `json:"readAt"`
	FailedAt       *time.Time     `json:"failedAt"`
	ErasedAt       *time.Time     `json:"erasedAt"`
	CreatedAt      time.Time      `json:"createdAt"`
}

// MessageError says why a message failed.
type MessageError struct {
	Code    string  `json:"code"`
	Message *string `json:"message"`
}

// MessageList is one page of messages, newest first.
type MessageList struct {
	Data    []Message `json:"data"`
	HasMore bool      `json:"hasMore"` // true when an older page follows
}

// BatchError is why one message of a batch was refused.
type BatchError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

// BatchResult is the outcome of one message of a batch: Message when OK, else Error.
type BatchResult struct {
	Index   int         `json:"index"`
	OK      bool        `json:"ok"`
	Message *Message    `json:"message,omitempty"`
	Error   *BatchError `json:"error,omitempty"`
}

// BatchAnswer is the answer to messages.sendBatch.
type BatchAnswer struct {
	Accepted int           `json:"accepted"`
	Refused  int           `json:"refused"`
	Results  []BatchResult `json:"results"`
}

// Contact is a person you message.
type Contact struct {
	ID         string            `json:"id"`
	Phone      string            `json:"phone"`    // empty when they share no phone, or were erased
	Username   *string           `json:"username"` // their WhatsApp username, without @
	Name       *string           `json:"name"`
	Email      *string           `json:"email"`
	Language   *string           `json:"language"`
	Country    *string           `json:"country"`
	Fields     map[string]string `json:"fields"`
	Tags       []string          `json:"tags"`
	Consent    string            `json:"consent"`
	OptedOut   bool              `json:"optedOut"`
	Restricted bool              `json:"restricted"`
	LastSeenAt *time.Time        `json:"lastSeenAt"`
	ErasedAt   *time.Time        `json:"erasedAt"` // when their data was erased, on their request
	CreatedAt  time.Time         `json:"createdAt"`
	UpdatedAt  time.Time         `json:"updatedAt"`
}

// ContactList is one page of contacts, newest first.
type ContactList struct {
	Data    []Contact `json:"data"`
	HasMore bool      `json:"hasMore"` // true when an older page follows
}

// ContactErase is the answer to contacts.delete: the erase is requested.
type ContactErase struct {
	ID        string `json:"id"`
	Erase     string `json:"erase"`
	RequestID string `json:"requestId"`
}

// ConversationContact is the person in a conversation.
type ConversationContact struct {
	Phone    string  `json:"phone"`    // empty when they share no phone, or were erased
	Username *string `json:"username"` // their WhatsApp username, without @
	Name     *string `json:"name"`
}

// Conversation is a thread between one of your numbers and a contact.
type Conversation struct {
	ID            string              `json:"id"`
	NumberID      string              `json:"numberId"`
	ContactID     string              `json:"contactId"`
	Contact       ConversationContact `json:"contact"`
	Status        string              `json:"status"`
	Handler       string              `json:"handler"`
	AssigneeID    *string             `json:"assigneeId"`
	TeamID        *string             `json:"teamId"`
	Priority      string              `json:"priority"`
	Tags          []string            `json:"tags"`
	LastInboundAt *time.Time          `json:"lastInboundAt"`
	LastMessageAt *time.Time          `json:"lastMessageAt"`
	ClosedAt      *time.Time          `json:"closedAt"`
	CreatedAt     time.Time           `json:"createdAt"`
}

// ConversationList is one page of conversations, newest first.
type ConversationList struct {
	Data    []Conversation `json:"data"`
	HasMore bool           `json:"hasMore"` // true when an older page follows
}

// ConversationWithMessages is a conversation with its latest messages.
type ConversationWithMessages struct {
	Conversation
	Messages []Message `json:"messages"`
	HasMore  bool      `json:"hasMore"` // true when there are older ones: read them with Messages.List
}

// Template is a WhatsApp message template.
type Template struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Language       string           `json:"language"`
	Category       string           `json:"category"`
	Components     []map[string]any `json:"components"`
	Status         string           `json:"status"`
	RejectedReason *string          `json:"rejectedReason"`
	Quality        *string          `json:"quality"`
	CreatedAt      time.Time        `json:"createdAt"`
	UpdatedAt      time.Time        `json:"updatedAt"`
}

// TemplateList is one page of templates, newest first.
type TemplateList struct {
	Data    []Template `json:"data"`
	HasMore bool       `json:"hasMore"` // true when an older page follows
}

// Deleted is the answer to a delete.
type Deleted struct {
	ID            string `json:"id"`
	Deleted       bool   `json:"deleted"`
	EventsNotSent int    `json:"eventsNotSent,omitempty"` // webhook endpoints only: waiting events it will not get
}

// CampaignVersion is one version of a campaign's message.
type CampaignVersion struct {
	Key        string            `json:"key"`
	TemplateID string            `json:"templateId"`
	Variables  map[string]string `json:"variables"`
	Share      float64           `json:"share"`
}

// CampaignAudience is who a campaign goes to.
type CampaignAudience struct {
	GroupIDs   []string `json:"groupIds,omitempty"`
	ContactIDs []string `json:"contactIds,omitempty"`
	ImportID   string   `json:"importId,omitempty"`
}

// Campaign is a template sent to many contacts.
type Campaign struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	NumberID      string             `json:"numberId"`
	Versions      []CampaignVersion  `json:"versions"`
	Audience      CampaignAudience   `json:"audience"`
	Status        string             `json:"status"`
	StopReason    *string            `json:"stopReason"` // why it paused by itself, like wallet_empty
	ScheduledAt   *time.Time         `json:"scheduledAt"`
	RatePerMinute *int               `json:"ratePerMinute"`
	Totals        map[string]float64 `json:"totals"`
	CostMicros    int64              `json:"costMicros"`
	StartedAt     *time.Time         `json:"startedAt"`
	EndedAt       *time.Time         `json:"endedAt"`
	CreatedAt     time.Time          `json:"createdAt"`
}

// CampaignList is one page of campaigns, newest first.
type CampaignList struct {
	Data    []Campaign `json:"data"`
	HasMore bool       `json:"hasMore"` // true when an older page follows
}

// File is an uploaded file.
type File struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	Size int64  `json:"size"`
	Scan string `json:"scan"`
}

// Account is the business the key belongs to.
type Account struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Country   string    `json:"country"`
	Offer     string    `json:"offer"`
	Status    string    `json:"status"`
	Language  string    `json:"language"`
	Timezone  string    `json:"timezone"`
	Currency  string    `json:"currency"`
	KeyMode   string    `json:"keyMode"`
	CreatedAt time.Time `json:"createdAt"`
}

// Balance is the wallet's money, in micros and in words.
type Balance struct {
	Currency        string `json:"currency"`
	AvailableMicros int64  `json:"availableMicros"`
	HeldMicros      int64  `json:"heldMicros"`
	Available       string `json:"available"`
}

// Number is one of your WhatsApp numbers.
type Number struct {
	ID              string  `json:"id"`
	Phone           string  `json:"phone"`
	DisplayName     *string `json:"displayName"`
	Kind            string  `json:"kind"`
	Status          string  `json:"status"`
	QualityRating   *string `json:"qualityRating"`
	MessagingLimit  *string `json:"messagingLimit"`
	NewPeoplePerDay *int    `json:"newPeoplePerDay"` // people you may write to first in 24 hours; nil without a limit
	NewPeopleLeft   *int    `json:"newPeopleLeft"`   // how many of them are left now; nil without a limit
	LimitKnown      bool    `json:"limitKnown"`      // false while Meta has not said the limit
	Paused          bool    `json:"paused"`
}

// NumberList is the account's numbers.
type NumberList struct {
	Data []Number `json:"data"`
}

// Wallet is the account's money, in micros.
type Wallet struct {
	Currency        string `json:"currency"`
	AvailableMicros int64  `json:"availableMicros"`
	HeldMicros      int64  `json:"heldMicros"`
}

// PriceQuote is the price of one message.
type PriceQuote struct {
	Currency    string  `json:"currency"`
	Country     *string `json:"country"`
	Market      *string `json:"market"`
	Category    string  `json:"category"`
	Free        bool    `json:"free"`
	PriceMicros int64   `json:"priceMicros"`
}

// WebhookEndpoint is an address that receives events.
type WebhookEndpoint struct {
	ID                 string     `json:"id"`
	AccountID          string     `json:"accountId"`
	URL                string     `json:"url"`
	Mode               string     `json:"mode"` // live: events of your real numbers; test: those of the free trial
	Events             []string   `json:"events"`
	Status             string     `json:"status"`
	PreviousValidUntil *time.Time `json:"previousValidUntil"`
	FailingSince       *time.Time `json:"failingSince"`
	CreatedAt          time.Time  `json:"createdAt"`
}

// WebhookEndpointCreated is a new endpoint with its signing secret, shown once.
type WebhookEndpointCreated struct {
	WebhookEndpoint
	Secret   string `json:"secret"`
	Verified bool   `json:"verified"`
	Problem  string `json:"problem,omitempty"`
}

// WebhookEndpointList is the account's webhook endpoints.
type WebhookEndpointList struct {
	Data []WebhookEndpoint `json:"data"`
}

// Event is one event as listed by events.list.
type Event struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Created  time.Time      `json:"created"`
	Livemode bool           `json:"livemode"` // false for the free trial or a test
	Data     map[string]any `json:"data"`
}

// EventList is one page of events, newest first.
type EventList struct {
	Data    []Event `json:"data"`
	HasMore bool    `json:"hasMore"` // true when an older page follows
}
