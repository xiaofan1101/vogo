package content

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemconfig "vogo/internal/service/system/config"
)

// 官网首页的 SEO 和 8 个板块存在本租户的系统配置里：SEO 一个键，每个板块一个键，值都是 JSON。
// 这些键不在系统配置定义里，系统配置页不显示，只由官网设置读写；和官网模板 site.template 的做法一致。
const (
	siteSeoKey           = "site.seo"
	siteSectionKeyPrefix = "site.section."
)

// siteSectionValue 是一个首页板块存进系统配置的内容。
type siteSectionValue struct {
	Title    string                 `json:"title"`
	Subtitle string                 `json:"subtitle"`
	Content  string                 `json:"content"`
	Image    string                 `json:"image"`
	LinkUrl  string                 `json:"linkUrl"`
	Extra    map[string]interface{} `json:"extra"`
	Status   int                    `json:"status"`
}

func siteSectionKey(code string) string {
	return siteSectionKeyPrefix + code
}

// loadSiteSeoTx 读首页 SEO；没有保存过时三项都为空。
func loadSiteSeoTx(ctx context.Context, tx gdb.TX, tenantId string) (model.CmsSiteSeoInput, error) {
	var seo model.CmsSiteSeoInput
	raw := systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, tenantId, siteSeoKey, "")
	if strings.TrimSpace(raw) == "" {
		return seo, nil
	}
	if err := json.Unmarshal([]byte(raw), &seo); err != nil {
		return seo, gerror.Wrapf(err, "官网首页 SEO 配置格式无效")
	}
	return seo, nil
}

// loadSiteSectionsTx 读已保存的首页板块，按板块编码返回；没有保存过的板块不在结果里。
func loadSiteSectionsTx(ctx context.Context, tx gdb.TX, tenantId string) (map[string]model.CmsBlockItem, error) {
	blocks := make(map[string]model.CmsBlockItem, len(SiteSectionCodes))
	for _, code := range SiteSectionCodes {
		raw := systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, tenantId, siteSectionKey(code), "")
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var value siteSectionValue
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			return nil, gerror.Wrapf(err, "官网首页板块 %s 配置格式无效", code)
		}
		if value.Extra == nil {
			value.Extra = map[string]interface{}{}
		}
		blocks[code] = model.CmsBlockItem{Code: code, Title: value.Title, Subtitle: value.Subtitle, Content: value.Content,
			Image: value.Image, LinkUrl: value.LinkUrl, Extra: value.Extra, Status: value.Status}
	}
	return blocks, nil
}

// saveSiteConfigTx 把一个官网设置项写进本租户的系统配置。
func saveSiteConfigTx(ctx context.Context, tx gdb.TX, tenantId, key, name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return systemconfig.Config().UpsertForTenantTx(ctx, tx, systemconfig.UpsertRuntimeValueInput{
		TenantId: tenantId, Key: key, Value: string(raw), Name: name, Group: "site", Type: "json",
		Remark: "官网设置保存，系统配置页不显示", UserId: bizctx.UserID(ctx),
	})
}

// SiteGet 返回当前租户的官网设置。官网是租户单例，只按 cms:site 权限控制，不走创建人数据范围。
func (s *sCms) SiteGet(ctx context.Context) (*model.CmsSiteOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.CmsSiteOutput{}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		output.Template = systemconfig.NormalizeSiteTemplate(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, tenantId, systemconfig.SiteTemplateKey, systemconfig.DefaultSiteTemplate))
		seo, err := loadSiteSeoTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		output.Seo = seo
		blocks, err := loadSiteSectionsTx(ctx, tx, tenantId)
		if err != nil {
			return err
		}
		output.Sections = buildSiteSections(blocks)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return output, nil
}

// SiteAppearanceSave 保存官网模板；品牌主色在系统参数的品牌设置中维护。
func (s *sCms) SiteAppearanceSave(ctx context.Context, in *model.CmsSiteAppearanceInput) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		config := systemconfig.SiteTemplateConfig
		config.TenantId, config.Value, config.UserId = tenantId, strings.TrimSpace(in.Template), bizctx.UserID(ctx)
		return systemconfig.Config().UpsertForTenantTx(ctx, tx, config)
	})
}

// SiteSeoSave 保存首页 SEO 信息。
func (s *sCms) SiteSeoSave(ctx context.Context, in *model.CmsSiteSeoInput) error {
	seo := model.CmsSiteSeoInput{
		SeoTitle:       strings.TrimSpace(in.SeoTitle),
		SeoKeywords:    strings.TrimSpace(in.SeoKeywords),
		SeoDescription: strings.TrimSpace(in.SeoDescription),
	}
	if utf8.RuneCountInString(seo.SeoTitle) > 200 || utf8.RuneCountInString(seo.SeoKeywords) > 255 || utf8.RuneCountInString(seo.SeoDescription) > 500 {
		return inputerror.Invalid("content.seo_too_long")
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return saveSiteConfigTx(ctx, tx, tenantId, siteSeoKey, "官网首页 SEO", seo)
	})
}

// SiteSectionSave 按板块编码保存首页板块，整块覆盖。
func (s *sCms) SiteSectionSave(ctx context.Context, in *model.CmsSiteSectionInput) error {
	section, err := NormalizeSiteSection(in)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		return saveSiteConfigTx(ctx, tx, tenantId, siteSectionKey(section.Code), "官网首页板块 "+section.Code, siteSectionValue{
			Title: section.Title, Subtitle: section.Subtitle, Content: section.Content, Image: section.Image,
			LinkUrl: section.LinkUrl, Extra: section.Extra, Status: section.Status,
		})
	})
}

// buildSiteSections 按固定顺序返回全部板块，未配置的板块以默认启用状态占位。
func buildSiteSections(byCode map[string]model.CmsBlockItem) []model.CmsSiteSectionItem {
	sections := make([]model.CmsSiteSectionItem, 0, len(SiteSectionCodes))
	for _, code := range SiteSectionCodes {
		block, configured := byCode[code]
		if !configured {
			sections = append(sections, model.CmsSiteSectionItem{Code: code, Status: consts.StatusEnabled, Extra: map[string]interface{}{}})
			continue
		}
		extra := block.Extra
		if extra == nil {
			extra = map[string]interface{}{}
		}
		sections = append(sections, model.CmsSiteSectionItem{
			Code: code, Title: block.Title, Subtitle: block.Subtitle, Content: block.Content, Image: block.Image,
			LinkUrl: block.LinkUrl, Extra: extra, Status: block.Status, Configured: true,
			Visible: SiteSectionVisible(code, block.Status, block.Title, extra),
		})
	}
	return sections
}
