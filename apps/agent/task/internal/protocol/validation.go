package protocol

import (
	"errors"
	"strings"

	clientprotocol "vogo-agent-client/protocol"
)

const (
	MaxAgentLabels          = 64
	MaxAgentCapabilities    = 32
	MaxAgentLabelKeyBytes   = 128
	MaxAgentLabelValueBytes = 512
)

func ValidateAgentID(agentID string) error {
	return clientprotocol.ValidateAgentID(agentID)
}

// ValidateRegistrationMetadata keeps local configuration and Manager options
// within the public Agent registration protocol bounds.
func ValidateRegistrationMetadata(labels map[string]string, capabilities []string) error {
	if len(labels) > MaxAgentLabels {
		return errors.New("agent labels exceed the registration limit")
	}
	for key, value := range labels {
		if strings.TrimSpace(key) == "" || len([]byte(key)) > MaxAgentLabelKeyBytes || len([]byte(value)) > MaxAgentLabelValueBytes {
			return errors.New("agent label key or value exceeds the registration limit")
		}
	}
	if len(capabilities) > MaxAgentCapabilities {
		return errors.New("agent capabilities exceed the registration limit")
	}
	for _, capability := range capabilities {
		if strings.TrimSpace(capability) == "" {
			return errors.New("agent capability must not be empty")
		}
	}
	return nil
}
