package logforward

import (
	"errors"
	"testing"

	"vogo/internal/library/inputerror"
)

func TestLogDeliveryDoesNotExposeResolverDiagnostics(t *testing.T) {
	err := sendFailed(t.Context(), errors.New("lookup target.example on 192.0.2.5:53: timeout"))
	message, ok := inputerror.Message(err)
	if !ok || message.Key != "logforward.send_failed" || len(message.Params) != 0 {
		t.Fatal("test delivery must return a localized error without network diagnostics")
	}
}
