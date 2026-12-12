# Node.js example: client, CLI and webhook receiver

A dependency-free client for the Danadresse API using the built-in `fetch`, a
command-line demo, and an Express webhook receiver that checks
`X-Danadresse-Signature`.

Belongs to the guides:

- [Node-klient](https://danadresse.dk/guides/node-klient): `client.mjs` and `demo.mjs`
- [Webhooks: verificér signaturen](https://danadresse.dk/guides/webhooks-signatur): `signature.mjs`, `webhook-receiver.mjs`, `test-signature.mjs`
- [Grænser, kvoter og 429](https://danadresse.dk/guides/graenser-og-429): retry rules in `DanadresseClient.get`
- [Datavask i checkout](https://danadresse.dk/guides/datavask-i-checkout): how to use the A/B/C category

## Files

| File | What it does |
|---|---|
| `client.mjs` | `DanadresseClient` with `autocomplete`, `getAdresse`, `datavask`, `reverse`, `iterAdresser` (async generator over `side`/`per_side`) and `DanadresseError` |
| `demo.mjs` | CLI around the client |
| `signature.mjs` | `verifySignature(secret, rawBody, header)` with `crypto.timingSafeEqual` |
| `webhook-receiver.mjs` | Express endpoint using `express.raw()` |
| `test-signature.mjs` | Offline tests with `node:test` |
| `package.json` | ES modules; `express` is only needed for the receiver |

## Run

Node 18.17 or newer.

```bash
cd examples/node
export DANADRESSE_API_KEY=dawa_test_...        # from https://danadresse.dk/dashboard/keys
node demo.mjs                                   # autocomplete, adresse, datavask, reverse
node demo.mjs autocomplete "Rådhuspladsen 1"
node demo.mjs adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
node demo.mjs datavask "Strandvejen 100, 2900 Hellerup"
node demo.mjs reverse 12.5683 55.6761
node demo.mjs list 2900
```

The client and demo need no `npm install`. `DANADRESSE_BASE_URL` overrides the base
URL (default `https://api.danadresse.dk`). Without `DANADRESSE_API_KEY` the demo stops
with a message and exit code 1.

Webhook receiver and its tests:

```bash
node --test test-signature.mjs                  # offline, no install needed

npm install                                     # installs express
export DANADRESSE_WEBHOOK_SECRET=...            # the "secret" from POST /api/v1/webhooks
PORT=8080 node webhook-receiver.mjs             # POST /webhooks/danadresse
```

## What the client does on errors

- It reads both error shapes: `{"type", "title", "details", "code"}` on
  DAWA-compatible paths and `{"detail", "error": {"code", "message", "details"}}` on
  `/api/v1`. Branch on `err.code`, not on the message text.
- `429` with `rate_limit_per_minute` or `rate_limit_per_visitor`, and
  `502`/`503`/`504`, are retried after `Retry-After` (1 to 60 seconds on the
  per-minute limit; capped at 60 seconds, at most 3 times).
- `429 quota_exceeded` is thrown at once: a free account has used its monthly quota
  plus the grace buffer, or a paid account reached the budget cap it set.
  `err.details` has `resets_at`, `upgrade_url` and `reason`. Refused calls are not
  counted or billed.
- `client.lastRateLimit` holds the `x-ratelimit-*` headers of the last response, plus
  `x-quota-grace` / `x-quota-remaining` while a free account is in its grace buffer.
- `datavask()` returns the category only at the top level (no score). A = exact,
  B = one safe match with small spelling differences (save the official text),
  C = uncertain: let the user pick from `resultater`.

## Webhook receiver

Mount `express.raw()` on the webhook route only, so the HMAC is computed over the
bytes that were signed. A global `express.json()` parses the body first and the
signature check then fails for every delivery. The handler answers `200` before it
does any work: the sender waits 6 seconds and does not retry.
