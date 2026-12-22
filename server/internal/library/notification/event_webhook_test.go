package notification

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type eventRoundTrip func(*http.Request) (*http.Response, error)

func (f eventRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEventWebhookOutcomes(t *testing.T) {
	webhook := EventWebhook{Endpoint: "https://example.com/notify", Token: "fixture-token", Secret: "fixture-secret"}
	for _, outcome := range []struct {
		code   int
		status string
		lost   bool
	}{{200, "sent", false}, {400, "failed", false}, {503, "unknown", false}, {0, "unknown", true}} {
		client := &http.Client{Transport: eventRoundTrip(func(r *http.Request) (*http.Response, error) {
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			if r.Method != "POST" || r.Header.Get("Idempotency-Key") != "notification-1-1" || payload["title"] != "标题" || payload["content"] != "正文" {
				t.Fatalf("incorrect request: %v", payload)
			}
			if r.Header.Get("Authorization") != "Bearer "+webhook.Token || !strings.HasPrefix(r.Header.Get("X-Vogo-Signature"), "sha256=") {
				t.Fatal("missing webhook auth")
			}
			if outcome.lost {
				return nil, errors.New("lost acknowledgement with secret")
			}
			return &http.Response{StatusCode: outcome.code, Body: io.NopCloser(strings.NewReader(`{}`)), Header: http.Header{}}, nil
		})}
		status, err := sendEvent(context.Background(), client, webhook, "notification-1-1", "标题", "正文", time.Unix(1700000000, 0))
		if status != outcome.status {
			t.Fatalf("%d: got %s want %s (%v)", outcome.code, status, outcome.status, err)
		}
		if err != nil && strings.Contains(err.Error(), "fixture") {
			t.Fatal("secret leak")
		}
	}
}

func TestEventWebhookRejectsUnsafeConfigurationAndOversize(t *testing.T) {
	for _, webhook := range []EventWebhook{{Endpoint: "https://127.0.0.1/private"}, {Endpoint: "http://example.com/a"}, {Endpoint: "https://example.com/a", Token: "a\r\nb"}} {
		if ValidateEventWebhook(webhook) == nil {
			t.Fatalf("accepted unsafe %+v", webhook)
		}
	}
	if ValidateEventContent("标题", strings.Repeat("字", 7000)) == nil {
		t.Fatal("accepted overlong content")
	}
}
