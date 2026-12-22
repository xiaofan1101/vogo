package client

import (
	"testing"

	"vogo-agent-client/transport"
)

func TestRequestMessageTypesAreNotMistakenForResponses(t *testing.T) {
	for _, messageType := range []string{
		messageReportRegister, messageReportHeartbeat, messageTaskPoll, messageReportStart, messageReportRenew,
		messageLogAppend, messageReportComplete,
	} {
		if transport.IsResponseType(messageType) {
			t.Fatalf("request type %q ends with the response suffix, so the transport refuses to send it", messageType)
		}
	}
}
