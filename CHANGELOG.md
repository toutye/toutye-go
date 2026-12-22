# Changelog

## 1.1.0 - 2026-12-22

- New: `Campaigns.Cancel` stops a scheduled, running or paused campaign.
- New: `Campaigns.List` and `Templates.List` are paged (`Limit`, `Before`, `BeforeID`, `HasMore`); `ListAutoPaging` for templates, campaigns, numbers and webhook endpoints.
- New: `ContactListParams.Erased` lists the people whose data was erased; `Contact.ErasedAt` says when.
- New: `Consent` on a message, and `RemoveFields` in `ContactUpdateParams`.
- New events: `ContactErasedEvent` and `ContactBlockLiftedEvent`. Every event carries `Livemode`.
- New fields: `ConversationWithMessages.HasMore`, `WebhookEndpoint.Mode`, `Campaign.StopReason`, `Contact.Username`, `Number.NewPeoplePerDay`, `NewPeopleLeft` and `LimitKnown`, `NumberID` and `ClientRef` on message events, and `Deleted.EventsNotSent` for a webhook endpoint.
- `Files.Upload` guesses the content type from the file name when you give none.
- Fixed: `Messages.SendBatch` with your own key sent the messages again when called twice: the library gave each message a new random key. The call's key now covers every message without a key of its own.
- Fixed: the key of `WithIdempotencyKey` replaces a different one in the message; the API used the message's.
- Fixed: `WithIdempotencyKey` on a call other than a send no longer makes it retried. The API reads no key there, so a retry could act twice.
- Fixed: a `message.failed` event whose error code is a number can be read.
- The webhook example answers the `endpoint.verification` challenge, so an address can be verified.
- Keys are shown as they are: `tt_live_` and `tt_test_`.
- `StagingBaseURL` is gone: that address does not exist.

## 1.0.0 - 2026-12-09

First release.

- A client for every operation of the Toutye API: messages, contacts, conversations, templates, campaigns, files, account, numbers, wallet, pricing, webhook endpoints and events.
- Typed requests and answers; money in int64 micros; times as `time.Time`.
- Typed errors (`*toutye.Error` with a kind) and `Is*` helpers.
- Retries with growing waits for 429, 5xx and connection errors on safe requests; every send carries an `Idempotency-Key`.
- Auto-paging iterators (`iter.Seq2`) for messages, contacts, conversations and events.
- `VerifyWebhook`: checks the signature and timestamp of a delivery and returns the typed event.
