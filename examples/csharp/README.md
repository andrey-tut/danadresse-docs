# C# / .NET 8 example

A console program that calls the Danadresse API with `HttpClient`, typed `record`s
and `System.Text.Json`. No NuGet packages.

Belongs to the guides:

- [C# og .NET](https://danadresse.dk/guides/csharp-dotnet): `Program.cs`
- [Webhooks: verificér signaturen](https://danadresse.dk/guides/webhooks-signatur): `WebhookSignature.cs`
- [Grænser, kvoter og 429](https://danadresse.dk/guides/graenser-og-429): retry rules in `DanadresseClient.GetAsync`
- [Datavask i checkout](https://danadresse.dk/guides/datavask-i-checkout): how to use the A/B/C category

## Files

| File | What it does |
|---|---|
| `Danadresse.Examples.csproj` | `net8.0` console project |
| `Program.cs` | CLI, `DanadresseClient` (autocomplete, adresse, datavask, reverse, paging), `DanadresseException`, response records |
| `WebhookSignature.cs` | `WebhookSignature.Verify()` with `CryptographicOperations.FixedTimeEquals`, an ASP.NET Core usage sketch, and an offline self-test |

## Run

.NET 8 SDK.

```bash
cd examples/csharp
export DANADRESSE_API_KEY=dawa_test_...        # from https://danadresse.dk/dashboard/keys
dotnet run                                      # autocomplete, adresse, datavask, reverse
dotnet run -- autocomplete "Rådhuspladsen 1"
dotnet run -- adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
dotnet run -- datavask "Strandvejen 100, 2900 Hellerup"
dotnet run -- reverse 12.5683 55.6761
dotnet run -- list 2900
dotnet run -- selftest                          # offline signature test, no key needed
```

On Windows PowerShell set the key with `$env:DANADRESSE_API_KEY = "dawa_test_..."`.
`DANADRESSE_BASE_URL` overrides the base URL (default `https://api.danadresse.dk`).
Without `DANADRESSE_API_KEY` the program stops with a message and exit code 1.

## Points to copy into your own code

- Use one `HttpClient` for the process. In ASP.NET Core register the client with
  `builder.Services.AddHttpClient<DanadresseClient>()` and set `BaseAddress` and the
  `X-Api-Key` header there.
- Format coordinates with `CultureInfo.InvariantCulture`. On a machine with a Danish
  culture `12.5683.ToString()` gives `12,5683`, which the API rejects with
  `400 invalid_query_parameter`.
- `JsonSerializerDefaults.Web` matches property names case-insensitively. The field
  `dør` needs `[property: JsonPropertyName("dør")]` because it is not a valid C# name.
- `DanadresseException` reads both error shapes (`{"type","title","details","code"}`
  on DAWA-compatible paths, `{"detail","error":{…}}` on `/api/v1`). Branch on `Code`.
- `429` with `rate_limit_per_minute` or `rate_limit_per_visitor` (`Retry-After`
  1 to 60 seconds), and `502`/`503`/`504`, are retried after `Retry-After`.
  `429 quota_exceeded` is thrown at once: a free account has used its monthly quota
  plus the grace buffer, or a paid account reached the budget cap it set. `Details`
  has `resets_at`, `upgrade_url` and `reason`. Refused calls are not counted or billed.
- Datavask: `Kategori` is only at the top level (no score). A = exact, B = one safe
  match with small spelling differences (save the official text), C = uncertain:
  let the user pick from `Resultater`.

## Webhooks

`WebhookSignature.Verify(secret, rawBody, header)` takes the body as bytes. In
ASP.NET Core read `Request.Body` into a byte array before any model binding, verify,
then deserialize. The doc comment in `WebhookSignature.cs` shows a minimal-API
endpoint. Answer within 6 seconds and do the work in a background queue.
