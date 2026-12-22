package agentmanager

import (
	"context"
	"crypto/x509"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	agentmodel "vogo/internal/model/agentmanager"
)

type trustedCertificateRow struct {
	CertificatePem string    `json:"certificate_pem"`
	NotBefore      time.Time `json:"not_before"`
	NotAfter       time.Time `json:"not_after"`
}

func (s *Service) verifyClientCertificate(ctx context.Context, identity agentmodel.Identity, certificate *x509.Certificate) error {
	if certificate == nil {
		return publicAuthError("agent.client_certificate_missing")
	}
	fingerprint := certificateFingerprint(certificate)
	row, err := s.loadTrustedCertificate(ctx, identity, fingerprint)
	if err != nil {
		return err
	}
	root, _, err := parseCACertificate(row.CertificatePem)
	if err != nil {
		return publicAuthError("agent.agent_ca_invalid")
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	if _, err = certificate.Verify(x509.VerifyOptions{
		Roots: roots, CurrentTime: time.Now(), KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}); err != nil {
		return publicAuthError("agent.client_certificate_chain_invalid")
	}
	return nil
}

func (s *Service) verifyClientCertificateState(ctx context.Context, identity agentmodel.Identity) error {
	if strings.TrimSpace(identity.CertificateFingerprint) == "" {
		return publicAuthError("agent.client_certificate_status_invalid")
	}
	_, err := s.loadTrustedCertificate(ctx, identity, identity.CertificateFingerprint)
	return err
}

func (s *Service) loadTrustedCertificate(ctx context.Context, identity agentmodel.Identity, fingerprint string) (trustedCertificateRow, error) {
	var row trustedCertificateRow
	err := s.withTenant(ctx, identity.TenantId, func(txCtx context.Context, tx gdb.TX) error {
		return normalizeOptionalScan(tx.Ctx(txCtx).Raw(`
			SELECT ca.certificate_pem,nc.not_before,nc.not_after
			  FROM agent_node_certificate nc
			  JOIN agent_certificate_authority ca
			    ON ca.tenant_id=nc.tenant_id AND ca.id=nc.certificate_authority_id
			   AND ca.runtime_environment_id=nc.runtime_environment_id
			   AND ca.status='enabled' AND ca.deleted_at IS NULL
			  JOIN agent_node n
			    ON n.tenant_id=nc.tenant_id AND n.id=nc.node_id
			   AND n.runtime_environment_id=nc.runtime_environment_id
			   AND n.machine_id=$5 AND n.agent_type=$6 AND n.agent_id=$7
			   AND n.certificate_fingerprint=$4
			   AND n.status NOT IN ('pending','disabled','revoked') AND n.deleted_at IS NULL
			 WHERE nc.tenant_id=$1 AND nc.runtime_environment_id=$2 AND nc.node_id=$3
			   AND nc.fingerprint=$4 AND nc.status='enabled' AND nc.deleted_at IS NULL
			   AND nc.not_before<=NOW() AND nc.not_after>NOW()
		`, identity.TenantId, identity.RuntimeEnvironmentId, identity.AgentRecordId,
			strings.ToUpper(strings.TrimSpace(fingerprint)), identity.MachineId, identity.AgentType, identity.AgentId).Scan(&row))
	})
	if err != nil {
		return row, err
	}
	if strings.TrimSpace(row.CertificatePem) == "" {
		return row, publicAuthError("agent.client_certificate_unavailable")
	}
	return row, nil
}
