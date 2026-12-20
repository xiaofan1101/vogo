package platformgatewaycertificate

import (
	platformgatewaycertificatev1 "vogo/api/admin/agentmanager/platformgatewaycertificate/v1"
	agentmodel "vogo/internal/model/agentmanager"
)

func toAPIGatewayCertificateStatus(status *agentmodel.GatewayCertificateStatus) platformgatewaycertificatev1.GatewayCertificateStatus {
	return platformgatewaycertificatev1.GatewayCertificateStatus{
		Configured: status.Configured, Ready: status.Ready, Running: status.Running, Address: status.Address,
		Source: status.Source, Reason: status.Reason, Fingerprint: status.Fingerprint,
		RootFingerprint: status.RootFingerprint, ChainCertificateCount: status.ChainCertificateCount,
		ChainVerified: status.ChainVerified, TrustStatus: status.TrustStatus, TrustRequirement: status.TrustRequirement,
		Subject: status.Subject, NotBefore: status.NotBefore, NotAfter: status.NotAfter, UpdatedAt: status.UpdatedAt,
	}
}
