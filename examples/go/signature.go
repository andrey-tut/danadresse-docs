package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// VerifySignature reports whether signatureHeader is the hex HMAC-SHA256 of rawBody
// under secret. Pass the body bytes exactly as received; re-encoded JSON will not match.
func VerifySignature(secret string, rawBody []byte, signatureHeader string) bool {
	sig := strings.TrimSpace(signatureHeader)
	if secret == "" || sig == "" {
		return false
	}
	given, err := hex.DecodeString(sig) // accepts upper- and lower-case hex
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(rawBody)
	return hmac.Equal(mac.Sum(nil), given) // constant time
}

// WebhookEvent is the JSON body of a delivery.
type WebhookEvent struct {
	Entity        string   `json:"entity"`
	Sekvensnummer int64    `json:"sekvensnummer"`
	Count         int      `json:"count"`
	Changes       []string `json:"changes"`
	Timestamp     string   `json:"timestamp"`
}

// WebhookHandler verifies X-Danadresse-Signature, answers 200 at once and hands the
// event to handle in a goroutine (the sender waits 6 s and does not retry).
// handle should skip a sekvensnummer it has already processed and, on a gap,
// re-pull /replikering/<entitet>/haendelser?sekvensnummerfra=<last>.
func WebhookHandler(secret string, handle func(WebhookEvent)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		if !VerifySignature(secret, raw, r.Header.Get("X-Danadresse-Signature")) {
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}
		var evt WebhookEvent
		if err := json.Unmarshal(raw, &evt); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
		go handle(evt)
	}
}
