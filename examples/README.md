# Danadresse API — examples

Copy-paste examples for the [Danadresse](https://danadresse.dk) API — the drop-in
replacement for [DAWA](https://dawa.aws.dk) (Danish Address Web API, closed on
**1 October 2026**). Endpoints and JSON shapes are 1:1 with DAWA; migration is a
base-URL change plus an `X-Api-Key` header.

| File | Language |
|---|---|
| [`curl.sh`](curl.sh) | curl / shell |
| [`python_example.py`](python_example.py) | Python (stdlib) |
| [`javascript_example.js`](javascript_example.js) | JavaScript (Node 18+ / browser) |
| [`php_example.php`](php_example.php) | PHP |
| [`mcp/`](mcp) | MCP server for AI agents (Claude, Cursor, …) |

### Example projects (match the developer guides)

Each folder has a README with exact run commands. All read the key from
`DANADRESSE_API_KEY` (optional `DANADRESSE_BASE_URL`), retry per-minute `429` and
`503` after `Retry-After`, never retry `429 quota_exceeded`, and verify webhook
signatures (`X-Danadresse-Signature`, hex HMAC-SHA256 of the raw body) with an
offline test.

| Folder | Language | Guide |
|---|---|---|
| [`python/`](python) | Python 3.10+ (`requests`; webhook receiver on `http.server`) | [Python-klient](https://danadresse.dk/guides/python-klient) |
| [`node/`](node) | Node 18.17+ (`fetch`; Express only for the webhook receiver) | [Node-klient](https://danadresse.dk/guides/node-klient) |
| [`php/`](php) | PHP 8.1+ (curl extension) | [PHP og Laravel](https://danadresse.dk/guides/php-laravel) |
| [`csharp/`](csharp) | C# / .NET 8 (`HttpClient`, `System.Text.Json`) | [C# og .NET](https://danadresse.dk/guides/csharp-dotnet) |
| [`go/`](go) | Go 1.22+ (standard library) | [Go-klient](https://danadresse.dk/guides/go-klient) |

Related guides: [webhook signatures](https://danadresse.dk/guides/webhooks-signatur),
[datavask in checkout](https://danadresse.dk/guides/datavask-i-checkout),
[limits and 429](https://danadresse.dk/guides/graenser-og-429).

## Base URL & auth

```
https://api.danadresse.dk
```

- Header `X-Api-Key: dawa_live_…` (recommended) or query `?api_key=…`
- A key is required — keyless calls get `401` (free key: 2 000 calls/month)
- Get a key at <https://danadresse.dk>

## Typed clients

- **JavaScript/TypeScript:** `npm i @danadresse/client`
- **Python:** `pip install danadresse` (see [`clients/python`](../clients/python))
- **MCP (AI agents):** `npx @danadresse/mcp-server` (see [`mcp/`](mcp))
- **WordPress / WooCommerce:** [`clients/wordpress-plugin`](../clients/wordpress-plugin)
- **DAWA → Danadresse migration CLI:** [`clients/migrate-cli`](../clients/migrate-cli)

## Interactive API reference

Full OpenAPI spec: [`openapi.yaml`](../docs/openapi.yaml) ·
live docs at <https://danadresse.dk/docs> (Swagger) and
<https://danadresse.dk/redoc> (Redoc).
