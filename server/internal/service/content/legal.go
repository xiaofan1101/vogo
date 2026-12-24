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
	var pick func(systemconfig.LegalDocuments) systemconfig.LegalDocument
	switch input.Kind {
	case LegalKindTerms:
		pick = func(docs systemconfig.LegalDocuments) systemconfig.LegalDocument { return docs.UserAgreement }
	case LegalKindPrivacy:
		pick = func(docs systemconfig.LegalDocuments) systemconfig.LegalDocument { return docs.PrivacyPolicy }
	case LegalKindDeveloper:
		pick = func(docs systemconfig.LegalDocuments) systemconfig.LegalDocument { return docs.DeveloperAgreement }
	default:
		return nil, inputerror.Invalid("content.legal_kind_invalid")
	}
	return readPortal(ctx, s, input.TenantId, input.Host, "legal", []string{input.Kind}, func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.PortalLegalOutput, error) {
		docs, err := configSvc.LegalDocumentsForTenant(ctx, site.TenantId)
		if err != nil {
			return nil, err
		}
		doc := pick(docs)
		return &model.PortalLegalOutput{
			Kind: input.Kind, Title: doc.Name, Version: doc.Version,
			Content: systemconfig.RenderLegalContent(doc.Content, site.SystemName, site.ServiceEmail),
		}, nil
	})
}

// PortalLegalVersions 返回租户当前生效的两份协议的版本，注册页展示同意选项时读取，随注册请求原样提交。
func (s *Service) PortalLegalVersions(ctx context.Context, input *model.TenantPublicConfigInput) (*model.PortalLegalVersionsOutput, error) {
	return readPortal(ctx, s, input.TenantId, input.Host, "legal-versions", nil, func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.PortalLegalVersionsOutput, error) {
		docs, err := configSvc.LegalDocumentsForTenant(ctx, site.TenantId)
		if err != nil {
			return nil, err
		}
		return &model.PortalLegalVersionsOutput{TermsVersion: docs.UserAgreement.Version, PrivacyVersion: docs.PrivacyPolicy.Version}, nil
	})
}

var tenantRuntimeSvc = tenantruntime.New()

var configSvc = systemconfig.New()
