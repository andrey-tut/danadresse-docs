package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// DefaultBaseURL is used when DANADRESSE_BASE_URL is not set.
const DefaultBaseURL = "https://api.danadresse.dk"

// 429 codes that clear by themselves within a minute (Retry-After 1-60 s). Monthly
// limits are NOT here: quota_exceeded means a free account used its monthly quota plus
// the grace buffer, or a paid account hit its budget cap. Details then has resets_at,
// upgrade_url and reason; retrying cannot succeed before resets_at.
var retryable429 = map[string]bool{
	"rate_limit_per_minute":  true,
	"rate_limit_per_visitor": true,
}

// APIError is any answer with status >= 400. It reads both error shapes:
//
//	DAWA-compatible paths: {"type","title","details","code"}
//	/api/v1 paths:         {"detail", "error": {"code","message","details"}}
type APIError struct {
	Status     int
	Code       string
	Message    string
	Details    json.RawMessage
	RetryAfter time.Duration // -1 when the response had no Retry-After header
}

func (e *APIError) Error() string {
	code := e.Code
	if code == "" {
		code = "error"
	}
	return fmt.Sprintf("%d %s: %s", e.Status, code, e.Message)
}

func parseAPIError(resp *http.Response, body []byte) *APIError {
	e := &APIError{Status: resp.StatusCode, Message: resp.Status, RetryAfter: -1}

	var raw map[string]json.RawMessage
	if json.Unmarshal(body, &raw) == nil {
		if errRaw, ok := raw["error"]; ok { // /api/v1 shape
			var env struct {
				Code    string          `json:"code"`
				Message string          `json:"message"`
				Details json.RawMessage `json:"details"`
			}
			if json.Unmarshal(errRaw, &env) == nil {
				e.Code, e.Details = env.Code, env.Details
				if env.Message != "" {
					e.Message = env.Message
				}
			}
		} else if _, hasType := raw["type"]; hasType || raw["title"] != nil { // DAWA shape
			var p struct {
				Code    string          `json:"code"`
				Title   string          `json:"title"`
				Details json.RawMessage `json:"details"`
			}
			if json.Unmarshal(body, &p) == nil {
				e.Code, e.Details = p.Code, p.Details
				if p.Title != "" {
					e.Message = p.Title
				}
			}
		} else if d, ok := raw["detail"]; ok {
			e.Message = strings.Trim(string(d), `"`)
		}
	}

	if v := resp.Header.Get("Retry-After"); v != "" {
		if s, err := strconv.ParseFloat(v, 64); err == nil && s >= 0 {
			e.RetryAfter = time.Duration(s * float64(time.Second))
		}
	}
	return e
}

// Client is a small Danadresse API client. Safe for concurrent use, except for
// LastRateLimit, which holds the X-RateLimit-* headers of the most recent response.
type Client struct {
	BaseURL       string
	APIKey        string
	HTTP          *http.Client
	MaxRetries    int
	LastRateLimit http.Header
}

func NewClient(apiKey, baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		APIKey:     apiKey,
		HTTP:       &http.Client{Timeout: 10 * time.Second},
		MaxRetries: 3,
	}
}

// NewClientFromEnv reads DANADRESSE_API_KEY and the optional DANADRESSE_BASE_URL.
func NewClientFromEnv() (*Client, error) {
	key := strings.TrimSpace(os.Getenv("DANADRESSE_API_KEY"))
	if key == "" {
		return nil, fmt.Errorf("DANADRESSE_API_KEY is not set. Create a key at " +
			"https://danadresse.dk/dashboard/keys and export it, e.g.\n" +
			"  export DANADRESSE_API_KEY=dawa_test_...")
	}
	return NewClient(key, os.Getenv("DANADRESSE_BASE_URL")), nil
}

// Get calls any GET endpoint and decodes the JSON answer into out.
func (c *Client) Get(ctx context.Context, path string, params url.Values, out any) error {
	u := c.BaseURL + path
	if len(params) > 0 {
		u += "?" + params.Encode()
	}

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("X-Api-Key", c.APIKey)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "danadresse-go-example/1.0")

		resp, err := c.HTTP.Do(req)
		if err != nil { // network error or timeout
			if attempt >= c.MaxRetries || ctx.Err() != nil {
				return err
			}
			if err := sleep(ctx, backoff(attempt+1)); err != nil {
				return err
			}
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}

		c.LastRateLimit = http.Header{}
		for k, v := range resp.Header {
			// X-Quota-Grace / X-Quota-Remaining appear while a free account uses its grace buffer
			if lk := strings.ToLower(k); strings.HasPrefix(lk, "x-ratelimit-") || strings.HasPrefix(lk, "x-quota-") {
				c.LastRateLimit[k] = v
			}
		}
		if resp.StatusCode < 400 {
			return json.Unmarshal(body, out)
		}

		apiErr := parseAPIError(resp, body)
		retry := retryable429[apiErr.Code]
		if resp.StatusCode != http.StatusTooManyRequests {
			retry = resp.StatusCode == 502 || resp.StatusCode == 503 || resp.StatusCode == 504
		}
		if !retry || attempt >= c.MaxRetries {
			return apiErr
		}
		if err := sleep(ctx, waitTime(apiErr, resp.Header, attempt+1)); err != nil {
			return err
		}
	}
}

