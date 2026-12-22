package toutye

import (
	"context"
	"encoding/json"
	"iter"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// ---------------------------------------------------------------- contacts

// ContactCreateParams is a new contact. Phone is required.
type ContactCreateParams struct {
	Phone    string            `json:"phone"`
	Name     *string           `json:"name,omitempty"`
	Email    *string           `json:"email,omitempty"`
	Language *string           `json:"language,omitempty"`
	Fields   map[string]string `json:"fields,omitempty"`
	Tags     []string          `json:"tags,omitempty"`
}

// ContactUpdateParams changes a contact. Only what is set is changed; in Fields, only the names given.
type ContactUpdateParams struct {
	Name         *string           `json:"name,omitempty"`
	Email        *string           `json:"email,omitempty"`
	Language     *string           `json:"language,omitempty"`
	Fields       map[string]string `json:"fields,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	RemoveFields []string          `json:"-"` // names of your own fields to remove
}

// MarshalJSON writes the fields to remove as null, as the API takes them.
func (p ContactUpdateParams) MarshalJSON() ([]byte, error) {
	type plain ContactUpdateParams
	if len(p.RemoveFields) == 0 {
		return json.Marshal(plain(p))
	}
	fields := map[string]*string{}
	for k, v := range p.Fields {
		fields[k] = &v
	}
	for _, k := range p.RemoveFields {
		fields[k] = nil
	}
	return json.Marshal(struct {
		plain
		Fields map[string]*string `json:"fields"`
	}{plain(p), fields})
}

// ContactListParams filters contacts.list.
type ContactListParams struct {
	Limit    *int
	Before   *time.Time // the createdAt of the last item you have
	BeforeID *string    // with Before: the id of that item
	Search   *string
	Tag      *string
	Phone    *string
	Erased   *bool // true: only the people whose data was erased
}

func (p *ContactListParams) values() url.Values {
	q := query{}
	if p != nil {
		q.integer("limit", p.Limit)
		q.time("before", p.Before)
		q.str("beforeId", p.BeforeID)
		q.str("search", p.Search)
		q.str("tag", p.Tag)
		q.str("phone", p.Phone)
		q.boolean("erased", p.Erased)
	}
	return url.Values(q)
}

// ContactConsentParams records marketing consent or an opt-out.
type ContactConsentParams struct {
	Consent  *string        `json:"consent,omitempty"` // "granted" or "withdrawn"
	OptedOut *bool          `json:"optedOut,omitempty"`
	Proof    map[string]any `json:"proof,omitempty"`
}

// ContactsService manages contacts.
type ContactsService struct{ c *Client }

// Create adds a contact (contacts.create).
func (s *ContactsService) Create(ctx context.Context, params *ContactCreateParams, opts ...RequestOption) (*Contact, error) {
	out := new(Contact)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/contacts", body: params}, out)
}

// List returns one page of contacts, newest first (contacts.list).
func (s *ContactsService) List(ctx context.Context, params *ContactListParams, opts ...RequestOption) (*ContactList, error) {
	out := new(ContactList)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/contacts", query: params.values()}, out)
}

// ListAutoPaging walks every page of contacts.list.
func (s *ContactsService) ListAutoPaging(ctx context.Context, params *ContactListParams, opts ...RequestOption) iter.Seq2[Contact, error] {
	p := ContactListParams{}
	if params != nil {
		p = *params
	}
	return autoPage(func(cur pageCursor) ([]Contact, bool, error) {
		p.Before, p.BeforeID = cur.before, cur.beforeID
		l, err := s.List(ctx, &p, opts...)
		if err != nil {
			return nil, false, err
		}
		return l.Data, l.HasMore, nil
	}, pageCursor{p.Before, p.BeforeID}, func(c Contact) (time.Time, string) { return c.CreatedAt, c.ID })
}

// Get returns one contact (contacts.get).
func (s *ContactsService) Get(ctx context.Context, id string, opts ...RequestOption) (*Contact, error) {
	out := new(Contact)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/contacts/" + pathID(id)}, out)
}

// Update changes a contact (contacts.update).
func (s *ContactsService) Update(ctx context.Context, id string, params *ContactUpdateParams, opts ...RequestOption) (*Contact, error) {
	out := new(Contact)
	return out, s.c.do(ctx, request{method: http.MethodPatch, path: "/v1/contacts/" + pathID(id), body: params}, out)
}

// Delete asks for the person's data to be erased (contacts.delete). It is done within minutes: the
// event contact.erased says when.
func (s *ContactsService) Delete(ctx context.Context, id string, opts ...RequestOption) (*ContactErase, error) {
	out := new(ContactErase)
	return out, s.c.do(ctx, request{method: http.MethodDelete, path: "/v1/contacts/" + pathID(id)}, out)
}

// SetConsent records consent or an opt-out (contacts.setConsent).
func (s *ContactsService) SetConsent(ctx context.Context, id string, params *ContactConsentParams, opts ...RequestOption) (*Contact, error) {
	out := new(Contact)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/contacts/" + pathID(id) + "/consent", body: params}, out)
}

// ---------------------------------------------------------------- conversations

// ConversationListParams filters conversations.list.
type ConversationListParams struct {
	Limit     *int
	Before    *time.Time // the createdAt of the last item you have
	BeforeID  *string    // with Before: the id of that item
	Status    *string    // open, snoozed or closed
	NumberID  *string
	ContactID *string
	Handler   *string // human, assistant or bot
}

func (p *ConversationListParams) values() url.Values {
	q := query{}
	if p != nil {
		q.integer("limit", p.Limit)
		q.time("before", p.Before)
		q.str("beforeId", p.BeforeID)
		q.str("status", p.Status)
		q.str("numberId", p.NumberID)
		q.str("contactId", p.ContactID)
		q.str("handler", p.Handler)
	}
	return url.Values(q)
}

// ConversationGetParams says how many messages come with the conversation.
type ConversationGetParams struct {
	Limit *int
}

// ConversationHandoverParams hands a conversation to your team.
type ConversationHandoverParams struct {
	Reason *string `json:"reason,omitempty"`
}

// ConversationsService reads and manages conversations.
type ConversationsService struct{ c *Client }

// List returns one page of conversations, newest first (conversations.list).
func (s *ConversationsService) List(ctx context.Context, params *ConversationListParams, opts ...RequestOption) (*ConversationList, error) {
	out := new(ConversationList)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/conversations", query: params.values()}, out)
}

// ListAutoPaging walks every page of conversations.list.
func (s *ConversationsService) ListAutoPaging(ctx context.Context, params *ConversationListParams, opts ...RequestOption) iter.Seq2[Conversation, error] {
	p := ConversationListParams{}
	if params != nil {
		p = *params
	}
	return autoPage(func(cur pageCursor) ([]Conversation, bool, error) {
		p.Before, p.BeforeID = cur.before, cur.beforeID
		l, err := s.List(ctx, &p, opts...)
		if err != nil {
			return nil, false, err
		}
		return l.Data, l.HasMore, nil
	}, pageCursor{p.Before, p.BeforeID}, func(c Conversation) (time.Time, string) { return c.CreatedAt, c.ID })
}

// Get returns a conversation with its latest messages (conversations.get). params may be nil.
func (s *ConversationsService) Get(ctx context.Context, id string, params *ConversationGetParams, opts ...RequestOption) (*ConversationWithMessages, error) {
	q := query{}
	if params != nil {
		q.integer("limit", params.Limit)
	}
	out := new(ConversationWithMessages)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/conversations/" + pathID(id), query: url.Values(q)}, out)
}

// Close closes a conversation (conversations.close).
func (s *ConversationsService) Close(ctx context.Context, id string, opts ...RequestOption) (*Conversation, error) {
	out := new(Conversation)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/conversations/" + pathID(id) + "/close"}, out)
}

// Handover hands a conversation to your team (conversations.handover). params may be nil.
func (s *ConversationsService) Handover(ctx context.Context, id string, params *ConversationHandoverParams, opts ...RequestOption) (*Conversation, error) {
	if params == nil {
		params = &ConversationHandoverParams{}
	}
	out := new(Conversation)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/conversations/" + pathID(id) + "/handover", body: params}, out)
}

// ---------------------------------------------------------------- templates

// TemplateCreateParams is a new template, sent to Meta for review.
type TemplateCreateParams struct {
	NumberID   string           `json:"numberId"`
	Name       string           `json:"name"`
	Language   string           `json:"language"`
	Category   string           `json:"category"` // marketing, utility or authentication
	Components []map[string]any `json:"components"`
}

// TemplateListParams filters templates.list.
type TemplateListParams struct {
	Limit    *int
	Before   *time.Time // the createdAt of the last item you have
	BeforeID *string    // with Before: the id of that item
	Status   *string
	Language *string
	Name     *string
}

func (p *TemplateListParams) values() url.Values {
	q := query{}
	if p != nil {
		q.integer("limit", p.Limit)
		q.time("before", p.Before)
		q.str("beforeId", p.BeforeID)
		q.str("status", p.Status)
		q.str("language", p.Language)
		q.str("name", p.Name)
	}
	return url.Values(q)
}

// TemplatesService manages templates.
type TemplatesService struct{ c *Client }

// Create adds a template (templates.create).
func (s *TemplatesService) Create(ctx context.Context, params *TemplateCreateParams, opts ...RequestOption) (*Template, error) {
	out := new(Template)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/templates", body: params}, out)
}

// List returns one page of templates, newest first (templates.list). params may be nil.
func (s *TemplatesService) List(ctx context.Context, params *TemplateListParams, opts ...RequestOption) (*TemplateList, error) {
	out := new(TemplateList)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/templates", query: params.values()}, out)
}

// ListAutoPaging walks every page of templates.list.
func (s *TemplatesService) ListAutoPaging(ctx context.Context, params *TemplateListParams, opts ...RequestOption) iter.Seq2[Template, error] {
	p := TemplateListParams{}
	if params != nil {
		p = *params
	}
	return autoPage(func(cur pageCursor) ([]Template, bool, error) {
		p.Before, p.BeforeID = cur.before, cur.beforeID
		l, err := s.List(ctx, &p, opts...)
		if err != nil {
			return nil, false, err
		}
		return l.Data, l.HasMore, nil
	}, pageCursor{p.Before, p.BeforeID}, func(t Template) (time.Time, string) { return t.CreatedAt, t.ID })
}

// Get returns one template (templates.get).
func (s *TemplatesService) Get(ctx context.Context, id string, opts ...RequestOption) (*Template, error) {
	out := new(Template)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/templates/" + pathID(id)}, out)
}

// Delete removes a template (templates.delete).
func (s *TemplatesService) Delete(ctx context.Context, id string, opts ...RequestOption) (*Deleted, error) {
	out := new(Deleted)
	return out, s.c.do(ctx, request{method: http.MethodDelete, path: "/v1/templates/" + pathID(id)}, out)
}

// ---------------------------------------------------------------- campaigns

// CampaignAudienceParams is who a new campaign goes to.
type CampaignAudienceParams struct {
	GroupIDs   []string `json:"groupIds,omitempty"`
	ContactIDs []string `json:"contactIds,omitempty"`
}

// CampaignCreateParams is a new campaign.
type CampaignCreateParams struct {
	Name          string                 `json:"name"`
	NumberID      string                 `json:"numberId"`
	TemplateID    string                 `json:"templateId"`
	Variables     map[string]string      `json:"variables,omitempty"`
	Audience      CampaignAudienceParams `json:"audience"`
	ScheduledAt   *time.Time             `json:"scheduledAt,omitempty"`
	RatePerMinute *int                   `json:"ratePerMinute,omitempty"`
}

// CampaignListParams filters campaigns.list.
type CampaignListParams struct {
	Limit    *int
	Before   *time.Time // the createdAt of the last item you have
	BeforeID *string    // with Before: the id of that item
	Status   *string
}

func (p *CampaignListParams) values() url.Values {
	q := query{}
	if p != nil {
		q.integer("limit", p.Limit)
		q.time("before", p.Before)
		q.str("beforeId", p.BeforeID)
		q.str("status", p.Status)
	}
	return url.Values(q)
}

// CampaignsService manages campaigns.
type CampaignsService struct{ c *Client }

// Create adds a campaign (campaigns.create).
func (s *CampaignsService) Create(ctx context.Context, params *CampaignCreateParams, opts ...RequestOption) (*Campaign, error) {
	body := *params
	body.ScheduledAt = utc(body.ScheduledAt)
	out := new(Campaign)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/campaigns", body: &body}, out)
}

// List returns one page of campaigns, newest first (campaigns.list). params may be nil.
func (s *CampaignsService) List(ctx context.Context, params *CampaignListParams, opts ...RequestOption) (*CampaignList, error) {
	out := new(CampaignList)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/campaigns", query: params.values()}, out)
}

// ListAutoPaging walks every page of campaigns.list.
func (s *CampaignsService) ListAutoPaging(ctx context.Context, params *CampaignListParams, opts ...RequestOption) iter.Seq2[Campaign, error] {
	p := CampaignListParams{}
	if params != nil {
		p = *params
	}
	return autoPage(func(cur pageCursor) ([]Campaign, bool, error) {
		p.Before, p.BeforeID = cur.before, cur.beforeID
		l, err := s.List(ctx, &p, opts...)
		if err != nil {
			return nil, false, err
		}
		return l.Data, l.HasMore, nil
	}, pageCursor{p.Before, p.BeforeID}, func(c Campaign) (time.Time, string) { return c.CreatedAt, c.ID })
}

// Get returns one campaign (campaigns.get).
func (s *CampaignsService) Get(ctx context.Context, id string, opts ...RequestOption) (*Campaign, error) {
	out := new(Campaign)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/campaigns/" + pathID(id)}, out)
}

// Launch starts a campaign (campaigns.launch).
func (s *CampaignsService) Launch(ctx context.Context, id string, opts ...RequestOption) (*Campaign, error) {
	out := new(Campaign)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/campaigns/" + pathID(id) + "/launch"}, out)
}

// Pause pauses a campaign (campaigns.pause).
func (s *CampaignsService) Pause(ctx context.Context, id string, opts ...RequestOption) (*Campaign, error) {
	out := new(Campaign)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/campaigns/" + pathID(id) + "/pause"}, out)
}

// Cancel stops a scheduled, running or paused campaign for good (campaigns.cancel).
func (s *CampaignsService) Cancel(ctx context.Context, id string, opts ...RequestOption) (*Campaign, error) {
	out := new(Campaign)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/campaigns/" + pathID(id) + "/cancel"}, out)
}

// ---------------------------------------------------------------- files

// FileUploadParams is a file to upload: its name, bytes and type.
type FileUploadParams struct {
	Name        string
	Content     []byte
	ContentType string // like image/jpeg; default: a guess from Name
}

var fileTypes = map[string]string{
	"jpg": "image/jpeg", "jpeg": "image/jpeg", "png": "image/png", "webp": "image/webp", "gif": "image/gif",
	"mp4": "video/mp4", "3gp": "video/3gpp", "mp3": "audio/mpeg", "ogg": "audio/ogg", "opus": "audio/ogg",
	"aac": "audio/aac", "amr": "audio/amr", "m4a": "audio/mp4", "pdf": "application/pdf",
}

// guessType is a file's type from its name, else application/octet-stream.
func guessType(name string) string {
	if t := fileTypes[strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))]; t != "" {
		return t
	}
	return "application/octet-stream"
}

// FilesService uploads files.
type FilesService struct{ c *Client }

// Upload sends the file's bytes as the request body (files.upload).
func (s *FilesService) Upload(ctx context.Context, params *FileUploadParams, opts ...RequestOption) (*File, error) {
	content := params.Content
	if content == nil {
		content = []byte{}
	}
	contentType := params.ContentType
	if contentType == "" {
		contentType = guessType(params.Name)
	}
	out := new(File)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/files", query: url.Values{"name": {params.Name}}, raw: content, contentType: contentType}, out)
}

// ---------------------------------------------------------------- account, numbers, wallet, pricing

// AccountService reads the account.
type AccountService struct{ c *Client }

// Get returns the account the key belongs to (account.get).
func (s *AccountService) Get(ctx context.Context, opts ...RequestOption) (*Account, error) {
	out := new(Account)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/account"}, out)
}

// Balance returns the wallet balance (account.balance).
func (s *AccountService) Balance(ctx context.Context, opts ...RequestOption) (*Balance, error) {
	out := new(Balance)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/account/balance"}, out)
}

// NumbersService reads the account's numbers.
type NumbersService struct{ c *Client }

// List returns the account's numbers (numbers.list).
func (s *NumbersService) List(ctx context.Context, opts ...RequestOption) (*NumberList, error) {
	out := new(NumberList)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/numbers"}, out)
}

// ListAutoPaging walks every number. This list is not paged: one call.
func (s *NumbersService) ListAutoPaging(ctx context.Context, opts ...RequestOption) iter.Seq2[Number, error] {
	return autoPage(func(pageCursor) ([]Number, bool, error) {
		l, err := s.List(ctx, opts...)
		if err != nil {
			return nil, false, err
		}
		return l.Data, false, nil
	}, pageCursor{}, nil)
}

// WalletService reads the wallet.
type WalletService struct{ c *Client }

// Get returns the wallet (wallet.get).
func (s *WalletService) Get(ctx context.Context, opts ...RequestOption) (*Wallet, error) {
	out := new(Wallet)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/wallet"}, out)
}

// PriceQuoteParams asks the price of one message. To and Category are required.
type PriceQuoteParams struct {
	To              string
	Category        string // marketing, utility, authentication or service
	InServiceWindow *bool
	NumberID        *string
}

// PricingService quotes prices.
type PricingService struct{ c *Client }

// Quote returns the price of one message (pricing.quote).
func (s *PricingService) Quote(ctx context.Context, params *PriceQuoteParams, opts ...RequestOption) (*PriceQuote, error) {
	q := query{}
	url.Values(q).Set("to", params.To)
	url.Values(q).Set("category", params.Category)
	q.boolean("inServiceWindow", params.InServiceWindow)
	q.str("numberId", params.NumberID)
	out := new(PriceQuote)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/pricing/quote", query: url.Values(q)}, out)
}

// ---------------------------------------------------------------- webhook endpoints and events

// WebhookEndpointCreateParams is a new address for events. Events may be ["*"] for all.
type WebhookEndpointCreateParams struct {
	URL    string   `json:"url"`
	Events []string `json:"events"`
}

// WebhookEndpointsService manages webhook endpoints.
type WebhookEndpointsService struct{ c *Client }

// Create adds an endpoint; the answer carries its signing secret, once (webhookEndpoints.create).
func (s *WebhookEndpointsService) Create(ctx context.Context, params *WebhookEndpointCreateParams, opts ...RequestOption) (*WebhookEndpointCreated, error) {
	out := new(WebhookEndpointCreated)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/webhook-endpoints", body: params}, out)
}

// List returns the account's endpoints (webhookEndpoints.list).
func (s *WebhookEndpointsService) List(ctx context.Context, opts ...RequestOption) (*WebhookEndpointList, error) {
	out := new(WebhookEndpointList)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/webhook-endpoints"}, out)
}

// ListAutoPaging walks every endpoint. This list is not paged: one call.
func (s *WebhookEndpointsService) ListAutoPaging(ctx context.Context, opts ...RequestOption) iter.Seq2[WebhookEndpoint, error] {
	return autoPage(func(pageCursor) ([]WebhookEndpoint, bool, error) {
		l, err := s.List(ctx, opts...)
		if err != nil {
			return nil, false, err
		}
		return l.Data, false, nil
	}, pageCursor{}, nil)
}

// Verify sends the endpoint a verification challenge again (webhookEndpoints.verify).
func (s *WebhookEndpointsService) Verify(ctx context.Context, id string, opts ...RequestOption) (*WebhookEndpoint, error) {
	out := new(WebhookEndpoint)
	return out, s.c.do(ctx, request{method: http.MethodPost, path: "/v1/webhook-endpoints/" + pathID(id) + "/verify"}, out)
}

// Delete removes an endpoint (webhookEndpoints.delete). The answer's EventsNotSent counts the waiting
// events it will not get.
func (s *WebhookEndpointsService) Delete(ctx context.Context, id string, opts ...RequestOption) (*Deleted, error) {
	out := new(Deleted)
	return out, s.c.do(ctx, request{method: http.MethodDelete, path: "/v1/webhook-endpoints/" + pathID(id)}, out)
}

// EventListParams filters events.list.
type EventListParams struct {
	Limit    *int
	Before   *time.Time // the Created of the last item you have
	BeforeID *string    // with Before: the id of that item
	Type     *string
}

func (p *EventListParams) values() url.Values {
	q := query{}
	if p != nil {
		q.integer("limit", p.Limit)
		q.time("before", p.Before)
		q.str("beforeId", p.BeforeID)
		q.str("type", p.Type)
	}
	return url.Values(q)
}

// EventsService lists recent events.
type EventsService struct{ c *Client }

// List returns one page of events, newest first (events.list).
func (s *EventsService) List(ctx context.Context, params *EventListParams, opts ...RequestOption) (*EventList, error) {
	out := new(EventList)
	return out, s.c.do(ctx, request{method: http.MethodGet, path: "/v1/events", query: params.values()}, out)
}

// ListAutoPaging walks every page of events.list.
func (s *EventsService) ListAutoPaging(ctx context.Context, params *EventListParams, opts ...RequestOption) iter.Seq2[Event, error] {
	p := EventListParams{}
	if params != nil {
		p = *params
	}
	return autoPage(func(cur pageCursor) ([]Event, bool, error) {
		p.Before, p.BeforeID = cur.before, cur.beforeID
		l, err := s.List(ctx, &p, opts...)
		if err != nil {
			return nil, false, err
		}
		return l.Data, l.HasMore, nil
	}, pageCursor{p.Before, p.BeforeID}, func(e Event) (time.Time, string) { return e.Created, e.ID })
}
