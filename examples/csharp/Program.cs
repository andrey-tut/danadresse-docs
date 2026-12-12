// Danadresse API from .NET 8: HttpClient + records + System.Text.Json, no NuGet packages.
//
//   export DANADRESSE_API_KEY=dawa_test_...
//   dotnet run                                          # runs autocomplete, adresse, datavask, reverse
//   dotnet run -- autocomplete "Rådhuspladsen 1"
//   dotnet run -- adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
//   dotnet run -- datavask "Strandvejen 100, 2900 Hellerup"
//   dotnet run -- reverse 12.5683 55.6761
//   dotnet run -- list 2900
//   dotnet run -- selftest                              # offline webhook-signature test, no key needed

using System.Globalization;
using System.Net;
using System.Net.Http.Headers;
using System.Net.Http.Json;
using System.Runtime.CompilerServices;
using System.Text;
using System.Text.Json;
using System.Text.Json.Serialization;
using Danadresse.Examples;

Console.OutputEncoding = Encoding.UTF8;

var cmd = args.Length > 0 ? args[0] : "all";
string Arg(int i, string fallback) => args.Length > i ? args[i] : fallback;

if (cmd == "selftest")
{
    return WebhookSignature.SelfTest() == 0 ? 0 : 1;
}

string[] commands = ["all", "autocomplete", "adresse", "datavask", "reverse", "list"];
if (!commands.Contains(cmd))
{
    Console.Error.WriteLine($"Unknown command \"{cmd}\". Use one of: {string.Join(", ", commands)}, selftest");
    return 2;
}

var apiKey = Environment.GetEnvironmentVariable("DANADRESSE_API_KEY")?.Trim();
if (string.IsNullOrEmpty(apiKey))
{
    Console.Error.WriteLine("DANADRESSE_API_KEY is not set. Create a key at https://danadresse.dk/dashboard/keys " +
                            "and export it, e.g.\n  export DANADRESSE_API_KEY=dawa_test_...");
    return 1;
}
var baseUrl = Environment.GetEnvironmentVariable("DANADRESSE_BASE_URL");
if (string.IsNullOrWhiteSpace(baseUrl)) baseUrl = "https://api.danadresse.dk";

// One HttpClient for the whole process (in ASP.NET Core: AddHttpClient<DanadresseClient>()).
using var http = new HttpClient
{
    BaseAddress = new Uri(baseUrl.TrimEnd('/') + "/"),
    Timeout = TimeSpan.FromSeconds(10),
};
http.DefaultRequestHeaders.Add("X-Api-Key", apiKey);
http.DefaultRequestHeaders.Accept.Add(new MediaTypeWithQualityHeaderValue("application/json"));
var api = new DanadresseClient(http);

try
{
    if (cmd is "autocomplete" or "all")
    {
        Console.WriteLine("== autocomplete");
        foreach (var s in await api.AutocompleteAsync(Arg(1, "Rådhuspladsen 1"), perSide: 5))
        {
            Console.WriteLine($"{s.Type,-15} {s.Forslagstekst,-50} id={s.Data?.Id}");
        }
    }

    if (cmd is "adresse" or "all")
    {
        Console.WriteLine("== adresse");
        var a = await api.GetAdresseAsync(Arg(1, "0a3f50ae-b4ee-32b8-e044-0003ba298018"));
        Console.WriteLine(a.Adressebetegnelse);
        Console.WriteLine($"  adgangsadresse: {a.Adgangsadresse?.Id}");
    }

    if (cmd is "datavask" or "all")
    {
        Console.WriteLine("== datavask");
        var res = await api.DatavaskAsync(Arg(1, "Strandvejen 100, 2900 Hellerup"));
        Console.WriteLine($"kategori: {res.Kategori}");
        foreach (var r in res.Resultater.Take(3))
        {
            var a = r.Aktueladresse ?? r.Adresse;
            Console.WriteLine($"  {a.Vejnavn} {a.Husnr}, {a.Postnr} {a.Postnrnavn}  id={a.Id}  afstand={r.Vaskeresultat?.Afstand}");
        }
        if (res.Kategori == "B")
        {
            Console.WriteLine("  One safe match with small spelling differences: save it with the official text.");
        }
        if (res.Kategori == "C")
        {
            Console.WriteLine("  Uncertain match: let the user pick a candidate before saving.");
        }
    }

    if (cmd is "reverse" or "all")
    {
        Console.WriteLine("== reverse");
        var x = double.Parse(Arg(1, "12.5683"), CultureInfo.InvariantCulture);
        var y = double.Parse(Arg(2, "55.6761"), CultureInfo.InvariantCulture);
        var a = await api.ReverseAsync(x, y);
        Console.WriteLine($"{a.Adressebetegnelse}  id={a.Id}");
    }

    if (cmd == "list")
    {
        var n = 0;
        await foreach (var a in api.IterAdresserAsync(Arg(1, "2900"), maxPages: 2))
        {
            if (++n <= 5)
            {
                Console.WriteLine($"  {(a.TryGetProperty("betegnelse", out var b) ? b.GetString() : a.GetProperty("id").GetString())}");
            }
        }
        Console.WriteLine($"{n} addresses read");
    }
}
catch (DanadresseException e)
{
    Console.Error.WriteLine($"API error {e.Status} ({e.Code}): {e.Title}");
    if (e.Code == "quota_exceeded" && e.Details is JsonElement d && d.ValueKind == JsonValueKind.Object)
    {
        string? Field(string name) => d.TryGetProperty(name, out var v) ? v.ToString() : null;
        Console.Error.WriteLine($"Refused until {Field("resets_at")} ({Field("reason")}). " +
                                $"Upgrade or change the budget cap: {Field("upgrade_url")}");
    }
    return 1;
}

