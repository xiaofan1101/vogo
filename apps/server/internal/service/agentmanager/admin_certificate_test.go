package agentmanager

import (
	"os"
	"strings"
	"testing"
)

func TestCertificateAuthorityReferenceErrorIsActionable(t *testing.T) {
	tests := []struct {
		name                  string
		enabledConfigurations int
		enabledCertificates   int
		want                  []string
	}{
		{name: "unused", want: nil},
		{name: "configuration", enabledConfigurations: 1, want: []string{"Agent 配置", "切换", "停用"}},
		{name: "certificate", enabledCertificates: 1, want: []string{"Agent 节点证书", "吊销"}},
		{name: "both", enabledConfigurations: 1, enabledCertificates: 1, want: []string{"Agent 配置", "Agent 节点证书", "吊销"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := certificateAuthorityReferenceError(tt.enabledConfigurations, tt.enabledCertificates)
			if len(tt.want) == 0 {
				if err != nil {
					t.Fatalf("unused CA returned error: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("referenced CA was accepted")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error %q is not actionable; missing %q", err, want)
				}
			}
		})
	}
}

func TestCertificateAuthorityDeactivateAndDeleteShareRowLockGuard(t *testing.T) {
	certificateSource := mustReadAgentManagerSource(t, "admin_certificate.go")
	for _, functionName := range []string{"CertificateAuthorityUpdate", "CertificateAuthorityStatus", "CertificateAuthorityDelete"} {
		body := agentManagerFunctionSource(t, certificateSource, functionName)
		lockIndex := strings.Index(body, ".LockUpdate().Scan(")
		guardIndex := strings.Index(body, "ensureCertificateAuthorityCanDeactivate(")
		updateIndex := strings.LastIndex(body, ".Update()")
		if lockIndex < 0 || guardIndex < 0 || updateIndex < 0 || lockIndex >= guardIndex || guardIndex >= updateIndex {
			t.Fatalf("%s must lock the CA row, check references, then mutate it in one transaction", functionName)
		}
	}

	guard := agentManagerFunctionSource(t, certificateSource, "ensureCertificateAuthorityCanDeactivate")
	for _, required := range []string{
		"dao.AgentConfiguration.Table()",
		"dao.AgentNodeCertificate.Table()",
		"certificateAuthorityIDSetting",
		`Status: "enabled"`,
	} {
		if !strings.Contains(guard, required) {
			t.Fatalf("CA reference guard is missing %q", required)
		}
	}
	if strings.Contains(guard, `Where("deleted_at IS NULL")`) {
		t.Fatal("CA reference guard must rely on GoFrame automatic soft-delete scoping")
	}

	configurationSource := mustReadAgentManagerSource(t, "admin_environment.go")
	configurationSave := agentManagerFunctionSource(t, configurationSource, "ConfigurationUpdate")
	if !strings.Contains(configurationSave, "LockUpdate().Scan(&authority)") {
		t.Fatal("Agent configuration binding must lock the enabled CA row to serialize with CA deactivation")
	}

	enrollmentSource := mustReadAgentManagerSource(t, "enrollment.go")
	if !strings.Contains(enrollmentSource, "LockUpdate().Scan(&authority)") {
		t.Fatal("Agent certificate issuance must lock the enabled CA row to serialize with CA deactivation")
	}
}

func mustReadAgentManagerSource(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func agentManagerFunctionSource(t *testing.T, source, name string) string {
	t.Helper()
	start := strings.Index(source, "func ")
	for start >= 0 {
		remaining := source[start:]
		brace := strings.Index(remaining, "{")
		if brace < 0 {
			break
		}
		signature := remaining[:brace]
		if strings.Contains(signature, name+"(") {
			depth := 0
			for index := brace; index < len(remaining); index++ {
				switch remaining[index] {
				case '{':
					depth++
				case '}':
					depth--
					if depth == 0 {
						return remaining[:index+1]
					}
				}
			}
		}
		next := strings.Index(remaining[len("func "):], "func ")
		if next < 0 {
			break
		}
		start += len("func ") + next
	}
	t.Fatalf("function %s not found", name)
	return ""
}
