# Go example: client, CLI and webhook handler

A Danadresse API client, a command-line demo and an `http.HandlerFunc` for
webhooks, all on the Go standard library.

Belongs to the guides:

- [Go-klient](https://danadresse.dk/guides/go-klient): `client.go` and `main.go`
- [Webhooks: verificér signaturen](https://danadresse.dk/guides/webhooks-signatur): `signature.go` and `signature_test.go`
- [Grænser, kvoter og 429](https://danadresse.dk/guides/graenser-og-429): retry rules in `Client.Get`
- [Datavask i checkout](https://danadresse.dk/guides/datavask-i-checkout): how to use the A/B/C category

## Files

| File | What it does |
|---|---|
| `go.mod` | Module `example.com/danadresse-examples`, Go 1.22, no dependencies |
| `client.go` | `Client` with `Autocomplete`, `GetAdresse`, `Datavask`, `Reverse`, `EachAdresse` (pages with `side`/`per_side`) and `APIError` |
| `main.go` | CLI, plus a `webhook` command that serves the handler |
| `signature.go` | `VerifySignature()` with `hmac.Equal`, and `WebhookHandler()` |
| `signature_test.go` | Offline tests for the signature check and the handler (`httptest`) |

## Run

Go 1.22 or newer.

```bash
cd examples/go
export DANADRESSE_API_KEY=dawa_test_...        # from https://danadresse.dk/dashboard/keys
go run .                                        # autocomplete, adresse, datavask, reverse
go run . autocomplete "Rådhuspladsen 1"
go run . adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
go run . datavask "Strandvejen 100, 2900 Hellerup"
go run . reverse 12.5683 55.6761
go run . list 2900

go test ./...                                   # offline, no key needed

export DANADRESSE_WEBHOOK_SECRET=...            # the "secret" from POST /api/v1/webhooks
PORT=8080 go run . webhook                      # POST /webhooks/danadresse
```

`DANADRESSE_BASE_URL` overrides the base URL (default `https://api.danadresse.dk`).
Without `DANADRESSE_API_KEY` the program stops with a message and exit code 1.

## What the client does on errors

- `APIError` reads both error shapes: `{"type","title","details","code"}` on
  DAWA-compatible paths and `{"detail","error":{"code","message","details"}}` on
  `/api/v1`. Use `errors.As(err, &apiErr)` and branch on `apiErr.Code`.
- `429` with `rate_limit_per_minute` or `rate_limit_per_visitor`, and
  `502`/`503`/`504`, are retried after `Retry-After` (1 to 60 seconds on the
  per-minute limit; capped at 60 seconds, at most 3 times). The wait respects the
  request context.
- `429 quota_exceeded` is returned at once: a free account has used its monthly quota
  plus the grace buffer, or a paid account reached the budget cap it set.
  `apiErr.Details` has `resets_at`, `upgrade_url` and `reason`. Refused calls are not
  counted or billed.
- `client.LastRateLimit` holds the `X-RateLimit-*` headers of the last response, plus
  `X-Quota-Grace` / `X-Quota-Remaining` while a free account is in its grace buffer.
- Datavask: `Kategori` is only at the top level (no score). A = exact, B = one safe
  match with small spelling differences (save the official text), C = uncertain:
  let the user pick from `Resultater`.

## Webhook handler

`WebhookHandler` reads the body with `http.MaxBytesReader`, verifies the HMAC on the
raw bytes, answers `200` and runs your callback in a goroutine. The sender waits
6 seconds and does not retry, so keep the callback out of the request path. Store the
last `sekvensnummer` per entity and skip anything at or below it.
