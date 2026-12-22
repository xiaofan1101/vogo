package notification

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
)

type simulationTransport func(*http.Request) (*http.Response, error)

func (f simulationTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// SimulateEvent executes the real encoder/acknowledgement path with an in-memory
// transport and fixture credentials. It cannot reach DNS, a socket or a supplier.
func SimulateEvent(ctx context.Context, title, content, outcome string) (string, string, error) {
	request := ""
	client := &http.Client{Transport: simulationTransport(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		var data map[string]any
		_ = json.Unmarshal(body, &data)
		raw, _ := json.MarshalIndent(data, "", "  ")
		request = string(raw)
		if outcome == "timeout" {
			return nil, gerror.New("simulated lost acknowledgement")
		}
		status := http.StatusOK
		if outcome == "rejected" {
			status = http.StatusBadRequest
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
	})}
	webhook := EventWebhook{Endpoint: "https://example.invalid/notification", Token: "simulation", Secret: "simulation"}
	status, err := sendEvent(ctx, client, webhook, "notification-simulation", title, content, time.Unix(1700000000, 0))
	if request == "" {
		return "", "", err
	}
	return status, request, nil
}
