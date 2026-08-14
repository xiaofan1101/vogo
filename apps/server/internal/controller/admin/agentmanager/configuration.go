package agentmanager

import (
	"context"

	adminapi "vogo/api/admin/agentmanager"
	agentmodel "vogo/internal/model/agentmanager"
	agentmanagerService "vogo/internal/service/agentmanager"
)

func (c *cAgentManager) ConfigurationList(ctx context.Context, req *adminapi.ConfigurationListReq) (*adminapi.ConfigurationListRes, error) {
	data, err := agentmanagerService.AgentManager().ConfigurationList(ctx, agentmodel.ConfigurationListInput{
		PageInput:     agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		EnvironmentId: req.EnvironmentId, AgentType: req.AgentType, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.ConfigurationItem, 0, len(data.Items))
	for _, item := range data.Items {
		secretSettings := make([]adminapi.SecretSettingItem, 0, len(item.SecretSettings))
		for _, secret := range item.SecretSettings {
			secretSettings = append(secretSettings, adminapi.SecretSettingItem{
				Key: secret.Key, Provider: secret.Provider, Ciphertext: secret.Ciphertext,
				KeyId: secret.KeyId, Region: secret.Region, Endpoint: secret.Endpoint,
				VaultUrl: secret.VaultUrl, KeyVersion: secret.KeyVersion, Algorithm: secret.Algorithm,
				AuthMethod: secret.AuthMethod, Configured: secret.Configured, AuthConfigured: secret.AuthConfigured,
			})
		}
		items = append(items, adminapi.ConfigurationItem{
			Id: item.Id, RuntimeEnvironmentId: item.RuntimeEnvironmentId,
			EnvironmentCode: item.EnvironmentCode, EnvironmentName: item.EnvironmentName,
			AgentType:               item.AgentType,
			CertificateAuthorityId:  item.CertificateAuthorityId,
			CertificateValidityDays: item.CertificateValidityDays,
			SecretSettings:          secretSettings,
			Revision:                item.Revision, Status: item.Status, UpdatedAt: item.UpdatedAt,
		})
	}
	return &adminapi.ConfigurationListRes{Items: items, Total: data.Total}, nil
}

func (c *cAgentManager) ConfigurationSave(ctx context.Context, req *adminapi.ConfigurationSaveReq) (*adminapi.ConfigurationSaveRes, error) {
	var secretSettings []agentmodel.SecretSettingSaveInput
	if req.SecretSettings != nil {
		secretSettings = make([]agentmodel.SecretSettingSaveInput, 0, len(req.SecretSettings))
	}
	for _, secret := range req.SecretSettings {
		secretSettings = append(secretSettings, agentmodel.SecretSettingSaveInput{
			Key: secret.Key, Provider: secret.Provider, Value: secret.Value, Ciphertext: secret.Ciphertext,
			KeyId: secret.KeyId, Region: secret.Region, Endpoint: secret.Endpoint,
			VaultUrl: secret.VaultUrl, KeyVersion: secret.KeyVersion, Algorithm: secret.Algorithm,
			AuthMethod: secret.AuthMethod, AuthConfig: secret.AuthConfig,
		})
	}
	id, err := agentmanagerService.AgentManager().ConfigurationSave(ctx, agentmodel.ConfigurationSaveInput{
		Id: req.Id, RuntimeEnvironmentId: req.EnvironmentId, AgentType: req.AgentType,
		CertificateAuthorityId:  req.CertificateAuthorityId,
		CertificateValidityDays: req.CertificateValidityDays,
		SecretSettings:          secretSettings, Enabled: req.Enabled,
	})
	return &adminapi.ConfigurationSaveRes{Id: id}, err
}

func (c *cAgentManager) ConfigurationEnrollmentTicket(ctx context.Context, req *adminapi.ConfigurationEnrollmentTicketReq) (*adminapi.ConfigurationEnrollmentTicketRes, error) {
	ticket, err := agentmanagerService.AgentManager().ConfigurationEnrollmentTicket(ctx, req.Id, req.ValidityMinutes)
	if err != nil {
		return nil, err
	}
	return &adminapi.ConfigurationEnrollmentTicketRes{Token: ticket.Token, ExpiresAt: ticket.ExpiresAt}, nil
}

func (c *cAgentManager) CertificateAuthorityList(ctx context.Context, req *adminapi.CertificateAuthorityListReq) (*adminapi.CertificateAuthorityListRes, error) {
	data, err := agentmanagerService.AgentManager().CertificateAuthorityList(ctx, agentmodel.CertificateAuthorityListInput{
		PageInput:     agentmodel.PageInput{Page: req.Page, PageSize: req.PageSize},
		EnvironmentId: req.EnvironmentId, Status: req.Status,
	})
	if err != nil {
		return nil, err
	}
	items := make([]adminapi.CertificateAuthorityItem, 0, len(data.Items))
	for _, item := range data.Items {
		items = append(items, adminapi.CertificateAuthorityItem{
			Id: item.Id, EnvironmentId: item.RuntimeEnvironmentId, EnvironmentCode: item.EnvironmentCode,
			EnvironmentName: item.EnvironmentName, Name: item.Name, CertificatePem: item.CertificatePem,
			Fingerprint: item.Fingerprint, SerialNumber: item.SerialNumber, NotBefore: item.NotBefore,
			NotAfter: item.NotAfter, Status: item.Status, PrivateKeyConfigured: item.PrivateKeyConfigured,
			UpdatedAt: item.UpdatedAt,
		})
	}
	return &adminapi.CertificateAuthorityListRes{Items: items, Total: data.Total}, nil
}

func (c *cAgentManager) CertificateAuthoritySave(ctx context.Context, req *adminapi.CertificateAuthoritySaveReq) (*adminapi.CertificateAuthoritySaveRes, error) {
	id, err := agentmanagerService.AgentManager().CertificateAuthoritySave(ctx, agentmodel.CertificateAuthoritySaveInput{
		Id: req.Id, RuntimeEnvironmentId: req.EnvironmentId, Name: req.Name,
		CertificatePem: req.CertificatePem, PrivateKeyPem: req.PrivateKeyPem, Enabled: req.Enabled,
	})
	return &adminapi.CertificateAuthoritySaveRes{Id: id}, err
}

func (c *cAgentManager) CertificateAuthorityStatus(ctx context.Context, req *adminapi.CertificateAuthorityStatusReq) (*adminapi.CertificateAuthorityStatusRes, error) {
	err := agentmanagerService.AgentManager().CertificateAuthorityStatus(ctx, agentmodel.CertificateAuthorityStatusInput{Id: req.Id, Enabled: req.Enabled})
	return &adminapi.CertificateAuthorityStatusRes{}, err
}

func (c *cAgentManager) CertificateAuthorityDelete(ctx context.Context, req *adminapi.CertificateAuthorityDeleteReq) (*adminapi.CertificateAuthorityDeleteRes, error) {
	err := agentmanagerService.AgentManager().CertificateAuthorityDelete(ctx, req.Id)
	return &adminapi.CertificateAuthorityDeleteRes{}, err
}
