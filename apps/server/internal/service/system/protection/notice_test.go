package protection

import (
	"context"
	"testing"

	"vogo/internal/library/i18n"
	"vogo/internal/service/notification/inbox"
)

func TestPlatformResetMessageKeepsCallerParams(t *testing.T) {
	template := inbox.SystemText{Params: i18n.Params{"mfaCleared": "cleared"}}
	c := change{platform: &template}
	first := message(context.Background(), 1, passwordReset, c, "09:00")
	second := message(context.Background(), 2, passwordReset, c, "10:00")
	if _, ok := template.Params["time"]; ok {
		t.Fatal("platform reset modified the caller's template")
	}
	if first.Params["time"] != "09:00" || second.Params["time"] != "10:00" || first.Params["mfaCleared"] != "cleared" {
		t.Fatal("each recipient should keep the original details and its own reset time")
	}
}
