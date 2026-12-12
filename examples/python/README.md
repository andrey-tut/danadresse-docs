# Python example: client, CLI and webhook receiver

A small client for the Danadresse API built on `requests`, a command-line demo that
uses it, and a webhook receiver that checks the `X-Danadresse-Signature` header.

Belongs to the guides:

- [Python-klient](https://danadresse.dk/guides/python-klient): the client and demo
- [Webhooks: verificér signaturen](https://danadresse.dk/guides/webhooks-signatur): `webhook_receiver.py` and `test_signature.py`
- [Grænser, kvoter og 429](https://danadresse.dk/guides/graenser-og-429): the retry rules in `_request`
- [Datavask i checkout](https://danadresse.dk/guides/datavask-i-checkout): how to use the A/B/C category

## Files

| File | What it does |
|---|---|
| `danadresse_client.py` | `DanadresseClient` with `autocomplete`, `get_adresse`, `datavask`, `reverse`, `iter_adresser` (pages with `side`/`per_side`) and `DanadresseError` |
| `demo.py` | CLI around the client |
| `webhook_receiver.py` | Webhook endpoint on the standard library `http.server`, with `verify_signature()` |
| `test_signature.py` | Offline tests for `verify_signature()` |
| `requirements.txt` | `requests` |

## Run

Python 3.10 or newer.

```bash
cd examples/python
python -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt

export DANADRESSE_API_KEY=dawa_test_...        # from https://danadresse.dk/dashboard/keys
python demo.py                                  # autocomplete, adresse, datavask, reverse
python demo.py autocomplete "Rådhuspladsen 1"
python demo.py adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
python demo.py datavask "Strandvejen 100, 2900 Hellerup"
python demo.py reverse 12.5683 55.6761
python demo.py list --postnr 2900 --pages 2
```

`DANADRESSE_BASE_URL` overrides the base URL (default `https://api.danadresse.dk`).
Without `DANADRESSE_API_KEY` the demo stops with a message and exit code 1.

Webhook receiver and its tests:

```bash
python test_signature.py                        # or: pytest test_signature.py

export DANADRESSE_WEBHOOK_SECRET=...            # the "secret" from POST /api/v1/webhooks
PORT=8080 python webhook_receiver.py
```

## What the client does on errors

- It reads both error shapes. DAWA-compatible paths answer
  `{"type", "title", "details", "code"}`; paths under `/api/v1` answer
  `{"detail", "error": {"code", "message", "details"}}`. Either way you get
  `err.status`, `err.code`, `err.message` and `err.details`.
- `429` with `rate_limit_per_minute` or `rate_limit_per_visitor`, and
  `502`/`503`/`504`, are retried after `Retry-After` (1 to 60 seconds on the
  per-minute limit; capped at 60 seconds, at most 3 times).
- `429 quota_exceeded` is raised at once: a free account has used its monthly quota
  plus the grace buffer, or a paid account reached the budget cap it set. `err.details`
  has `resets_at`, `upgrade_url` and `reason`. A retry cannot succeed before
  `resets_at`. Refused calls are not counted or billed.
- `client.last_rate_limit` holds the `X-RateLimit-*` headers of the last response,
  plus `X-Quota-Grace` / `X-Quota-Remaining` while a free account is being served
  from its grace buffer, so you can log how much of the quota is left.

## Datavask

`datavask()` returns `{"kategori", "resultater"}`. The category is only at the top
level and there is no score. Each result has `adresse`, `aktueladresse` (the current
version) and `vaskeresultat` (`afstand`, `forskelle`, `parsetadresse`, …). A is an
exact match, B exactly one safe match with small spelling differences (save it with
the official text), C is uncertain: let the user pick.

## Paging

`/adresser` has no total-count header. `iter_adresser()` asks for `side=1, 2, …`
and stops when a page holds fewer rows than `per_side`. Pass `max_pages` while you
test so a broad filter does not read a whole region.

## Webhook receiver

The receiver reads the raw body, checks the HMAC with `hmac.compare_digest` before it
parses JSON, answers `200` and does the work in a background thread. The sender
waits 6 seconds and does not retry, so a slow handler loses events. If you miss a
delivery, pull the changes from `/replikering/<entitet>/haendelser` starting at the
last `sekvensnummer` you stored.
