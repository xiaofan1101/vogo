package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/content"
	tenantpublicv1 "vogo/api/admin/tenant"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sCms struct{}

var cmsService = &sCms{}

func Cms() *sCms {
	return cmsService
}

func normalizeCmsSlug(slug string) string {
	parts := strings.Fields(strings.ToLower(strings.TrimSpace(slug)))
	return strings.Join(parts, "-")
}

func cmsSlugOrTitle(slug, title string) string {
	slug = normalizeCmsSlug(slug)
	if slug != "" {
		return slug
	}
	return normalizeCmsSlug(title)
}

func (s *sCms) CategoryList(ctx context.Context, req *v1.CmsCategoryListReq) (*v1.CmsCategoryListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.CmsCategory.Ctx(ctx).
			As("cat").
			LeftJoin("admin_user creator", "creator.id = cat.created_by AND creator.tenant_id = cat.tenant_id AND creator.deleted_at IS NULL").
			Where("cat.tenant_id", tenantId)
		if req.Keyword != "" {
			keyword := "%" + strings.TrimSpace(req.Keyword) + "%"
			model = model.Where("(cat.name ILIKE ? OR cat.slug ILIKE ?)", keyword, keyword)
		}
		if req.Type != "" {
			model = model.Where("cat.type", req.Type)
		}
		if req.Status >= 0 {
			model = model.Where("cat.status", req.Status)
		}
		return applyDataScopeModelCondition(model, dataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []v1.CmsCategoryItem
	if err := buildModel().
		Fields("cat.id, cat.pid, cat.name, cat.slug, cat.type, cat.status, cat.sort, cat.remark, cat.created_at").
		Order("cat.sort ASC, cat.id ASC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CmsCategoryItem{}
	}
	return &v1.CmsCategoryListRes{Items: items, Total: total}, nil
}

func (s *sCms) CategoryEdit(ctx context.Context, req *v1.CmsCategoryEditReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Name)
	if req.Pid > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_category", "cat", req.Pid); err != nil {
			return err
		}
	}
	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_category", "cat", req.Id); err != nil {
			return err
		}
		_, err := dao.CmsCategory.Ctx(ctx).
			Where(do.CmsCategory{Id: req.Id, TenantId: tenantId}).
			Data(do.CmsCategory{
				Pid:       req.Pid,
				Name:      req.Name,
				Slug:      slug,
				Type:      req.Type,
				Status:    req.Status,
				Sort:      req.Sort,
				Remark:    req.Remark,
				UpdatedBy: userId,
			}).
			Update()
		return err
	}
	_, err := dao.CmsCategory.Ctx(ctx).Data(do.CmsCategory{
		Id:        utility.GenID(),
		TenantId:  tenantId,
		Pid:       req.Pid,
		Name:      req.Name,
		Slug:      slug,
		Type:      req.Type,
		Status:    req.Status,
		Sort:      req.Sort,
		Remark:    req.Remark,
		CreatedBy: userId,
	}).Insert()
	return err
}

func (s *sCms) CategoryDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_category", ids)
}

func (s *sCms) ArticleList(ctx context.Context, req *v1.CmsArticleListReq) (*v1.CmsArticleListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	return s.articleListForTenant(ctx, tenantId, req.Page, req.PageSize, req.Keyword, req.Type, req.CategoryId, req.Status, false)
}

