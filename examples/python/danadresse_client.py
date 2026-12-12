"""Small Danadresse API client built on requests.

Covers the calls most integrations need: autocomplete, one address by id,
datavask (address cleansing), reverse geocoding and paging through /adresser.

Error handling
  The API answers errors in two shapes:
    DAWA-compatible paths (/adresser, /autocomplete, …) — RFC 7807 style:
        {"type": "RateLimitExceededError", "title": "…", "details": {…}, "code": "rate_limit_per_minute"}
    Our own paths under /api/v1:
        {"detail": …, "error": {"code": "…", "message": "…", "details": {…}}}
  DanadresseError reads both, so callers can branch on `err.code`.

Retries
  * 429 rate_limit_per_minute / rate_limit_per_visitor (Retry-After 1-60 s) and
    503 (a government register is temporarily unavailable) are retried after
    the Retry-After header.
  * 429 quota_exceeded is NEVER retried: a free account has used its monthly quota
    plus the grace buffer, or a paid account hit the budget cap it set. err.details
    has resets_at (ISO-8601 UTC), upgrade_url and reason. Refused calls are not
    metered, but retrying cannot succeed before resets_at.
"""
from __future__ import annotations

import os
import time
from collections.abc import Iterator
from typing import Any

import requests

DEFAULT_BASE_URL = "https://api.danadresse.dk"

# 429 codes that clear by themselves within a minute. Monthly limits
# (quota_exceeded, rate_limit_exceeded) are not here.
RETRYABLE_429 = {"rate_limit_per_minute", "rate_limit_per_visitor"}


class DanadresseError(Exception):
    """An error answer from the API (any status >= 400)."""

    def __init__(self, status: int, code: str | None, message: str,
                 details: Any = None, retry_after: float | None = None) -> None:
        super().__init__(f"{status} {code or 'error'}: {message}")
        self.status = status
        self.code = code
        self.message = message
        self.details = details
        self.retry_after = retry_after

    @classmethod
    def from_response(cls, resp: requests.Response) -> "DanadresseError":
        code: str | None = None
        message = resp.reason or "HTTP error"
        details: Any = None
        try:
            body = resp.json()
        except ValueError:
            body = None
        if isinstance(body, dict):
            if isinstance(body.get("error"), dict):          # /api/v1 shape
                err = body["error"]
                code = err.get("code")
                message = err.get("message") or message
                details = err.get("details")
            elif "type" in body or "title" in body:          # DAWA / RFC 7807 shape
                code = body.get("code")
                message = body.get("title") or message
                details = body.get("details")
            elif "detail" in body:                           # plain FastAPI fallback
                message = str(body["detail"])
        return cls(resp.status_code, code, message, details, _retry_after(resp))


def _retry_after(resp: requests.Response) -> float | None:
    value = resp.headers.get("Retry-After")
    if value is None:
        return None
    try:
        return max(0.0, float(value))
    except ValueError:
        return None


