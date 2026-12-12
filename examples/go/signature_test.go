package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testSecret = "whsec_example_not_a_real_secret"

var testBody = []byte(`{"entity":"adresse","sekvensnummer":123456,"count":1,` +
	`"changes":["0a3f50ae-b4ee-32b8-e044-0003ba298018"],"timestamp":"2026-10-15T08:00:00Z"}`)

func sign(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerifySignature(t *testing.T) {
	good := sign(testSecret, testBody)
	tampered := []byte(strings.Replace(string(testBody), "123456", "123457", 1))

	cases := []struct {
		name   string
		secret string
		body   []byte
		header string
		want   bool
	}{
		{"valid", testSecret, testBody, good, true},
		{"uppercase hex and whitespace", testSecret, testBody, " " + strings.ToUpper(good) + "\n", true},
		{"tampered body", testSecret, tampered, good, false},
		{"wrong secret", testSecret, testBody, sign("another-secret", testBody), false},
		{"missing header", testSecret, testBody, "", false},
		{"malformed header", testSecret, testBody, "zz", false},
		{"short header", testSecret, testBody, good[:10], false},
		{"empty secret", "", testBody, sign("", testBody), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := VerifySignature(tc.secret, tc.body, tc.header); got != tc.want {
				t.Fatalf("VerifySignature = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestReencodedJSONDoesNotMatch(t *testing.T) {
	var v map[string]any
	if err := json.Unmarshal(testBody, &v); err != nil {
		t.Fatal(err)
	}
	reencoded, _ := json.MarshalIndent(v, "", " ")
	if VerifySignature(testSecret, reencoded, sign(testSecret, testBody)) {
		t.Fatal("re-encoded JSON must not verify; always check the raw body")
	}
}

func TestWebhookHandler(t *testing.T) {
	got := make(chan WebhookEvent, 1)
	h := WebhookHandler(testSecret, func(e WebhookEvent) { got <- e })

	post := func(sig string) int {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/danadresse", strings.NewReader(string(testBody)))
		req.Header.Set("X-Danadresse-Signature", sig)
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec.Code
	}

	if code := post(sign("wrong", testBody)); code != http.StatusUnauthorized {
		t.Fatalf("bad signature: status %d, want 401", code)
	}
	if code := post(sign(testSecret, testBody)); code != http.StatusOK {
		t.Fatalf("good signature: status %d, want 200", code)
	}
	evt := <-got
	if evt.Entity != "adresse" || evt.Sekvensnummer != 123456 || len(evt.Changes) != 1 {
		t.Fatalf("unexpected event %+v", evt)
	}
}
