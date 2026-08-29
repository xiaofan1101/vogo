package agentmanager

import (
	"strings"
	"testing"
)

func TestEncryptedAgentManagerReadPathsPersistLazyKeyRotation(t *testing.T) {
	tests := []struct {
		file     string
		required []string
	}{
		{
			file: "gateway_certificate.go",
			required: []string{
				"openGatewayCertificateRecordWithRotation", "needsRotation", "gatewayRecordRotator",
			},
		},
		{
			file: "enrollment.go",
			required: []string{
				"needsRotation", "agentsecret.EncryptWithKeyring", "PrivateKeyCiphertext: gjson.New(rotated)",
			},
		},
		{
			file: "package.go",
			required: []string{
				"needsRotation", "agentsecret.EncryptWithKeyring", "PrivateKeyCiphertext: gjson.New(rotated)",
			},
		},
		{
			file: "admin_diagnostic.go",
			required: []string{
				"rotateConfigurationSecretSettings", "Data(do.AgentConfiguration{Settings: row.Settings}).Update()",
			},
		},
	}
	for _, tt := range tests {
		source := mustReadAgentManagerSource(t, tt.file)
		for _, required := range tt.required {
			if !strings.Contains(source, required) {
				t.Errorf("%s does not persist lazy key rotation; missing %q", tt.file, required)
			}
		}
	}
}
