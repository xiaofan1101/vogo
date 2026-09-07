package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type notificationSMSTransport func(*http.Request) (*http.Response, error)

func (f notificationSMSTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNotificationSMSGatewayProtocolAndOutcomes(t *testing.T) {
	for _, test := range []struct {
		name           string
		status         int
		body           string
		transportError bool
		unknown        bool
	}{
		{"accepted", 200, `{"messageId":"fixture-id"}`, false, false},
		{"rejected", 400, `{}`, false, false},
		{"server-failure", 503, `{}`, false, true},
		{"malformed-ack", 200, `broken`, false, true},
		{"lost-ack", 0, ``, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			called := 0
			client := &http.Client{Transport: notificationSMSTransport(func(r *http.Request) (*http.Response, error) {
				called++
				if r.Method != "POST" || r.URL.String() != "https://gateway.example.invalid/send" || r.Header.Get("Authorization") != "Bearer fixture-secret" || r.Header.Get("Idempotency-Key") != "sms-notification-123-1" {
					t.Fatal("wrong gateway request")
				}
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Fatal(err)
				}
				if payload["phone"] != "13800000000" || payload["templateCode"] != "notice" || payload["content"] != "fixture content" {
					t.Fatal("wrong SMS payload")
				}
				if test.transportError {
					return nil, errors.New("simulated transport failure")
				}
				return &http.Response{StatusCode: test.status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(test.body)), Request: r}, nil
			})}
			id, err := sendSMSHTTPRequest(context.Background(), client, smsPreparedSend{RequestID: "notification-123-1", TemplateCode: "notice", Content: "fixture content"}, "13800000000", "https://gateway.example.invalid/send", "fixture-secret")
			if called != 1 {
				t.Fatal("gateway was not called exactly once")
			}
			if test.name == "accepted" {
				if err != nil || id != "fixture-id" {
					t.Fatal("gateway acknowledgement lost")
				}
			} else if err == nil {
				t.Fatal("failure reported as success")
			}
			if smsDeliveryOutcomeUnknown(err) != test.unknown {
				t.Fatalf("wrong outcome: %v", err)
			}
		})
	}
}
