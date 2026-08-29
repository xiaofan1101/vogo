package agentmanager

import (
	"context"

	adminapi "vogo/api/admin/agentmanager"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerService "vogo/internal/service/agentmanager"
)

func (c *cAgentManager) PlatformGatewayCertificateStatus(ctx context.Context, _ *adminapi.PlatformGatewayCertificateStatusReq) (*adminapi.PlatformGatewayCertificateStatusRes, error) {
	status, err := agentmanagerService.AgentManager().PlatformGatewayCertificateStatus(ctx)
	if err != nil {
		return nil, err
	}
	return &adminapi.PlatformGatewayCertificateStatusRes{GatewayCertificateStatus: toAPIGatewayCertificateStatus(status)}, nil
}

func (c *cAgentManager) PlatformGatewayCertificateSave(ctx context.Context, req *adminapi.PlatformGatewayCertificateSaveReq) (*adminapi.PlatformGatewayCertificateSaveRes, error) {
	status, err := agentmanagerService.AgentManager().PlatformGatewayCertificateSave(ctx, req.CertificatePem, req.PrivateKeyPem)
	if err != nil {
		return nil, err
	}
	return &adminapi.PlatformGatewayCertificateSaveRes{GatewayCertificateStatus: toAPIGatewayCertificateStatus(status)}, nil
}

func toAPIGatewayCertificateStatus(status *agentmodel.GatewayCertificateStatus) adminapi.GatewayCertificateStatus {
	return adminapi.GatewayCertificateStatus{
		Configured: status.Configured, Ready: status.Ready, Running: status.Running, Address: status.Address,
		Source: status.Source, Reason: status.Reason, Fingerprint: status.Fingerprint,
		RootFingerprint: status.RootFingerprint, ChainCertificateCount: status.ChainCertificateCount,
		ChainVerified: status.ChainVerified, TrustStatus: status.TrustStatus, TrustRequirement: status.TrustRequirement,
		Subject: status.Subject, NotBefore: status.NotBefore, NotAfter: status.NotAfter, UpdatedAt: status.UpdatedAt,
	}
}
