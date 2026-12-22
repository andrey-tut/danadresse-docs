# @danadresse/mcp-server

[Model Context Protocol](https://modelcontextprotocol.io) server giving AI agents direct access to **2.4 million Danish addresses** via [Danadresse](https://danadresse.dk) — the drop-in replacement for [DAWA](https://dawa.aws.dk) (which closed on 1 October 2026).

Works with Claude Desktop, Claude Code, Cursor, Continue, Zed and any other MCP-aware client.

## What it does

The agent gets 11 tools:

| Tool | Purpose |
|---|---|
| `autocomplete_address` | Typo-tolerant Danish address search-as-you-type |
| `lookup_address` | Full address record by UUID (DAR `id_lokalId`) |
| `validate_address` | Datavask — kategori A/B/C scoring of partial/dirty input |
| `reverse_geocode` | Coordinate → nearest address (WGS84 or ETRS89/UTM32N) |
| `enrich_with_dagi` | Sogn, politikreds, retskreds, region, opstillingskreds, … |
| `distance_between` | Haversine km + bearing between two address UUIDs |
| `address_quality_score` | 0–100 confidence + issue list for partial input |
| `property_data` | Property record in one call: BFE, valuation, zoning + local plan, terrain, BBR buildings |
| `list_postnumre` | Postal codes — exact `nr` or search by town name |
| `list_kommuner` | Municipalities — by `kode` (e.g. 0101) or name |
| `list_vejnavne` | Street-name search across Denmark |

## Install

### Claude Desktop

Edit `~/Library/Application Support/Claude/claude_desktop_config.json` (macOS) or `%APPDATA%\Claude\claude_desktop_config.json` (Windows):

```json
{
  "mcpServers": {
    "danadresse": {
      "command": "npx",
      "args": ["-y", "@danadresse/mcp-server"],
      "env": {
        "DANADRESSE_API_KEY": "dawa_live_…"
      }
    }
  }
}
```

Restart Claude Desktop. Look for the 🔌 icon in the input box — `danadresse` should appear with 11 tools.

### Claude Code

```bash
claude mcp add danadresse -- npx -y @danadresse/mcp-server
```

Or with an API key:

```bash
claude mcp add danadresse \
  --env DANADRESSE_API_KEY=dawa_live_… \
  -- npx -y @danadresse/mcp-server
```

### Cursor

`Settings → MCP → Add new MCP server`:

| Field | Value |
|---|---|
| Name | `danadresse` |
| Command | `npx -y @danadresse/mcp-server` |
| Env | `DANADRESSE_API_KEY=dawa_live_…` |

### Continue, Zed, etc.

Any MCP client that supports stdio transport works. The binary is `danadresse-mcp` (after `npm install -g`) or `npx @danadresse/mcp-server`.

## Get an API key

A key is **required** — keyless calls get `401`. A free key gives you 2 000 API calls + 250 MCP calls/month. MCP calls have their own monthly quota, separate from the API quota: Free 250, Basic 5 000, Pro 25 000, Enterprise 200 000 MCP calls/month (overage 0.05 DKK/call on paid plans). The server sends the `danadresse-mcp` User-Agent so calls meter against your MCP quota; rate-limit headers show the remaining MCP budget after each call, and 429/5xx are retried with backoff.

1. Sign up at <https://danadresse.dk/dashboard/signup>
2. Create a key at <https://danadresse.dk/dashboard/keys>
3. Set `DANADRESSE_API_KEY` in the env block above

## Environment variables

| Var | Default | Purpose |
|---|---|---|
| `DANADRESSE_API_KEY` | — | Required `X-Api-Key` header (free key: danadresse.dk/dashboard/signup) |
| `DANADRESSE_API_URL` | `https://api.danadresse.dk` | Override for staging/self-hosted |
| `DANADRESSE_TIMEOUT_MS` | `15000` | Per-request timeout |

## Examples — what the agent can do

```
You: Find the closest address to GPS 55.6761,12.5683 — and tell me which parish it belongs to.

Claude (uses 2 tools):
  → reverse_geocode { longitude: 12.5683, latitude: 55.6761 }
    ← { id: "041d4349-…", vejstykke: { navn: "Rådhuspladsen" }, husnr: "1" }
  → enrich_with_dagi { address_id: "041d4349-…" }
    ← { boundaries: { sogn: "Vor Frue Sogn", politikreds: "Københavns Politi", … } }

  "That's Rådhuspladsen 1, 1550 København V — part of Vor Frue Sogn,
   served by Københavns Politi."
```

```
You: Clean this CSV row: vejnavn="Raadhuspladsn", husnr="1", postnr="1550"

Claude:
  → validate_address { vejnavn: "Raadhuspladsn", husnr: "1", postnr: "1550" }
    ← { kategori: "B", resultater: [{ vejnavn: "Rådhuspladsen", husnr: "1", … }] }

  "Kategori B (sandsynlig korrektion). Suggested fix: Rådhuspladsen 1, 1550."
```

## Build from source

```bash
git clone https://github.com/andrey-tut/danadresse-docs
cd danadresse-docs/mcp-server
npm install
npm run build
node dist/index.js
```

Integration tests against live API:

```bash
INTEGRATION=1 npm run test:integration
```

## License

MIT © LynBro ApS. Address data is CC BY 4.0 from Klimadatastyrelsen (SDFI).