func (s *sCms) ArticleEdit(ctx context.Context, req *v1.CmsArticleEditReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	slug := cmsSlugOrTitle(req.Slug, req.Title)
	if req.CategoryId > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_category", "cat", req.CategoryId); err != nil {
			return err
		}
	}
	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_article", "a", req.Id); err != nil {
			return err
		}
		data := do.CmsArticle{
			CategoryId:     req.CategoryId,
			Title:          req.Title,
			Slug:           slug,
			Summary:        req.Summary,
			Content:        req.Content,
			Cover:          req.Cover,
			Type:           req.Type,
			Status:         req.Status,
			Sort:           req.Sort,
			SeoTitle:       req.SeoTitle,
			SeoKeywords:    req.SeoKeywords,
			SeoDescription: req.SeoDescription,
			UpdatedBy:      userId,
		}
		if req.Status == consts.StatusEnabled {
			var current struct {
				PublishedAt *gtime.Time `json:"published_at"`
			}
			if err := dao.CmsArticle.Ctx(ctx).
				Fields("published_at").
				Where(do.CmsArticle{Id: req.Id, TenantId: tenantId}).
				Scan(&current); err != nil {
				return err
			}
			if current.PublishedAt == nil {
				data.PublishedAt = gtime.Now()
			}
		}
		_, err := dao.CmsArticle.Ctx(ctx).
			Where(do.CmsArticle{Id: req.Id, TenantId: tenantId}).
			Data(data).
			Update()
		return err
	}
	data := do.CmsArticle{
		Id:             utility.GenID(),
		TenantId:       tenantId,
		CategoryId:     req.CategoryId,
		Title:          req.Title,
		Slug:           slug,
		Summary:        req.Summary,
		Content:        req.Content,
		Cover:          req.Cover,
		Type:           req.Type,
		Status:         req.Status,
		Sort:           req.Sort,
		SeoTitle:       req.SeoTitle,
		SeoKeywords:    req.SeoKeywords,
		SeoDescription: req.SeoDescription,
		CreatedBy:      userId,
	}
	if req.Status == consts.StatusEnabled {
		data.PublishedAt = gtime.Now()
	}
	_, err := dao.CmsArticle.Ctx(ctx).Data(data).Insert()
	return err
}

func (s *sCms) ArticleDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_article", ids)
}

func (s *sCms) ArticleStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "cms_article", "a", id); err != nil {
		return err
	}
	tenantId := tenantIdFromContext(ctx)
	data := do.CmsArticle{Status: status, UpdatedBy: userIdFromContext(ctx)}
	if status == consts.StatusEnabled {
		var current struct {
			PublishedAt *gtime.Time `json:"published_at"`
		}
		if err := dao.CmsArticle.Ctx(ctx).
			Fields("published_at").
			Where(do.CmsArticle{Id: id, TenantId: tenantId}).
			Scan(&current); err != nil {
			return err
		}
		if current.PublishedAt == nil {
			data.PublishedAt = gtime.Now()
		}
	}
	_, err := dao.CmsArticle.Ctx(ctx).
		Where(do.CmsArticle{Id: id, TenantId: tenantId}).
		Data(data).
		Update()
	return err
}

func (s *sCms) BlockList(ctx context.Context, req *v1.CmsBlockListReq) (*v1.CmsBlockListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.CmsBlock.Ctx(ctx).
			As("b").
			LeftJoin("admin_user creator", "creator.id = b.created_by AND creator.tenant_id = b.tenant_id AND creator.deleted_at IS NULL").
			Where("b.tenant_id", tenantId)
		if req.PageSlug != "" {
			model = model.Where("b.page_slug", req.PageSlug)
		}
		if req.Keyword != "" {
			keyword := "%" + strings.TrimSpace(req.Keyword) + "%"
			model = model.Where("(b.title ILIKE ? OR b.code ILIKE ?)", keyword, keyword)
		}
		if req.Status >= 0 {
			model = model.Where("b.status", req.Status)
		}
		return applyDataScopeModelCondition(model, dataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []v1.CmsBlockItem
	if err := buildModel().
		Fields("b.id, b.page_slug, b.code, b.title, b.subtitle, b.content, b.image, b.link_url, b.extra, b.status, b.sort, b.created_at").
		Order("b.sort ASC, b.id ASC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	normalizeCmsBlockItems(items)
	return &v1.CmsBlockListRes{Items: items, Total: total}, nil
}

func (s *sCms) BlockEdit(ctx context.Context, req *v1.CmsBlockEditReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	pageSlug := cmsSlugOrTitle(req.PageSlug, "home")
	code := normalizeCmsSlug(req.Code)
	extra := req.Extra
	if extra == nil {
		extra = map[string]interface{}{}
	}
	extraBytes, err := json.Marshal(extra)
	if err != nil {
		return err
	}
	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "cms_block", "b", req.Id); err != nil {
			return err
		}
		_, err = dao.CmsBlock.Ctx(ctx).
			Where(do.CmsBlock{Id: req.Id, TenantId: tenantId}).
			Data(do.CmsBlock{
				PageSlug:  pageSlug,
				Code:      code,
				Title:     req.Title,
				Subtitle:  req.Subtitle,
				Content:   req.Content,
				Image:     req.Image,
				LinkUrl:   req.LinkUrl,
				Extra:     gjson.New(string(extraBytes)),
				Status:    req.Status,
				Sort:      req.Sort,
				UpdatedBy: userId,
			}).
			Update()
		return err
	}
	_, err = dao.CmsBlock.Ctx(ctx).Data(do.CmsBlock{
		Id:        utility.GenID(),
		TenantId:  tenantId,
		PageSlug:  pageSlug,
		Code:      code,
		Title:     req.Title,
		Subtitle:  req.Subtitle,
		Content:   req.Content,
		Image:     req.Image,
		LinkUrl:   req.LinkUrl,
		Extra:     gjson.New(string(extraBytes)),
		Status:    req.Status,
		Sort:      req.Sort,
		CreatedBy: userId,
	}).Insert()
	return err
}

