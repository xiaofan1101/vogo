package protocol

import (
	"errors"
	"regexp"
)

var agentIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

// ValidateAgentID keeps the client-side identity contract identical to the
// value accepted by the Server's WebSocket headers and connection registry.
func ValidateAgentID(agentID string) error {
	if !agentIDPattern.MatchString(agentID) {
		return errors.New("Agent ID must match ^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$")
	}
	return nil
}
