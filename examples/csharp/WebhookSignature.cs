using System.Security.Cryptography;
using System.Text;

namespace Danadresse.Examples;

/// <summary>
/// Verifies X-Danadresse-Signature: the hex HMAC-SHA256 of the raw request body, keyed
/// with the secret returned once by POST /api/v1/webhooks.
///
/// In ASP.NET Core, read the raw bytes before any JSON binding, for example:
/// <code>
/// app.MapPost("/webhooks/danadresse", async (HttpRequest req) =>
/// {
///     using var ms = new MemoryStream();
///     await req.Body.CopyToAsync(ms);
///     var raw = ms.ToArray();
///     if (!WebhookSignature.Verify(secret, raw, req.Headers["X-Danadresse-Signature"]))
///         return Results.Unauthorized();
///     var evt = JsonSerializer.Deserialize&lt;JsonElement&gt;(raw);
///     queue.Enqueue(evt);            // do the work after answering; the sender waits 6 s
///     return Results.Ok();
/// });
/// </code>
/// </summary>
public static class WebhookSignature
{
    public static bool Verify(string secret, byte[] rawBody, string? signatureHeader)
    {
        if (string.IsNullOrEmpty(secret) || string.IsNullOrWhiteSpace(signatureHeader))
        {
            return false;
        }

        byte[] given;
        try
        {
            given = Convert.FromHexString(signatureHeader.Trim()); // accepts upper- and lower-case hex
        }
        catch (FormatException)
        {
            return false;
        }

        var expected = HMACSHA256.HashData(Encoding.UTF8.GetBytes(secret), rawBody);
        // Constant-time comparison; returns false when the lengths differ.
        return CryptographicOperations.FixedTimeEquals(expected, given);
    }

    /// <summary>Same computation the sender does. Useful in tests.</summary>
    public static string Sign(string secret, byte[] rawBody) =>
        Convert.ToHexString(HMACSHA256.HashData(Encoding.UTF8.GetBytes(secret), rawBody)).ToLowerInvariant();

    /// <summary>Offline self-test: <c>dotnet run -- selftest</c>. Returns the number of failures.</summary>
    public static int SelfTest()
    {
        const string secret = "whsec_example_not_a_real_secret";
        var body = Encoding.UTF8.GetBytes(
            "{\"entity\":\"adresse\",\"sekvensnummer\":123456,\"count\":1," +
            "\"changes\":[\"0a3f50ae-b4ee-32b8-e044-0003ba298018\"],\"timestamp\":\"2026-10-15T08:00:00Z\"}");
        var good = Sign(secret, body);
        var tampered = Encoding.UTF8.GetBytes(Encoding.UTF8.GetString(body).Replace("123456", "123457"));

        var cases = new (string Name, bool Ok)[]
        {
            ("valid signature is accepted", Verify(secret, body, good)),
            ("uppercase hex and whitespace are accepted", Verify(secret, body, " " + good.ToUpperInvariant() + "\n")),
            ("tampered body is rejected", !Verify(secret, tampered, good)),
            ("wrong secret is rejected", !Verify(secret, body, Sign("another-secret", body))),
            ("missing header is rejected", !Verify(secret, body, null) && !Verify(secret, body, "")),
            ("malformed header is rejected", !Verify(secret, body, "abc") && !Verify(secret, body, "zz")),
        };

        var failures = 0;
        foreach (var (name, ok) in cases)
        {
            Console.WriteLine($"{(ok ? "ok  " : "FAIL")} {name}");
            if (!ok) failures++;
        }
        return failures;
    }
}