func (s *sCms) BlockDelete(ctx context.Context, ids []int64) error {
	return s.softDelete(ctx, "cms_block", ids)
}

func (s *sCms) PortalSiteConfig(ctx context.Context, req *v1.PortalSiteConfigReq) (*v1.PortalSiteConfigRes, error) {
	cfg, err := Tenant().PublicConfig(ctx, &tenantpublicv1.TenantPublicConfigReq{TenantId: req.TenantId, Host: req.Host})
	if err != nil {
		return nil, err
	}
	return (*v1.PortalSiteConfigRes)(cfg), nil
}

func (s *sCms) PortalHome(ctx context.Context, req *v1.PortalHomeReq) (*v1.PortalHomeRes, error) {
	site, err := Tenant().PublicConfig(ctx, &tenantpublicv1.TenantPublicConfigReq{TenantId: req.TenantId, Host: req.Host})
	if err != nil {
		return nil, err
	}
	var blocks []v1.CmsBlockItem
	var articles []v1.CmsArticleItem
	err = Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		if err := dao.CmsBlock.Ctx(ctx).
			Fields("id, page_slug, code, title, subtitle, content, image, link_url, extra, status, sort, created_at").
			Where(do.CmsBlock{TenantId: site.TenantId, PageSlug: "home", Status: 1}).
			Order("sort ASC, id ASC").
			Scan(&blocks); err != nil {
			return err
		}
		list, err := s.articleListForTenant(ctx, site.TenantId, 1, 6, "", "", 0, 1, true)
		if err != nil {
			return err
		}
		articles = list.Items
		return nil
	})
	if err != nil {
		return nil, err
	}
	normalizeCmsBlockItems(blocks)
	return &v1.PortalHomeRes{Site: *site, Blocks: blocks, Articles: articles}, nil
}

func (s *sCms) PortalArticleList(ctx context.Context, req *v1.PortalArticleListReq) (*v1.PortalArticleListRes, error) {
	site, err := Tenant().PublicConfig(ctx, &tenantpublicv1.TenantPublicConfigReq{TenantId: req.TenantId, Host: req.Host})
	if err != nil {
		return nil, err
	}
	var res *v1.CmsArticleListRes
	err = Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		var err error
		res, err = s.articleListForTenant(ctx, site.TenantId, req.Page, req.PageSize, req.Keyword, req.Type, 0, 1, true)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &v1.PortalArticleListRes{Items: res.Items, Total: res.Total}, nil
}

func (s *sCms) PortalArticleDetail(ctx context.Context, req *v1.PortalArticleDetailReq) (*v1.PortalArticleDetailRes, error) {
	site, err := Tenant().PublicConfig(ctx, &tenantpublicv1.TenantPublicConfigReq{TenantId: req.TenantId, Host: req.Host})
	if err != nil {
		return nil, err
	}
	var item v1.CmsArticleItem
	err = Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		model := buildCmsArticleModel(ctx, site.TenantId, true).
			Where("a.status", 1)
		if req.Id > 0 {
			model = model.Where("a.id", req.Id)
		} else if req.Slug != "" {
			model = model.Where("a.slug", normalizeCmsSlug(req.Slug))
		} else {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
		}
		return model.
			Fields(cmsArticleListFields()).
			Scan(&item)
	})
	if err != nil {
		return nil, err
	}
	if item.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
	}
	return &v1.PortalArticleDetailRes{Item: item}, nil
}

