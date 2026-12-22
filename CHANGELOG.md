# Changelog

## Unreleased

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