func waitTime(e *APIError, h http.Header, attempt int) time.Duration {
	const maxWait = 60 * time.Second
	if e.RetryAfter >= 0 {
		return min(e.RetryAfter, maxWait)
	}
	if e.Status == http.StatusTooManyRequests {
		if reset, err := strconv.ParseInt(h.Get("X-RateLimit-Minute-Reset"), 10, 64); err == nil {
			secs := reset - time.Now().Unix()
			return time.Duration(max(1, min(secs, 60))) * time.Second
		}
	}
	return backoff(attempt)
}

func backoff(attempt int) time.Duration {
	d := time.Second
	for i := 0; i < attempt && d < 30*time.Second; i++ {
		d *= 2
	}
	return min(d, 30*time.Second)
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// ---------------------------------------------------------------------------- endpoints
// The structs hold only the fields this example reads; encoding/json ignores the rest.

type Suggestion struct {
	Type          string `json:"type"`
	Tekst         string `json:"tekst"`
	Forslagstekst string `json:"forslagstekst"`
	Caretpos      int    `json:"caretpos"`
	Data          struct {
		ID string `json:"id"`
	} `json:"data"`
}

type Adresse struct {
	ID                string `json:"id"`
	Adressebetegnelse string `json:"adressebetegnelse"`
	Adgangsadresse    struct {
		ID string `json:"id"`
	} `json:"adgangsadresse"`
}

type DatavaskAdresse struct {
	ID               string  `json:"id"`
	Vejnavn          string  `json:"vejnavn"`
	Husnr            string  `json:"husnr"`
	Etage            *string `json:"etage"`
	Door             *string `json:"dør"`
	Postnr           string  `json:"postnr"`
	Postnrnavn       string  `json:"postnrnavn"`
	Adgangsadresseid string  `json:"adgangsadresseid"`
}

type DatavaskResult struct {
	// Only at the top level (no score). A = exact, B = one safe match with small
	// spelling differences, C = uncertain: let the user pick.
	Kategori   string `json:"kategori"`
	Resultater []struct {
		Adresse       DatavaskAdresse  `json:"adresse"`
		Aktueladresse *DatavaskAdresse `json:"aktueladresse"`
		Vaskeresultat struct {
			Afstand int `json:"afstand"` // 0 = exact
		} `json:"vaskeresultat"`
	} `json:"resultater"`
}

type ReverseResult struct {
	ID                string `json:"id"`
	Adressebetegnelse string `json:"adressebetegnelse"`
	Postnummer        struct {
		Nr   string `json:"nr"`
		Navn string `json:"navn"`
	} `json:"postnummer"`
}

// Autocomplete returns suggestions for a partly typed address.
func (c *Client) Autocomplete(ctx context.Context, q string, perSide int) ([]Suggestion, error) {
	var out []Suggestion
	err := c.Get(ctx, "/autocomplete", url.Values{"q": {q}, "per_side": {strconv.Itoa(perSide)}}, &out)
	return out, err
}

// GetAdresse returns one address (with floor/door) by id.
func (c *Client) GetAdresse(ctx context.Context, id string) (*Adresse, error) {
	var out Adresse
	if err := c.Get(ctx, "/adresser/"+url.PathEscape(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Datavask matches a free-text address. Kategori C: ask the user before saving.
func (c *Client) Datavask(ctx context.Context, betegnelse string) (*DatavaskResult, error) {
	var out DatavaskResult
	if err := c.Get(ctx, "/datavask/adresser", url.Values{"betegnelse": {betegnelse}}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Reverse returns the nearest access address. x = longitude, y = latitude (WGS84).
func (c *Client) Reverse(ctx context.Context, x, y float64) (*ReverseResult, error) {
	var out ReverseResult
	params := url.Values{
		"x": {strconv.FormatFloat(x, 'f', -1, 64)},
		"y": {strconv.FormatFloat(y, 'f', -1, 64)},
	}
	if err := c.Get(ctx, "/adgangsadresser/reverse", params, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// EachAdresse pages through /adresser and calls fn for every row. There is no
// total-count header: it stops when a page has fewer rows than perSide, after
// maxPages pages (0 = no limit), or when fn returns an error.
func (c *Client) EachAdresse(ctx context.Context, filters url.Values, perSide, maxPages int,
	fn func(row map[string]any) error) error {
	for side := 1; maxPages == 0 || side <= maxPages; side++ {
		params := url.Values{}
		for k, v := range filters {
			params[k] = v
		}
		params.Set("side", strconv.Itoa(side))
		params.Set("per_side", strconv.Itoa(perSide))

		var page []map[string]any
		if err := c.Get(ctx, "/adresser", params, &page); err != nil {
			return err
		}
		for _, row := range page {
			if err := fn(row); err != nil {
				return err
			}
		}
		if len(page) < perSide {
			return nil
		}
	}
	return nil
}
