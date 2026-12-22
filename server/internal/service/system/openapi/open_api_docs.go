package openapi

import (
	"context"
	"embed"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
)

// 接口文档只写中文和英文（D8）：界面语言是中文时显示中文版，其余语言显示英文版。文件名是接口代码去掉 openapi: 前缀、冒号换下划线。
//
//go:embed docs/*.md
var apiDocs embed.FS

func apiDocMarkdown(ctx context.Context, code string) string {
	name := strings.ReplaceAll(strings.TrimPrefix(code, "openapi:"), ":", "_")
	read := func(lang string) string {
		raw, err := apiDocs.ReadFile("docs/" + name + "." + lang + ".md")
		if err != nil {
			return ""
		}
		return string(raw)
	}
	return i18n.Pick(ctx, read("zh-CN"), read("en-US"))
}

func docItem(row model.OpenAPIRegistrationItem) model.OpenAPIDocItem {
	return model.OpenAPIDocItem{Code: row.Code, Name: row.Name, ServiceName: row.ServiceName, Method: row.Method, Path: row.Path}
}

// portalDocsTx 列出开发者门户里可申请的接口；租户没有开启开发者门户时拒绝。
func portalDocsTx(ctx context.Context, tx gdb.TX, tenant string) ([]model.OpenAPIRegistrationItem, error) {
	if !developerConfigSvc.RuntimeBoolForTenantTx(ctx, tx, tenant, systemconfig.OpenAPIDeveloperPortalEnabledKey, false) {
		return nil, developerDenied("openapi.developer_portal_disabled")
	}
	return developerVisibleCodesTx(ctx, tx, tenant)
}

// DeveloperDocs 是开发者门户的接口文档目录：开放给开发者申请的接口，不用登录。
func (s *Service) DeveloperDocs(ctx context.Context, tenant string) ([]model.OpenAPIDocItem, error) {
	out := []model.OpenAPIDocItem{}
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		rows, err := portalDocsTx(ctx, tx, tenant)
		for _, row := range rows {
			out = append(out, docItem(row))
		}
		return err
	})
	return out, err
}

// DeveloperDoc 是开发者门户里一个接口的文档；只给开放给开发者申请的接口。
func (s *Service) DeveloperDoc(ctx context.Context, tenant, code string) (*model.OpenAPIDocDetail, error) {
	var out *model.OpenAPIDocDetail
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		rows, err := portalDocsTx(ctx, tx, tenant)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Code == code {
				out = &model.OpenAPIDocDetail{OpenAPIDocItem: docItem(row), Markdown: apiDocMarkdown(ctx, code)}
				return nil
			}
		}
		return managedAPIInvalid("openapi.doc_not_found")
	})
	return out, err
}

// APIDoc 是后台接口注册页详情里的接口文档，代码目录里的接口都有。
func (s *Service) APIDoc(ctx context.Context, code string) (string, error) {
	if err := ValidateOpenAPIPermissions([]string{code}); err != nil {
		return "", err
	}
	return apiDocMarkdown(ctx, code), nil
}
