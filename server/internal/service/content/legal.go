package content

import (
	"context"

	"vogo/internal/library/inputerror"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
	tenantruntime "vogo/internal/service/tenant/runtime"
)

// 官网协议页面的类型：/legal/terms 是用户协议，/legal/privacy 是隐私政策，/legal/developer 是开发者协议。
const (
	LegalKindTerms     = "terms"
	LegalKindPrivacy   = "privacy"
	LegalKindDeveloper = "developer"
)

// PortalLegal 返回官网展示的用户协议或隐私政策。租户按官网公开接口的规则解析；正文里的系统名称和客服邮箱
// 取租户生效的品牌与页脚信息。
func (s *Service) PortalLegal(ctx context.Context, input *model.PortalLegalInput) (*model.PortalLegalOutput, error) {
	site, docs, err := portalLegalDocuments(ctx, input.TenantId, input.Host)
	if err != nil {
		return nil, err
	}
	var doc systemconfig.LegalDocument
	switch input.Kind {
	case LegalKindTerms:
		doc = docs.UserAgreement
	case LegalKindPrivacy:
		doc = docs.PrivacyPolicy
	case LegalKindDeveloper:
		doc = docs.DeveloperAgreement
	default:
		return nil, inputerror.Invalid("content.legal_kind_invalid")
	}
	return &model.PortalLegalOutput{
		Kind: input.Kind, Title: doc.Name, Version: doc.Version,
		Content: systemconfig.RenderLegalContent(doc.Content, site.SystemName, site.ServiceEmail),
	}, nil
}

// PortalLegalVersions 返回租户当前生效的两份协议的版本，注册页展示同意选项时读取，随注册请求原样提交。
func (s *Service) PortalLegalVersions(ctx context.Context, input *model.TenantPublicConfigInput) (*model.PortalLegalVersionsOutput, error) {
	_, docs, err := portalLegalDocuments(ctx, input.TenantId, input.Host)
	if err != nil {
		return nil, err
	}
	return &model.PortalLegalVersionsOutput{TermsVersion: docs.UserAgreement.Version, PrivacyVersion: docs.PrivacyPolicy.Version}, nil
}

func portalLegalDocuments(ctx context.Context, tenantId, host string) (*model.TenantPublicConfigOutput, systemconfig.LegalDocuments, error) {
	site, err := tenantRuntimeSvc.PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: tenantId, Host: host})
	if err != nil {
		return nil, systemconfig.LegalDocuments{}, err
	}
	docs, err := configSvc.LegalDocumentsForTenant(ctx, site.TenantId)
	if err != nil {
		return nil, systemconfig.LegalDocuments{}, err
	}
	return site, docs, nil
}

var tenantRuntimeSvc = tenantruntime.New()

var configSvc = systemconfig.New()
