package identity

import (
	"crypto/x509"
	"errors"
	"fmt"
	"strings"

	"vogo-agent-client/protocol"
)

// Agent 是一个 Agent 实例的完整身份。Server 把这五项一起写进客户端证书，接入、续期和每条连接都用同一份。
type Agent struct {
	TenantID    string
	Environment string
	MachineID   string
	Type        string
	ID          string
}

// Validate 检查五项都有值，且编号符合 Server 对请求头的要求。
func (a Agent) Validate() error {
	if strings.TrimSpace(a.TenantID) == "" {
		return errors.New("agent tenant ID is required")
	}
	if strings.TrimSpace(a.Environment) == "" {
		return errors.New("agent environment is required")
	}
	if !prefixPattern.MatchString(a.Type) {
		return errors.New("agent type is invalid")
	}
	if err := protocol.ValidateAgentID(a.MachineID); err != nil {
		return fmt.Errorf("invalid machine ID: %w", err)
	}
	return protocol.ValidateAgentID(a.ID)
}

// MatchesCertificate 判断证书的 SPIFFE 身份是不是这个 Agent。
func (a Agent) MatchesCertificate(certificate *x509.Certificate) bool {
	if certificate == nil || a.Validate() != nil {
		return false
	}
	want := "/tenant/" + a.TenantID + "/environment/" + a.Environment + "/machine/" + a.MachineID + "/agent/" + a.Type + "/" + a.ID
	for _, uri := range certificate.URIs {
		if uri != nil && uri.Scheme == "spiffe" && uri.Host == "vogo" && uri.Path == want {
			return true
		}
	}
	return false
}
