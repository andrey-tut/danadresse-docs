// Command danadresse-examples calls the Danadresse API with the standard library only.
//
//	export DANADRESSE_API_KEY=dawa_test_...
//	go run .                                         # autocomplete, adresse, datavask, reverse
//	go run . autocomplete "Rådhuspladsen 1"
//	go run . adresse 0a3f50ae-b4ee-32b8-e044-0003ba298018
//	go run . datavask "Strandvejen 100, 2900 Hellerup"
//	go run . reverse 12.5683 55.6761
//	go run . list 2900
//	DANADRESSE_WEBHOOK_SECRET=... go run . webhook   # webhook receiver on :8080
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	args := os.Args[1:]
	cmd := "all"
	if len(args) > 0 {
		cmd = args[0]
	}
	arg := func(i int, fallback string) string {
		if len(args) > i {
			return args[i]
		}
		return fallback
	}

	if cmd == "webhook" {
		os.Exit(serveWebhook())
	}

	switch cmd {
	case "all", "autocomplete", "adresse", "datavask", "reverse", "list":
	default:
		fmt.Fprintf(os.Stderr, "Unknown command %q. Use one of: all, autocomplete, adresse, datavask, reverse, list, webhook\n", cmd)
		os.Exit(2)
	}

	client, err := NewClientFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	err = run(ctx, client, cmd, arg)
	cancel()
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			fmt.Fprintf(os.Stderr, "API error %d (%s): %s\n", apiErr.Status, apiErr.Code, apiErr.Message)
			if apiErr.Code == "quota_exceeded" {
				var d struct {
					ResetsAt   string `json:"resets_at"`
					Reason     string `json:"reason"`
					UpgradeURL string `json:"upgrade_url"`
				}
				_ = json.Unmarshal(apiErr.Details, &d)
				fmt.Fprintf(os.Stderr, "Refused until %s (%s). Upgrade or change the budget cap: %s\n",
					d.ResetsAt, d.Reason, d.UpgradeURL)
			}
		} else {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, c *Client, cmd string, arg func(int, string) string) error {
	all := cmd == "all"

	if all || cmd == "autocomplete" {
		fmt.Println("== autocomplete")
		hits, err := c.Autocomplete(ctx, arg(1, "Rådhuspladsen 1"), 5)
		if err != nil {
			return err
		}
		for _, s := range hits {
			fmt.Printf("%-15s %-50s id=%s\n", s.Type, s.Forslagstekst, s.Data.ID)
		}
	}

	if all || cmd == "adresse" {
		fmt.Println("== adresse")
		a, err := c.GetAdresse(ctx, arg(1, "0a3f50ae-b4ee-32b8-e044-0003ba298018"))
		if err != nil {
			return err
		}
		fmt.Println(a.Adressebetegnelse)
		fmt.Println("  adgangsadresse:", a.Adgangsadresse.ID)
	}

	if all || cmd == "datavask" {
		fmt.Println("== datavask")
		res, err := c.Datavask(ctx, arg(1, "Strandvejen 100, 2900 Hellerup"))
		if err != nil {
			return err
		}
		fmt.Println("kategori:", res.Kategori)
		for i, r := range res.Resultater {
			if i == 3 {
				break
			}
			a := r.Adresse
			if r.Aktueladresse != nil {
				a = *r.Aktueladresse
			}
			fmt.Printf("  %s %s, %s %s  id=%s  afstand=%d\n", a.Vejnavn, a.Husnr, a.Postnr, a.Postnrnavn, a.ID,
				r.Vaskeresultat.Afstand)
		}
		if res.Kategori == "B" {
			fmt.Println("  One safe match with small spelling differences: save it with the official text.")
		}
		if res.Kategori == "C" {
			fmt.Println("  Uncertain match: let the user pick a candidate before saving.")
		}
	}

	if all || cmd == "reverse" {
		fmt.Println("== reverse")
		x, err := strconv.ParseFloat(arg(1, "12.5683"), 64)
		if err != nil {
			return fmt.Errorf("x: %w", err)
		}
		y, err := strconv.ParseFloat(arg(2, "55.6761"), 64)
		if err != nil {
			return fmt.Errorf("y: %w", err)
		}
		a, err := c.Reverse(ctx, x, y)
		if err != nil {
			return err
		}
		fmt.Printf("%s  id=%s\n", a.Adressebetegnelse, a.ID)
	}

	if cmd == "list" {
		n := 0
		filters := url.Values{"postnr": {arg(1, "2900")}, "struktur": {"mini"}}
		err := c.EachAdresse(ctx, filters, 100, 2, func(row map[string]any) error {
			n++
			if n <= 5 {
				if b, ok := row["betegnelse"].(string); ok {
					fmt.Println(" ", b)
				} else {
					fmt.Println(" ", row["id"])
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		fmt.Printf("%d addresses read\n", n)
		fmt.Println("rate limit headers:", c.LastRateLimit)
	}
	return nil
}

func serveWebhook() int {
	secret := strings.TrimSpace(os.Getenv("DANADRESSE_WEBHOOK_SECRET"))
	if secret == "" {
		fmt.Fprintln(os.Stderr, `DANADRESSE_WEBHOOK_SECRET is not set. Use the "secret" value returned when `+
			`you created the webhook (POST /api/v1/webhooks).`)
		return 2
	}
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	mux := http.NewServeMux()
	mux.Handle("/webhooks/danadresse", WebhookHandler(secret, func(e WebhookEvent) {
		// Real work: skip already-seen sekvensnummer, then fetch each changed id.
		log.Printf("%s #%d: %d changed", e.Entity, e.Sekvensnummer, e.Count)
	}))
	srv := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("listening on http://0.0.0.0:%s/webhooks/danadresse", port)
	if err := srv.ListenAndServe(); err != nil {
		log.Print(err)
		return 1
	}
	return 0
}
