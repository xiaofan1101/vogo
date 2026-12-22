package config

import (
	"context"
	_ "embed"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
)

// LegalGroup 是协议分组：官网注册时会员需要同意的用户协议和隐私政策。不受套餐的自定义品牌限制；
// 租户没有设置时使用平台的协议，平台也没有设置时使用内置的通用模板。
const LegalGroup = "legal"

const (
	LegalUserAgreementKey = "legal.userAgreement"
	LegalPrivacyPolicyKey = "legal.privacyPolicy"
	// LegalDeveloperAgreementKey 是开发者协议：会员成为开发者（填写开发者资料）前要同意的协议。
	LegalDeveloperAgreementKey = "legal.developerAgreement"
	// DefaultLegalVersion 是内置模板的发布时间，也是使用内置模板时的协议版本。修改 legal 目录下的模板正文时必须同步更新，
	// 否则新模板会沿用旧版本号，会员同意的版本无法区分新旧内容。
	DefaultLegalVersion = "2026-12-04T00:00:00Z"
	// 协议正文在展示时替换的占位符：系统名称（品牌设置）和客服邮箱（页脚信息）。
	LegalSystemNamePlaceholder   = "{{systemName}}"
	LegalServiceEmailPlaceholder = "{{serviceEmail}}"
	// legalEpochVersion 用于修改时间缺失的记录（只可能来自手工写库），保证版本仍然固定。
	legalEpochVersion = "1970-01-01T00:00:00Z"
)

//go:embed legal/user-agreement.md
var defaultUserAgreement string

//go:embed legal/privacy-policy.md
var defaultPrivacyPolicy string

//go:embed legal/developer-agreement.md
var defaultDeveloperAgreement string

// LegalDocument 是租户当前生效的一份协议。正文保留占位符，展示前用 RenderLegalContent 替换；
// 版本是正文所在记录的最后修改时间（UTC，RFC3339 秒级），使用内置模板时为 DefaultLegalVersion。
type LegalDocument struct {
	Name    string
	Content string
	Version string
}

// LegalDocuments 是租户当前生效的用户协议、隐私政策和开发者协议。
type LegalDocuments struct {
	UserAgreement      LegalDocument
	PrivacyPolicy      LegalDocument
	DeveloperAgreement LegalDocument
}

type legalRow struct {
	Key       string      `json:"key"`
	Value     string      `json:"value"`
	UpdatedAt *gtime.Time `json:"updated_at"`
}

var legalKeys = []string{LegalUserAgreementKey, LegalPrivacyPolicyKey, LegalDeveloperAgreementKey}

// LegalDocumentsForTenant 在租户上下文中读取租户生效的用户协议和隐私政策。
func (s *Service) LegalDocumentsForTenant(ctx context.Context, tenantId string) (LegalDocuments, error) {
	tenantId = bizctx.NormalizeTenantID(tenantId)
	var docs LegalDocuments
	err := tenancy.WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		docs, err = s.LegalDocumentsForTenantTx(ctx, tx, tenantId)
		return err
	})
	return docs, err
}

// LegalDocumentsForTenantTx 在调用方的租户事务里读取生效的协议：租户自己的值优先，没有设置或不合法时使用平台的值，
// 平台也没有时使用内置模板。平台的值在独立的平台事务里读取，不改变调用方事务的租户上下文；平台租户自己的值就是平台的值。
func (s *Service) LegalDocumentsForTenantTx(ctx context.Context, tx gdb.TX, tenantId string) (LegalDocuments, error) {
	tenantId = bizctx.NormalizeTenantID(tenantId)
	own, err := legalRowsTx(ctx, tx, tenantId)
	if err != nil {
		return LegalDocuments{}, err
	}
	platform := own
	if tenantId != consts.DefaultTenantId {
		if platform, err = s.platformLegalRows(ctx); err != nil {
			return LegalDocuments{}, err
		}
	}
	return LegalDocuments{
		UserAgreement:      effectiveLegalDocument(LegalUserAgreementKey, own, platform),
		PrivacyPolicy:      effectiveLegalDocument(LegalPrivacyPolicyKey, own, platform),
		DeveloperAgreement: effectiveLegalDocument(LegalDeveloperAgreementKey, own, platform),
	}, nil
}

func (s *Service) platformLegalRows(ctx context.Context) (map[string]legalRow, error) {
	scope, err := tenancy.GetTenantScope(ctx, consts.DefaultTenantId)
	if err != nil {
		return nil, err
	}
	var rows map[string]legalRow
	err = tenancy.WithResolvedTenantContext(ctx, scope, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
		var err error
		rows, err = legalRowsTx(ctx, tx, consts.DefaultTenantId)
		return err
	})
	return rows, err
}

func legalRowsTx(ctx context.Context, tx gdb.TX, tenantId string) (map[string]legalRow, error) {
	var rows []legalRow
	if err := dao.SysConfig.Ctx(ctx).TX(tx).Where(do.SysConfig{TenantId: tenantId, Status: 1}).
		WhereIn("key", legalKeys).Fields("key,value,updated_at").Scan(&rows); err != nil {
		return nil, err
	}
	byKey := make(map[string]legalRow, len(rows))
	for _, row := range rows {
		byKey[row.Key] = row
	}
	return byKey, nil
}

// effectiveLegalDocument 按租户、平台、内置模板的顺序取第一份合法的正文。存储的值不合法（备份恢复等路径可能绕过写入校验）时
// 视为没有设置，与其他系统配置的读取规则一致。
func effectiveLegalDocument(key string, own, platform map[string]legalRow) LegalDocument {
	def, _ := DefinitionFor(key)
	for _, rows := range []map[string]legalRow{own, platform} {
		if row, ok := rows[key]; ok && def.Validate(row.Value) == nil {
			return LegalDocument{Name: i18n.Text(i18n.Default, NameKey(def.Key), nil), Content: strings.TrimSpace(row.Value), Version: legalVersion(row.UpdatedAt)}
		}
	}
	return LegalDocument{Name: i18n.Text(i18n.Default, NameKey(def.Key), nil), Content: strings.TrimSpace(def.Default), Version: DefaultLegalVersion}
}

func legalVersion(updatedAt *gtime.Time) string {
	if updatedAt == nil || updatedAt.IsZero() {
		return legalEpochVersion
	}
	return updatedAt.Time.UTC().Format(time.RFC3339)
}

// RenderLegalContent 把协议正文里的占位符换成系统名称和客服邮箱。客服邮箱为空时去掉含该占位符的整行，不显示空的联系方式。
func RenderLegalContent(content, systemName, serviceEmail string) string {
	if strings.TrimSpace(serviceEmail) == "" {
		lines := strings.Split(content, "\n")
		kept := make([]string, 0, len(lines))
		for _, line := range lines {
			if !strings.Contains(line, LegalServiceEmailPlaceholder) {
				kept = append(kept, line)
			}
		}
		content = strings.Join(kept, "\n")
	}
	return strings.NewReplacer(LegalSystemNamePlaceholder, systemName, LegalServiceEmailPlaceholder, strings.TrimSpace(serviceEmail)).Replace(content)
}