return 0;

// ---------------------------------------------------------------------------- client

/// <summary>
/// Thin client. Retries 429 rate_limit_per_minute / rate_limit_per_visitor (Retry-After
/// 1-60 s) and 502/503/504 after Retry-After. Never retries 429 quota_exceeded: a free
/// account used its monthly quota plus the grace buffer, or a paid account hit its budget
/// cap. Details then has resets_at, upgrade_url and reason.
/// </summary>
sealed class DanadresseClient(HttpClient http, int maxRetries = 3)
{
    static readonly JsonSerializerOptions Json = new(JsonSerializerDefaults.Web); // case-insensitive names
    // Monthly limits (quota_exceeded, rate_limit_exceeded) are deliberately not here.
    static readonly HashSet<string> Retryable429 = ["rate_limit_per_minute", "rate_limit_per_visitor"];
    static readonly TimeSpan MaxWait = TimeSpan.FromSeconds(60);

    public Task<List<Suggestion>> AutocompleteAsync(string q, int perSide = 10, CancellationToken ct = default) =>
        GetAsync<List<Suggestion>>("autocomplete" + Query(("q", q), ("per_side", Num(perSide))), ct);

    public Task<Adresse> GetAdresseAsync(string id, CancellationToken ct = default) =>
        GetAsync<Adresse>("adresser/" + Uri.EscapeDataString(id), ct);

    public Task<DatavaskResult> DatavaskAsync(string betegnelse, CancellationToken ct = default) =>
        GetAsync<DatavaskResult>("datavask/adresser" + Query(("betegnelse", betegnelse)), ct);

    /// <summary>x = longitude, y = latitude (WGS84). Formatted with InvariantCulture: a Danish
    /// culture would otherwise write "12,5683" and the API would reject it.</summary>
    public Task<ReverseResult> ReverseAsync(double x, double y, CancellationToken ct = default) =>
        GetAsync<ReverseResult>("adgangsadresser/reverse" + Query(("x", Num(x)), ("y", Num(y))), ct);

    /// <summary>Pages through /adresser. No total-count header: stop on a short page.</summary>
    public async IAsyncEnumerable<JsonElement> IterAdresserAsync(
        string postnr, int perSide = 100, int maxPages = int.MaxValue,
        [EnumeratorCancellation] CancellationToken ct = default)
    {
        for (var side = 1; side <= maxPages; side++)
        {
            var page = await GetAsync<List<JsonElement>>("adresser" + Query(
                ("postnr", postnr), ("struktur", "mini"), ("side", Num(side)), ("per_side", Num(perSide))), ct);
            foreach (var row in page) yield return row;
            if (page.Count < perSide) yield break;
        }
    }

    public async Task<T> GetAsync<T>(string pathAndQuery, CancellationToken ct = default)
    {
        for (var attempt = 0; ; attempt++)
        {
            using var resp = await http.GetAsync(pathAndQuery, ct);
            if (resp.IsSuccessStatusCode)
            {
                var value = await resp.Content.ReadFromJsonAsync<T>(Json, ct);
                return value ?? throw new InvalidOperationException($"Empty response from {pathAndQuery}");
            }

            var err = await DanadresseException.FromResponseAsync(resp, ct);
            var retryable = resp.StatusCode == HttpStatusCode.TooManyRequests
                ? err.Code is not null && Retryable429.Contains(err.Code)
                : (int)resp.StatusCode is 502 or 503 or 504;
            if (!retryable || attempt >= maxRetries) throw err;
            await Task.Delay(WaitTime(err, resp, attempt + 1), ct);
        }
    }

