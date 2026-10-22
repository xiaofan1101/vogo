package content

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/inputerror"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	"vogo/internal/tenancy"
	"vogo/utility"
)

const siteHomeSlug = "home"

type siteHomePageRef struct {
	Id   int64  `json:"id"`
	Slug string `json:"slug"`
}

type siteHomePage struct {
	Id             int64  `json:"id"`
	SeoTitle       string `json:"seo_title"`
	SeoKeywords    string `json:"seo_keywords"`
	SeoDescription string `json:"seo_description"`
}

// SiteGet 返回当前租户的官网设置。官网是租户单例，只按 cms:site 权限控制，不走创建人数据范围。
func (s *sCms) SiteGet(ctx context.Context) (*model.CmsSiteOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	output := &model.CmsSiteOutput{}
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		output.Template = systemconfig.NormalizeSiteTemplate(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, tenantId, systemconfig.SiteTemplateKey, systemconfig.DefaultSiteTemplate))
		output.BrandColor = systemconfig.NormalizeSiteBrandColor(systemconfig.Config().RuntimeStringForTenantTx(ctx, tx, tenantId, systemconfig.SiteBrandColorKey, ""))
		var page siteHomePage
		if err := dao.CmsPage.Ctx(ctx).TX(tx).Fields("id,seo_title,seo_keywords,seo_description").
			Where(do.CmsPage{TenantId: tenantId, Slug: siteHomeSlug}).WhereNull("deleted_at").
			Scan(&page); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		output.Seo = model.CmsSiteSeoInput{SeoTitle: page.SeoTitle, SeoKeywords: page.SeoKeywords, SeoDescription: page.SeoDescription}
		var blocks []model.CmsBlockItem
		if err := dao.CmsBlock.Ctx(ctx).TX(tx).
			Fields("id, page_slug, code, title, subtitle, content, image, link_url, extra, status, sort").
			Where(do.CmsBlock{TenantId: tenantId, PageSlug: siteHomeSlug}).WhereNull("deleted_at").
			Scan(&blocks); err != nil && !dbmodel.IsNoRows(err) {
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

// SiteAppearanceSave 保存官网模板与品牌色。
func (s *sCms) SiteAppearanceSave(ctx context.Context, in *model.CmsSiteAppearanceInput) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	template := strings.TrimSpace(in.Template)
	brandColor := strings.TrimSpace(in.BrandColor)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, item := range []systemconfig.UpsertRuntimeValueInput{
			{Key: systemconfig.SiteTemplateKey, Value: template, Name: "官网模板", Remark: "官网使用的模板：clean / gradient / midnight"},
			{Key: systemconfig.SiteBrandColorKey, Value: brandColor, Name: "官网品牌色", Remark: "官网品牌色，空表示使用模板默认色"},
		} {
			item.TenantId, item.Group, item.UserId = tenantId, "basic", userId
			if err := systemconfig.Config().UpsertForTenantTx(ctx, tx, item); err != nil {
				return err
			}
		}
		return nil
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
		return inputerror.Invalid("SEO 信息超过长度限制")
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		page, err := ensureHomePageTx(ctx, tx, tenantId, userId)
		if err != nil {
			return err
		}
		_, err = dao.CmsPage.Ctx(ctx).TX(tx).Where(do.CmsPage{Id: page.Id, TenantId: tenantId}).Data(do.CmsPage{
			SeoTitle: seo.SeoTitle, SeoKeywords: seo.SeoKeywords, SeoDescription: seo.SeoDescription, UpdatedBy: userId,
		}).Update()
		return err
	})
}

// SiteSectionSave 按 code 写入首页板块，存在则更新，否则新建。
func (s *sCms) SiteSectionSave(ctx context.Context, in *model.CmsSiteSectionInput) error {
	section, err := NormalizeSiteSection(in)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if _, err := ensureHomePageTx(ctx, tx, tenantId, userId); err != nil {
			return err
		}
		var existing struct {
			Id int64 `json:"id"`
		}
		if err := dao.CmsBlock.Ctx(ctx).TX(tx).Fields("id").
			Where(do.CmsBlock{TenantId: tenantId, PageSlug: siteHomeSlug, Code: section.Code}).WhereNull("deleted_at").
			LockUpdate().Scan(&existing); err != nil && !dbmodel.IsNoRows(err) {
			return err
		}
		data := do.CmsBlock{
			Title: section.Title, Subtitle: section.Subtitle, Content: section.Content, Image: section.Image,
			LinkUrl: section.LinkUrl, Extra: gjson.New(section.Extra), Status: section.Status, Sort: siteSectionSort(section.Code),
		}
		if existing.Id > 0 {
			data.UpdatedBy = userId
			_, err := dao.CmsBlock.Ctx(ctx).TX(tx).Where(do.CmsBlock{Id: existing.Id, TenantId: tenantId}).Data(data).Update()
			return err
		}
		data.Id, data.TenantId, data.PageSlug, data.Code, data.CreatedBy = utility.GenID(), tenantId, siteHomeSlug, section.Code, userId
		_, err := dao.CmsBlock.Ctx(ctx).TX(tx).Data(data).Insert()
		return err
	})
}

// ensureHomePageTx 返回当前租户的首页记录，不存在时创建启用的首页。
func ensureHomePageTx(ctx context.Context, tx gdb.TX, tenantId string, userId int64) (siteHomePageRef, error) {
	var page siteHomePageRef
	if err := dao.CmsPage.Ctx(ctx).TX(tx).Fields("id,slug").
		Where(do.CmsPage{TenantId: tenantId, Slug: siteHomeSlug}).WhereNull("deleted_at").
		LockUpdate().Scan(&page); err != nil && !dbmodel.IsNoRows(err) {
		return siteHomePageRef{}, err
	}
	if page.Id > 0 {
		return page, nil
	}
	page = siteHomePageRef{Id: utility.GenID(), Slug: siteHomeSlug}
	_, err := dao.CmsPage.Ctx(ctx).TX(tx).Data(do.CmsPage{
		Id: page.Id, TenantId: tenantId, Title: "首页", Slug: siteHomeSlug, Status: consts.StatusEnabled, CreatedBy: userId,
	}).Insert()
	return page, err
}

// buildSiteSections 按固定顺序返回全部板块，未配置的板块以默认启用状态占位。
func buildSiteSections(blocks []model.CmsBlockItem) []model.CmsSiteSectionItem {
	byCode := make(map[string]model.CmsBlockItem, len(blocks))
	for _, block := range blocks {
		byCode[block.Code] = block
	}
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

func siteSectionSort(code string) int {
	for index, item := range SiteSectionCodes {
		if item == code {
			return index + 1
		}
	}
	return len(SiteSectionCodes) + 1
}