class DanadresseClient:
    def __init__(self, api_key: str, base_url: str = DEFAULT_BASE_URL, *,
                 timeout: float = 10.0, max_retries: int = 3,
                 session: requests.Session | None = None) -> None:
        if not api_key:
            raise ValueError("api_key is required")
        self.base_url = base_url.rstrip("/")
        self.timeout = timeout
        self.max_retries = max_retries
        self.session = session or requests.Session()
        self.session.headers.update({
            "X-Api-Key": api_key,
            "Accept": "application/json",
            "User-Agent": "danadresse-python-example/1.0",
        })
        # Rate-limit headers from the most recent response (X-RateLimit-*, and
        # X-Quota-Grace / X-Quota-Remaining while a free account is in its grace buffer).
        self.last_rate_limit: dict[str, str] = {}

    @classmethod
    def from_env(cls) -> "DanadresseClient":
        """Build a client from DANADRESSE_API_KEY (+ optional DANADRESSE_BASE_URL)."""
        key = os.environ.get("DANADRESSE_API_KEY", "").strip()
        if not key:
            raise SystemExit("DANADRESSE_API_KEY is not set. Create a key at "
                             "https://danadresse.dk/dashboard/keys and export it, e.g.\n"
                             "  export DANADRESSE_API_KEY=dawa_test_...")
        return cls(key, os.environ.get("DANADRESSE_BASE_URL") or DEFAULT_BASE_URL)

    # ------------------------------------------------------------------ transport

    def _request(self, method: str, path: str, *, params: dict | None = None,
                 json: Any = None) -> Any:
        url = self.base_url + path
        attempt = 0
        while True:
            try:
                resp = self.session.request(method, url, params=params, json=json,
                                            timeout=self.timeout)
            except (requests.ConnectionError, requests.Timeout):
                if attempt >= self.max_retries:
                    raise
                attempt += 1
                time.sleep(min(2 ** attempt, 30))
                continue

            self.last_rate_limit = {k: v for k, v in resp.headers.items()
                                    if k.lower().startswith(("x-ratelimit-", "x-quota-"))}
            if resp.status_code < 400:
                return resp.json()

            err = DanadresseError.from_response(resp)
            if attempt >= self.max_retries or not self._should_retry(err):
                raise err
            attempt += 1
            time.sleep(self._wait_seconds(err, resp, attempt))

    @staticmethod
    def _should_retry(err: DanadresseError) -> bool:
        if err.status == 429:
            return err.code in RETRYABLE_429       # never quota_exceeded
        return err.status in (502, 503, 504)

    @staticmethod
    def _wait_seconds(err: DanadresseError, resp: requests.Response, attempt: int) -> float:
        if err.retry_after is not None:
            return min(err.retry_after, 60.0)
        reset = resp.headers.get("X-RateLimit-Minute-Reset")
        if err.status == 429 and reset and reset.isdigit():
            return min(max(1.0, int(reset) - time.time()), 60.0)
        return min(2.0 ** attempt, 30.0)

    def get(self, path: str, **params: Any) -> Any:
        """GET any endpoint. None values are dropped from the query string."""
        return self._request("GET", path, params={k: v for k, v in params.items()
                                                  if v is not None})

    # ------------------------------------------------------------------ endpoints

    def autocomplete(self, q: str, *, type: str | None = None, per_side: int = 10,
                     postnr: str | None = None, kommunekode: str | None = None,
                     fuzzy: bool | None = None) -> list[dict]:
        """Suggestions for a partly typed address. Each item has tekst,
        forslagstekst, caretpos, type and data (with data.id)."""
        return self.get("/autocomplete", q=q, type=type, per_side=per_side,
                        postnr=postnr, kommunekode=kommunekode,
                        fuzzy=None if fuzzy is None else str(fuzzy).lower())

    def get_adresse(self, adresse_id: str) -> dict:
        """One address (with floor/door) by its DAR id."""
        return self.get(f"/adresser/{adresse_id}")

    def datavask(self, betegnelse: str) -> dict:
        """Match a free-text address. Returns {"kategori": "A"|"B"|"C",
        "resultater": [{adresse, aktueladresse, vaskeresultat}, ...]}. The category
        is only at the top level (no score). A = exact, B = exactly one safe match
        with small spelling differences, C = uncertain (let the user pick)."""
        return self.get("/datavask/adresser", betegnelse=betegnelse)

    def reverse(self, x: float, y: float, *, srid: int | None = None) -> dict:
        """Nearest access address for a coordinate. x = longitude, y = latitude
        (WGS84) unless srid=25832."""
        return self.get("/adgangsadresser/reverse", x=x, y=y, srid=srid)

    def iter_adresser(self, *, per_side: int = 100, max_pages: int | None = None,
                      **filters: Any) -> Iterator[dict]:
        """Yield every address matching `filters`, one page at a time.

        There is no total-count header: keep asking for the next `side` until a
        page comes back with fewer than `per_side` rows."""
        side = 1
        while True:
            page = self.get("/adresser", side=side, per_side=per_side, **filters)
            yield from page
            if len(page) < per_side:
                return
            if max_pages is not None and side >= max_pages:
                return
            side += 1