    static TimeSpan WaitTime(DanadresseException err, HttpResponseMessage resp, int attempt)
    {
        if (err.RetryAfter is { } retryAfter) return retryAfter < MaxWait ? retryAfter : MaxWait;
        if (err.Status == 429
            && resp.Headers.TryGetValues("X-RateLimit-Minute-Reset", out var values)
            && long.TryParse(values.FirstOrDefault(), out var reset))
        {
            var seconds = reset - DateTimeOffset.UtcNow.ToUnixTimeSeconds();
            return TimeSpan.FromSeconds(Math.Clamp(seconds, 1L, 60L));
        }
        return TimeSpan.FromSeconds(Math.Min(Math.Pow(2, attempt), 30));
    }

    static string Num(double v) => v.ToString(CultureInfo.InvariantCulture);

    static string Query(params (string Key, string? Value)[] items) =>
        "?" + string.Join("&", items
            .Where(i => i.Value is not null)
            .Select(i => $"{Uri.EscapeDataString(i.Key)}={Uri.EscapeDataString(i.Value!)}"));
}

/// <summary>
/// Error answer. Reads both shapes:
///   DAWA paths:   {"type","title","details","code"}
///   /api/v1:      {"detail", "error": {"code","message","details"}}
/// </summary>
sealed class DanadresseException(int status, string? code, string title, JsonElement? details, TimeSpan? retryAfter)
    : Exception($"{status} {code ?? "error"}: {title}")
{
    public int Status { get; } = status;
    public string? Code { get; } = code;
    public string Title { get; } = title;
    public JsonElement? Details { get; } = details;
    public TimeSpan? RetryAfter { get; } = retryAfter;

    public static async Task<DanadresseException> FromResponseAsync(HttpResponseMessage resp, CancellationToken ct)
    {
        string? code = null;
        var title = resp.ReasonPhrase ?? "HTTP error";
        JsonElement? details = null;
        var text = await resp.Content.ReadAsStringAsync(ct);
        try
        {
            using var doc = JsonDocument.Parse(text);
            var root = doc.RootElement;
            if (root.ValueKind == JsonValueKind.Object)
            {
                if (root.TryGetProperty("error", out var e) && e.ValueKind == JsonValueKind.Object)
                {
                    code = Str(e, "code");
                    title = Str(e, "message") ?? title;
                    details = Clone(e, "details");
                }
                else if (root.TryGetProperty("type", out _) || root.TryGetProperty("title", out _))
                {
                    code = Str(root, "code");
                    title = Str(root, "title") ?? title;
                    details = Clone(root, "details");
                }
                else if (root.TryGetProperty("detail", out var d))
                {
                    title = d.ToString();
                }
            }
        }
        catch (JsonException)
        {
            // Not JSON (e.g. a proxy error page): keep the status line.
        }
        return new DanadresseException((int)resp.StatusCode, code, title, details, resp.Headers.RetryAfter?.Delta);
    }

    static string? Str(JsonElement o, string name) =>
        o.TryGetProperty(name, out var v) && v.ValueKind == JsonValueKind.String ? v.GetString() : null;

    static JsonElement? Clone(JsonElement o, string name) =>
        o.TryGetProperty(name, out var v) && v.ValueKind != JsonValueKind.Null ? v.Clone() : null;
}

// ---------------------------------------------------------------------------- response records
// Only the fields this demo reads. The API returns more; System.Text.Json ignores the rest.

record Suggestion(string Type, string Tekst, string Forslagstekst, int Caretpos, SuggestionData? Data);
record SuggestionData(string? Id);

record Adresse(string Id, string Adressebetegnelse, AdgangsadresseRef? Adgangsadresse);
record AdgangsadresseRef(string Id);

// Kategori is only at the top level (no score). A = exact, B = one safe match with small
// spelling differences, C = uncertain: let the user pick.
record DatavaskResult(string Kategori, List<DatavaskMatch> Resultater);
record DatavaskMatch(DatavaskAdresse Adresse, DatavaskAdresse? Aktueladresse, Vaskeresultat? Vaskeresultat);
record Vaskeresultat(int Afstand);  // 0 = exact
record DatavaskAdresse(
    string Id,
    string Vejnavn,
    string Husnr,
    string? Etage,
    [property: JsonPropertyName("dør")] string? Door,
    string Postnr,
    string Postnrnavn,
    string? Adgangsadresseid);

record ReverseResult(string Id, string Adressebetegnelse, Postnummer? Postnummer);
record Postnummer(string Nr, string Navn);
