# PHP example: curl client, CLI and webhook receiver

A Danadresse API client on the curl extension (no Composer packages), a
command-line demo, and a plain-PHP webhook receiver that checks
`X-Danadresse-Signature`.

Belongs to the guides:

- [PHP og Laravel](https://danadresse.dk/guides/php-laravel): `DanadresseClient.php` and `demo.php`
- [Webhooks: verificér signaturen](https://danadresse.dk/guides/webhooks-signatur): `WebhookSignature.php`, `webhook-receiver.php`, `test-signature.php`
- [Grænser, kvoter og 429](https://danadresse.dk/guides/graenser-og-429): retry rules in `DanadresseClient::get`
- [Datavask i checkout](https://danadresse.dk/guides/datavask-i-checkout): how to use the A/B/C category

## Files

| File | What it does |
|---|---|
| `DanadresseClient.php` | `DanadresseClient` with `autocomplete`, `getAdresse`, `datavask`, `reverse`, `iterAdresser` (generator over `side`/`per_side`) and `DanadresseException` |
| `demo.php` | CLI around the client |
| `WebhookSignature.php` | `danadresse_verify_signature()` with `hash_equals` |
| `webhook-receiver.php` | Receiver for the built-in server or any PHP host |
| `test-signature.php` | Offline asserts for the signature check |

## Run

PHP 8.1 or newer with the curl extension.

```bash
cd examples/php
export DANADRESSE_API_KEY=dawa_test_...        # from https://danadresse.dk/dashboard/keys
php demo.php                                    # autocomplete, adresse, datavask, reverse
php demo.php autocomplete "Rådhuspladsen 1"
php demo.php adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
php demo.php datavask "Strandvejen 100, 2900 Hellerup"
php demo.php reverse 12.5683 55.6761
php demo.php list 2900
```

`DANADRESSE_BASE_URL` overrides the base URL (default `https://api.danadresse.dk`).
Without `DANADRESSE_API_KEY` the demo stops with a message and exit code 1.

Webhook receiver and its tests:

```bash
php test-signature.php

export DANADRESSE_WEBHOOK_SECRET=...            # the "secret" from POST /api/v1/webhooks
php -S 0.0.0.0:8080 webhook-receiver.php
```

## Laravel

The client has no framework dependency. In Laravel, register it as a singleton
with the key from `config('services.danadresse.key')` (set in `.env`), and catch
`DanadresseException` in your controller. For the webhook route, verify with
`$request->getContent()` (the raw body) before you touch `$request->json()`, and
exclude the route from CSRF protection.

## What the client does on errors

- It reads both error shapes: `{"type", "title", "details", "code"}` on
  DAWA-compatible paths and `{"detail", "error": {"code", "message", "details"}}` on
  `/api/v1`. Use `$e->errorCode` (the API's `code`) and `$e->status`.
- `429` with `rate_limit_per_minute` or `rate_limit_per_visitor`, and
  `502`/`503`/`504`, are retried after `Retry-After` (1 to 60 seconds on the
  per-minute limit; capped at 60 seconds, at most 3 times).
- `429 quota_exceeded` is thrown at once: a free account has used its monthly quota
  plus the grace buffer, or a paid account reached the budget cap it set.
  `$e->details` has `resets_at`, `upgrade_url` and `reason`. Refused calls are not
  counted or billed.
- `$client->lastRateLimit` holds the `x-ratelimit-*` headers of the last response, plus
  `x-quota-grace` / `x-quota-remaining` while a free account is in its grace buffer.
- `datavask()` returns the category only at the top level (no score). A = exact,
  B = one safe match with small spelling differences (save the official text),
  C = uncertain: let the user pick from `resultater`.

## Webhook receiver

`webhook-receiver.php` reads `php://input`, checks the signature with `hash_equals`
before `json_decode`, skips a `sekvensnummer` it has already seen and appends the
event to a file in the temp directory. Replace that with your queue. Answer within
6 seconds: the sender does not retry.
