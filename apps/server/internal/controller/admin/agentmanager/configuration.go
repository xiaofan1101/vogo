package agentmanager

import (
	"context"
	"fmt"

	"github.com/gogf/gf/v2/net/ghttp"
	adminapi "vogo/api/admin/agentmanager"
	commonController "vogo/internal/controller/admin/common"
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
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, RuntimeEnvironmentId: item.RuntimeEnvironmentId,
			EnvironmentCode: item.EnvironmentCode, EnvironmentName: item.EnvironmentName,
			AgentType:               item.AgentType,
			CertificateAuthorityId:  item.CertificateAuthorityId,
			CertificateValidityDays: item.CertificateValidityDays,
			SecretSettings:          secretSettings,
			Revision:                item.Revision, Status: item.Status,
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
		SecretSettingsMode:      req.SecretSettingsMode,
		SecretSettings:          secretSettings, Enabled: req.Enabled,
	})
	return &adminapi.ConfigurationSaveRes{Id: id}, err
}

func (c *cAgentManager) ConfigurationStatus(ctx context.Context, req *adminapi.ConfigurationStatusReq) (*adminapi.ConfigurationStatusRes, error) {
	err := agentmanagerService.AgentManager().ConfigurationStatus(ctx, req.Ids, req.Enabled)
	return &adminapi.ConfigurationStatusRes{}, err
}

func (c *cAgentManager) ConfigurationPackage(ctx context.Context, req *adminapi.ConfigurationPackageReq) (*adminapi.ConfigurationPackageRes, error) {
	file, err := agentmanagerService.AgentManager().ConfigurationPackage(ctx, agentmodel.ConfigurationPackageInput{
		ConfigurationId: req.Id, OS: req.OS, Arch: req.Arch,
		Activation: req.Activation, ValidityMinutes: req.ValidityMinutes,
	})
	if err != nil {
		return nil, err
	}
	response := ghttp.RequestFromCtx(ctx).Response
	response.Header().Set("Content-Type", "application/octet-stream")
	response.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, file.Filename))
	response.Header().Set("X-Vogo-Agent-Version", file.Version)
	response.Header().Set("X-Vogo-Agent-Sha256", file.SHA256)
	response.Header().Set("Access-Control-Expose-Headers", "Content-Disposition, X-Vogo-Agent-Version, X-Vogo-Agent-Sha256")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("X-Content-Type-Options", "nosniff")
	response.Write(file.Content)
	return nil, nil
}

func (c *cAgentManager) ConfigurationPackageReadiness(ctx context.Context, req *adminapi.ConfigurationPackageReadinessReq) (*adminapi.ConfigurationPackageReadinessRes, error) {
	readiness, err := agentmanagerService.AgentManager().ConfigurationPackageReadiness(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	targets := make([]adminapi.PackageTarget, 0, len(readiness.Targets))
	for _, target := range readiness.Targets {
		targets = append(targets, adminapi.PackageTarget{
			OS: target.OS, Arch: target.Arch, Available: target.Available, Reason: target.Reason,
			FileName: target.FileName, Version: target.Version, TemplateSHA256: target.TemplateSHA256,
		})
	}
	return &adminapi.ConfigurationPackageReadinessRes{
		Ready: readiness.Ready, Reasons: readiness.Reasons, Version: readiness.Version, Targets: targets,
	}, nil
}

func (c *cAgentManager) ConfigurationSecretTest(ctx context.Context, req *adminapi.ConfigurationSecretTestReq) (*adminapi.ConfigurationSecretTestRes, error) {
	result, err := agentmanagerService.AgentManager().ConfigurationSecretTest(ctx, req.Id, req.Key)
	if err != nil {
		return nil, err
	}
	return &adminapi.ConfigurationSecretTestRes{
		Success: result.Success, Provider: result.Provider, TestedAt: result.TestedAt,
		Code: result.Code, Message: result.Message, TraceId: result.TraceId,
	}, nil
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
			AuditInfo: commonController.MapAuditInfo(item.AuditInfo),
			Id:        item.Id, EnvironmentId: item.RuntimeEnvironmentId, EnvironmentCode: item.EnvironmentCode,
			EnvironmentName: item.EnvironmentName, Name: item.Name, CertificatePem: item.CertificatePem,
			Fingerprint: item.Fingerprint, SerialNumber: item.SerialNumber, NotBefore: item.NotBefore,
			NotAfter: item.NotAfter, Status: item.Status, PrivateKeyConfigured: item.PrivateKeyConfigured,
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
	err := agentmanagerService.AgentManager().CertificateAuthorityStatus(ctx, agentmodel.CertificateAuthorityStatusInput{Ids: req.Ids, Enabled: req.Enabled})
	return &adminapi.CertificateAuthorityStatusRes{}, err
}

func (c *cAgentManager) CertificateAuthorityDelete(ctx context.Context, req *adminapi.CertificateAuthorityDeleteReq) (*adminapi.CertificateAuthorityDeleteRes, error) {
	err := agentmanagerService.AgentManager().CertificateAuthorityDelete(ctx, req.Ids)
	return &adminapi.CertificateAuthorityDeleteRes{}, err
}