func (s *sCms) articleListForTenant(ctx context.Context, tenantId string, page, pageSize int, keyword, articleType string, categoryId int64, status int, publicOnly bool) (*v1.CmsArticleListRes, error) {
	dataScope := dataScopeContext{Scope: DataScopeAll}
	if !publicOnly {
		var err error
		dataScope, err = Role().CurrentDataScope(ctx)
		if err != nil {
			return nil, err
		}
	}
	buildModel := func() *gdb.Model {
		model := buildCmsArticleModel(ctx, tenantId, !publicOnly)
		if keyword != "" {
			keyword := "%" + strings.TrimSpace(keyword) + "%"
			model = model.Where("(a.title ILIKE ? OR a.summary ILIKE ?)", keyword, keyword)
		}
		if articleType != "" {
			model = model.Where("a.type", articleType)
		}
		if categoryId > 0 {
			model = model.Where("a.category_id", categoryId)
		}
		if publicOnly {
			model = model.Where("a.status", 1)
		} else if status >= 0 {
			model = model.Where("a.status", status)
		}
		if !publicOnly {
			model = applyDataScopeModelCondition(model, dataScopeColumns{
				Alias:        "creator",
				UserIdColumn: "id",
				DeptIdColumn: "dept_id",
			}, dataScope)
		}
		return model
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (page - 1) * pageSize
	var items []v1.CmsArticleItem
	if err := buildModel().
		Fields(cmsArticleListFields()).
		Order("a.sort ASC, a.published_at DESC NULLS LAST, a.id DESC").
		Limit(offset, pageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.CmsArticleItem{}
	}
	return &v1.CmsArticleListRes{Items: items, Total: total}, nil
}

func buildCmsArticleModel(ctx context.Context, tenantId string, withCreator bool) *gdb.Model {
	model := dao.CmsArticle.Ctx(ctx).
		As("a").
		LeftJoin("cms_category c", "c.id = a.category_id AND c.tenant_id = a.tenant_id AND c.deleted_at IS NULL").
		Where("a.tenant_id", tenantId)
	if withCreator {
		model = model.LeftJoin("admin_user creator", "creator.id = a.created_by AND creator.tenant_id = a.tenant_id AND creator.deleted_at IS NULL")
	}
	return model
}

func cmsArticleListFields() string {
	return `a.id, a.category_id, COALESCE(c.name, '') AS category_name,
		a.title, a.slug, a.summary, a.content, a.cover, a.type, a.status, a.sort,
		a.seo_title, a.seo_keywords, a.seo_description, a.published_at, a.created_at`
}

func (s *sCms) softDelete(ctx context.Context, table string, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, table, "target", id); err != nil {
			return err
		}
		switch table {
		case "cms_category":
			if err := softDeleteCmsCategory(ctx, tenantId, userId, id); err != nil {
				return err
			}
		case "cms_article":
			if err := softDeleteCmsArticle(ctx, tenantId, userId, id); err != nil {
				return err
			}
		case "cms_block":
			if err := softDeleteCmsBlock(ctx, tenantId, userId, id); err != nil {
				return err
			}
		default:
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "无效的数据表")
		}
	}
	return nil
}

func softDeleteCmsCategory(ctx context.Context, tenantId string, userId, id int64) error {
	if _, err := dao.CmsCategory.Ctx(ctx).
		Where(do.CmsCategory{Id: id, TenantId: tenantId}).
		Data(do.CmsCategory{DeletedBy: userId}).
		Update(); err != nil {
		return err
	}
	_, err := dao.CmsCategory.Ctx(ctx).Where(do.CmsCategory{Id: id, TenantId: tenantId}).Delete()
	return err
}

func softDeleteCmsArticle(ctx context.Context, tenantId string, userId, id int64) error {
	if _, err := dao.CmsArticle.Ctx(ctx).
		Where(do.CmsArticle{Id: id, TenantId: tenantId}).
		Data(do.CmsArticle{DeletedBy: userId}).
		Update(); err != nil {
		return err
	}
	_, err := dao.CmsArticle.Ctx(ctx).Where(do.CmsArticle{Id: id, TenantId: tenantId}).Delete()
	return err
}

func softDeleteCmsBlock(ctx context.Context, tenantId string, userId, id int64) error {
	if _, err := dao.CmsBlock.Ctx(ctx).
		Where(do.CmsBlock{Id: id, TenantId: tenantId}).
		Data(do.CmsBlock{DeletedBy: userId}).
		Update(); err != nil {
		return err
	}
	_, err := dao.CmsBlock.Ctx(ctx).Where(do.CmsBlock{Id: id, TenantId: tenantId}).Delete()
	return err
}

func normalizeCmsBlockItems(items []v1.CmsBlockItem) {
	for i := range items {
		if items[i].Extra == nil {
			items[i].Extra = map[string]interface{}{}
		}
	}
}

func portalHostFromRequest(ctx context.Context) string {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		return r.Host
	}
	return ""
}
