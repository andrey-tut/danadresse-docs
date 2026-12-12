// Small Danadresse API client for Node 18+ (built-in fetch, no dependencies).
//
// Errors come in two shapes and DanadresseError reads both:
//   DAWA-compatible paths: {"type","title","details","code"}          (RFC 7807 style)
//   /api/v1 paths:         {"detail", "error": {"code","message","details"}}
//
// Retries: 429 rate_limit_per_minute / rate_limit_per_visitor (Retry-After 1-60 s)
// and 502/503/504 are retried after Retry-After. 429 quota_exceeded is never
// retried: a free account used its monthly quota plus the grace buffer, or a paid
// account hit its budget cap. err.details has resets_at, upgrade_url and reason.

export const DEFAULT_BASE_URL = "https://api.danadresse.dk";

// Monthly limits (quota_exceeded, rate_limit_exceeded) are deliberately not here.
const RETRYABLE_429 = new Set(["rate_limit_per_minute", "rate_limit_per_visitor"]);

export class DanadresseError extends Error {
  constructor(status, code, message, details = null, retryAfter = null) {
    super(`${status} ${code ?? "error"}: ${message}`);
    this.name = "DanadresseError";
    this.status = status;
    this.code = code;
    this.details = details;
    this.retryAfter = retryAfter;
  }

  static async fromResponse(res) {
    let code = null;
    let message = res.statusText || "HTTP error";
    let details = null;
    let body = null;
    try {
      body = await res.json();
    } catch {
      body = null;
    }
    if (body && typeof body === "object") {
      if (body.error && typeof body.error === "object") {
        ({ code = null, details = null } = body.error);
        message = body.error.message ?? message;
      } else if ("type" in body || "title" in body) {
        code = body.code ?? null;
        message = body.title ?? message;
        details = body.details ?? null;
      } else if ("detail" in body) {
        message = String(body.detail);
      }
    }
    const ra = Number(res.headers.get("retry-after"));
    const retryAfter = res.headers.has("retry-after") && Number.isFinite(ra) ? ra : null;
    return new DanadresseError(res.status, code, message, details, retryAfter);
  }
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

export class DanadresseClient {
  constructor(apiKey, { baseUrl = DEFAULT_BASE_URL, timeoutMs = 10_000, maxRetries = 3 } = {}) {
    if (!apiKey) throw new Error("apiKey is required");
    this.apiKey = apiKey;
    this.baseUrl = baseUrl.replace(/\/+$/, "");
    this.timeoutMs = timeoutMs;
    this.maxRetries = maxRetries;
    this.lastRateLimit = {};
  }

  static fromEnv() {
    const key = (process.env.DANADRESSE_API_KEY ?? "").trim();
    if (!key) {
      console.error(
        "DANADRESSE_API_KEY is not set. Create a key at https://danadresse.dk/dashboard/keys " +
          "and export it, e.g.\n  export DANADRESSE_API_KEY=dawa_test_...",
      );
      process.exit(1);
    }
    return new DanadresseClient(key, { baseUrl: process.env.DANADRESSE_BASE_URL || DEFAULT_BASE_URL });
  }

  async get(path, params = {}) {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) {
      if (v !== undefined && v !== null) qs.set(k, String(v));
    }
    const url = `${this.baseUrl}${path}${qs.size ? `?${qs}` : ""}`;

    for (let attempt = 0; ; attempt++) {
      let res;
      try {
        res = await fetch(url, {
          headers: { "X-Api-Key": this.apiKey, Accept: "application/json" },
          signal: AbortSignal.timeout(this.timeoutMs),
        });
      } catch (err) {
        // Network error or timeout.
        if (attempt >= this.maxRetries) throw err;
        await sleep(Math.min(2 ** (attempt + 1), 30) * 1000);
        continue;
      }

      this.lastRateLimit = {};
      for (const [k, v] of res.headers) {
        // x-quota-grace / x-quota-remaining appear while a free account uses its grace buffer
        if (k.startsWith("x-ratelimit-") || k.startsWith("x-quota-")) this.lastRateLimit[k] = v;
      }
      if (res.ok) return res.json();

      const err = await DanadresseError.fromResponse(res);
      const retryable =
        err.status === 429 ? RETRYABLE_429.has(err.code) : [502, 503, 504].includes(err.status);
      if (!retryable || attempt >= this.maxRetries) throw err;
      await sleep(this.#waitSeconds(err, res, attempt + 1) * 1000);
    }
  }

  #waitSeconds(err, res, attempt) {
    if (err.retryAfter !== null) return Math.min(err.retryAfter, 60);
    const reset = Number(res.headers.get("x-ratelimit-minute-reset"));
    if (err.status === 429 && Number.isFinite(reset) && reset > 0) {
      return Math.min(Math.max(1, reset - Date.now() / 1000), 60);
    }
    return Math.min(2 ** attempt, 30);
  }

  /** Suggestions for a partly typed address: [{type, tekst, forslagstekst, caretpos, data}]. */
  autocomplete(q, { type, perSide = 10, postnr, kommunekode, fuzzy } = {}) {
    return this.get("/autocomplete", { q, type, per_side: perSide, postnr, kommunekode, fuzzy });
  }

  /** One address (with floor/door) by its id. */
  getAdresse(id) {
    return this.get(`/adresser/${encodeURIComponent(id)}`);
  }

  /**
   * Match free text. {kategori: "A"|"B"|"C", resultater: [{adresse, aktueladresse, vaskeresultat}]}.
   * Category only at the top level (no score). A = exact, B = one safe match with small
   * spelling differences, C = uncertain: let the user pick.
   */
  datavask(betegnelse) {
    return this.get("/datavask/adresser", { betegnelse });
  }

  /** Nearest access address. x = longitude, y = latitude (WGS84) unless srid 25832. */
  reverse(x, y, { srid } = {}) {
    return this.get("/adgangsadresser/reverse", { x, y, srid });
  }

  /**
   * Every address matching `filters`, page by page. There is no total-count
   * header: stop when a page has fewer rows than perSide.
   */
  async *iterAdresser(filters = {}, { perSide = 100, maxPages = Infinity } = {}) {
    for (let side = 1; side <= maxPages; side++) {
      const page = await this.get("/adresser", { ...filters, side, per_side: perSide });
      yield* page;
      if (page.length < perSide) return;
    }
  }
}
