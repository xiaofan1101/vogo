package agentmanager

import (
	"context"

	adminapi "vogo/api/admin/agentmanager"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerService "vogo/internal/service/agentmanager"
)

func (c *cAgentManager) NodeList(ctx context.Context, req *adminapi.NodeListReq) (*adminapi.NodeListRes, error) {
	data, err := agentmanagerService.AgentManager().NodeList(ctx, agentmodel.NodeListInput{
		PageInput: agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize}, Keyword: req.Keyword,
		RuntimeEnvironmentId: req.EnvironmentId, AgentType: req.AgentType, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.NodeItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, adminapi.NodeItem{
			Id: item.Id, EnvironmentId: item.RuntimeEnvironmentId, EnvironmentCode: item.EnvironmentCode,
			EnvironmentName: item.EnvironmentName, AgentType: item.AgentType, AgentId: item.AgentId,
			Name: item.Name, Hostname: item.Hostname, Ip: item.Ip, Version: item.Version, Os: item.Os, Arch: item.Arch,
			Labels: item.Labels, Capabilities: item.Capabilities, TotalSlots: item.TotalSlots,
			AvailableSlots: item.AvailableSlots, ConfigRevision: item.ConfigRevision, Status: item.Status,
			RegisteredAt: item.RegisteredAt, LastSeenAt: item.LastSeenAt, CredentialExpiresAt: item.CredentialExpiresAt,
			CertificateFingerprint: item.CertificateFingerprint, UpdatedAt: item.UpdatedAt,
		})
	}
	return &adminapi.NodeListRes{Items: items, Total: data.Total}, nil
}

func (c *cAgentManager) NodeCredential(ctx context.Context, req *adminapi.NodeCredentialReq) (*adminapi.NodeCredentialRes, error) {
	data, err := agentmanagerService.AgentManager().NodeCredential(ctx, agentmodel.NodeCredentialInput{
		Id: req.Id, RuntimeEnvironmentId: req.EnvironmentId, AgentType: req.AgentType,
		AgentId: req.AgentId, Name: req.Name, ExpiresAt: req.ExpiresAt,
	})
	if err != nil {
		return nil, err
	}
	return &adminapi.NodeCredentialRes{Id: data.Id, TokenId: data.TokenId, Token: data.Token, CreatedAt: data.CreatedAt, ExpiresAt: data.ExpiresAt}, nil
}

func (c *cAgentManager) NodeStatus(ctx context.Context, req *adminapi.NodeStatusReq) (*adminapi.NodeStatusRes, error) {
	err := agentmanagerService.AgentManager().NodeStatus(ctx, agentmodel.NodeStatusInput{Id: req.Id, Enabled: req.Enabled})
	return &adminapi.NodeStatusRes{}, err
}

func (c *cAgentManager) NodeDrain(ctx context.Context, req *adminapi.NodeDrainReq) (*adminapi.NodeDrainRes, error) {
	err := agentmanagerService.AgentManager().NodeDrain(ctx, agentmodel.NodeDrainInput{Id: req.Id, Draining: req.Draining})
	return &adminapi.NodeDrainRes{}, err
}

func (c *cAgentManager) NodeDelete(ctx context.Context, req *adminapi.NodeDeleteReq) (*adminapi.NodeDeleteRes, error) {
	err := agentmanagerService.AgentManager().NodeDelete(ctx, req.Id)
	return &adminapi.NodeDeleteRes{}, err
}

func (c *cAgentManager) NodeCertificateIssue(ctx context.Context, req *adminapi.NodeCertificateIssueReq) (*adminapi.NodeCertificateIssueRes, error) {
	data, err := agentmanagerService.AgentManager().NodeCertificateIssue(ctx, agentmodel.NodeCertificateIssueInput{
		NodeId: req.NodeId, CertificateAuthorityId: req.CertificateAuthorityId, ValidityDays: req.ValidityDays,
	})
	if err != nil {
		return nil, err
	}
	return &adminapi.NodeCertificateIssueRes{
		CertificateId: data.CertificateId, CertificatePem: data.CertificatePem,
		PrivateKeyPem: data.PrivateKeyPem, Fingerprint: data.Fingerprint,
		SerialNumber: data.SerialNumber, NotAfter: data.NotAfter,
	}, nil
}

func (c *cAgentManager) NodeCertificateRevoke(ctx context.Context, req *adminapi.NodeCertificateRevokeReq) (*adminapi.NodeCertificateRevokeRes, error) {
	err := agentmanagerService.AgentManager().NodeCertificateRevoke(ctx, agentmodel.NodeCertificateRevokeInput{CertificateId: req.CertificateId})
	return &adminapi.NodeCertificateRevokeRes{}, err
}
