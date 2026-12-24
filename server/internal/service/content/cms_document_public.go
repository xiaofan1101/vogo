package content

import (
	"context"
	"strconv"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemaccess "vogo/internal/service/system/access"
)

// 门户文档（匿名接口）：目录按层取分类，分类下的文档按页取，都不一次返回整个租户的内容。
// 门户只认分类的有效状态（自己和全部上级分类都启用，见 cms_document_category_tree.go）：停用一个分类，它下面整枝的分类
// 不在目录里出现，其中的文档按分类取不到、搜不到、按别名打不开，首页的 hasDocs 和站点地图也不算它们。

// publicDocumentDefaultPageSize、publicDocumentMaxPageSize 是门户文档列表和搜索每页的默认条数和上限，与接口的校验一致。
const (
	publicDocumentDefaultPageSize = 20
	publicDocumentMaxPageSize     = 50
)

// publicCategoryPageSize 是目录一层每页的分类数（默认值和上限相同），与门户其他匿名列表每页最多 50 条一致。
const publicCategoryPageSize = 50

// publicCategoryPathMaxDepth 是从文档所在分类往上找顶层分类时最多走的层数：数据里有环时到此为止，按看不到处理。
const publicCategoryPathMaxDepth = 32

// publicDocumentPage 把门户文档列表、搜索的页码和每页条数收进有效范围。
func publicDocumentPage(page, pageSize int) (int, int) {
	return clampPublicPage(page, pageSize, publicDocumentDefaultPageSize, publicDocumentMaxPageSize)
}

func clampPublicPage(page, pageSize, defaultSize, maxSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = defaultSize
	}
	return page, min(pageSize, maxSize)
}

// PublicDocumentTree 按页取门户文档目录的一层：上级分类 Pid（0 为顶层）下有效状态为启用的文档分类（上级本身不公开时这一层
// 为空），按排序号、编号排列，每个分类带上直接挂着的已发布文档数和有没有公开的子分类。这是匿名的页面列表：总数只数到 pgmodel.ListTotalCap 个、只能翻看前面这些。
func (s *Service) PublicDocumentTree(ctx context.Context, input *model.CmsDocumentTreeInput) (*model.CmsDocumentTreeOutput, error) {
	if input.Pid < 0 {
		return nil, cmsDocumentParamError("docs.parent_invalid")
	}
	page, pageSize := clampPublicPage(input.Page, input.PageSize, publicCategoryPageSize, publicCategoryPageSize)
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckPortalListPage(page, pageSize); err != nil {
		return nil, err
	}
	params := append(pageParams(page, pageSize), strconv.FormatInt(input.Pid, 10))
	return readPortal(ctx, s, input.TenantId, input.Host, "document-tree", params, func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.CmsDocumentTreeOutput, error) {
		output := model.CmsDocumentTreeOutput{Items: []model.CmsDocumentCategoryItem{}}
		err := tenancy.WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
			buildModel := func() *gdb.Model {
				return s.documentCategoryModel(ctx, tx, site.TenantId, "", consts.StatusEnabled, systemaccess.DataScopeContext{}, true).
					Where("cat.pid", input.Pid)
			}
			total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
			if err != nil {
				return err
			}
			items := []model.CmsDocumentCategoryItem{}
			if err := buildModel().Fields("cat.id, cat.pid, cat.name, cat.slug, cat.sort").
				Order("cat.sort ASC, cat.id ASC").Limit((page-1)*pageSize, pageSize).Scan(&items); err != nil {
				return err
			}
			if output.Items, err = withCategoryCountsTx(ctx, tx, site.TenantId, items); err != nil {
				return err
			}
			output.Total, output.TotalCapped = total, totalCapped
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &output, nil
	})
}

// PublicDocumentList 按页取门户文档目录里一个分类下已发布的文档，顺序是排序号、发布时间倒序、编号倒序；分类不是本租户公开的
// 文档分类（不存在、自己或上级停用）时返回空列表。这是匿名的页面列表：总数只数到 pgmodel.ListTotalCap 条、只能翻看前面这些，不提供精确总数。
func (s *Service) PublicDocumentList(ctx context.Context, input *model.CmsDocumentListInput) (*model.CmsArticleListOutput, error) {
	if input.CategoryId <= 0 {
		return nil, cmsDocumentParamError("content.category_required")
	}
	page, pageSize := publicDocumentPage(input.Page, input.PageSize)
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckPortalListPage(page, pageSize); err != nil {
		return nil, err
	}
	params := append(pageParams(page, pageSize), strconv.FormatInt(input.CategoryId, 10))
	return readPortal(ctx, s, input.TenantId, input.Host, "document-list", params, func(ctx context.Context, site *model.TenantPublicConfigOutput) (*model.CmsArticleListOutput, error) {
		output := model.CmsArticleListOutput{Items: []model.CmsArticleItem{}}
		err := tenancy.WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
			buildModel := func() *gdb.Model {
				return publicDocumentModel(ctx, tx, site.TenantId).Where("a.category_id", input.CategoryId)
			}
			total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
			if err != nil {
				return err
			}
			pageModel, err := pgmodel.LargePage(buildModel(), "a.id", publishedOrder, pgmodel.ListPage{Page: page, Size: pageSize, Total: total, TotalCapped: totalCapped})
			if err != nil {
				return err
			}
			if err := pageModel.Fields("a.id, a.category_id, a.title, a.slug, a.summary").Scan(&output.Items); err != nil {
				return err
			}
			output.Total, output.TotalCapped = total, totalCapped
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &output, nil
	})
}

// withCategoryCountsTx 给一组分类（目录的一页或一条分类链，最多几十个）填上直接挂着的已发布文档数和有没有公开的子分类，
// 各用一条按分类分组的语句，返回新的切片，不改传入的分类。
func withCategoryCountsTx(ctx context.Context, tx gdb.TX, tenantID string, categories []model.CmsDocumentCategoryItem) ([]model.CmsDocumentCategoryItem, error) {
	result := make([]model.CmsDocumentCategoryItem, 0, len(categories))
	if len(categories) == 0 {
		return result, nil
	}
	ids := make([]int64, 0, len(categories))
	for _, category := range categories {
		ids = append(ids, category.Id)
	}
	counts, err := publicDocumentCountsTx(ctx, tx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	parents, err := publicCategoriesWithChildrenTx(ctx, tx, tenantID, ids)
	if err != nil {
		return nil, err
	}
	for _, category := range categories {
		category.DocumentCount = counts[category.Id]
		_, category.HasChildren = parents[category.Id]
		result = append(result, category)
	}
	return result, nil
}

// publicDocumentCountsTx 数这些分类下直接挂着的已发布文档（一条按分类分组的计数，走只收已发布文档的部分索引）。
func publicDocumentCountsTx(ctx context.Context, tx gdb.TX, tenantID string, categoryIDs []int64) (map[int64]int, error) {
	var rows []struct {
		CategoryId    int64 `json:"category_id"`
		DocumentCount int   `json:"document_count"`
	}
	if err := dao.CmsArticle.Ctx(ctx).TX(tx).Fields("category_id, COUNT(1) AS document_count").
		Where(do.CmsArticle{TenantId: tenantID, Type: consts.CmsDocumentType, Status: consts.StatusEnabled}).
		WhereIn("category_id", categoryIDs).
		Group("category_id").Scan(&rows); err != nil {
		return nil, err
	}
	counts := make(map[int64]int, len(rows))
	for _, row := range rows {
		counts[row.CategoryId] = row.DocumentCount
	}
	return counts, nil
}

// publicCategoriesWithChildrenTx 返回这些分类里下面有公开的（有效状态为启用的）文档子分类的那些（一条按上级分组的语句）。
func publicCategoriesWithChildrenTx(ctx context.Context, tx gdb.TX, tenantID string, categoryIDs []int64) (map[int64]struct{}, error) {
	var rows []struct {
		Pid int64 `json:"pid"`
	}
	if err := dao.CmsCategory.Ctx(ctx).TX(tx).Fields("pid").
		Where(do.CmsCategory{TenantId: tenantID, Type: consts.CmsDocumentType, PathStatus: consts.StatusEnabled}).
		WhereIn("pid", categoryIDs).
		Group("pid").Scan(&rows); err != nil {
		return nil, err
	}
	parents := make(map[int64]struct{}, len(rows))
	for _, row := range rows {
		parents[row.Pid] = struct{}{}
	}
	return parents, nil
}

// publicCategoryPathSQL 从文档所在分类沿 pid 往上找到顶层，一条递归查询；最多走 publicCategoryPathMaxDepth 层。
const publicCategoryPathSQL = `WITH RECURSIVE chain AS (
	SELECT id, pid, name, slug, sort, status, 1 AS depth
	FROM cms_category WHERE tenant_id = ? AND id = ? AND type = ? AND deleted_at IS NULL
	UNION ALL
	SELECT p.id, p.pid, p.name, p.slug, p.sort, p.status, chain.depth + 1
	FROM cms_category p JOIN chain ON p.tenant_id = ? AND p.id = chain.pid
	WHERE chain.pid > 0 AND chain.depth < ? AND p.type = ? AND p.deleted_at IS NULL
) SELECT id, pid, name, slug, sort, status FROM chain ORDER BY depth DESC`

type publicCategoryPathRow struct {
	model.CmsDocumentCategoryItem
	Status int `json:"status"`
}

// publicCategoryPathTx 返回从顶层到这个分类的分类链（含它自己），带文档数和有没有子分类。门户能打开的文档所在分类的上级
// 都启用，只有找不到顶层（层数超过 publicCategoryPathMaxDepth、数据里有环）时返回空链，门户这时不展开目录。
func publicCategoryPathTx(ctx context.Context, tx gdb.TX, tenantID string, categoryID int64) ([]model.CmsDocumentCategoryItem, error) {
	var rows []publicCategoryPathRow
	if err := tx.Ctx(ctx).GetScan(&rows, publicCategoryPathSQL, tenantID, categoryID, consts.CmsDocumentType,
		tenantID, publicCategoryPathMaxDepth, consts.CmsDocumentType); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	path := reachableCategoryPath(rows, categoryID)
	if len(path) == 0 {
		return []model.CmsDocumentCategoryItem{}, nil
	}
	return withCategoryCountsTx(ctx, tx, tenantID, path)
}

// reachableCategoryPath 检查从顶层往下的分类链能在目录里一路点到 categoryID：第一个是顶层，每一个都启用、是上一个的子分类，
// 最后一个是 categoryID。能点到时返回链上的分类，否则返回空。
func reachableCategoryPath(rows []publicCategoryPathRow, categoryID int64) []model.CmsDocumentCategoryItem {
	if len(rows) == 0 || rows[0].Pid != 0 || rows[len(rows)-1].Id != categoryID {
		return nil
	}
	path := make([]model.CmsDocumentCategoryItem, 0, len(rows))
	for i, row := range rows {
		if row.Status != consts.StatusEnabled || (i > 0 && row.Pid != rows[i-1].Id) {
			return nil
		}
		path = append(path, row.CmsDocumentCategoryItem)
	}
	return path
}

// publicDocumentModel 是门户能看到的文档：已发布，所在分类是本租户的文档分类且有效状态为启用（自己和全部上级分类都启用）。
// 门户文档的按分类取文档、搜索、详情和首页的 hasDocs 都从这里查。
func publicDocumentModel(ctx context.Context, tx gdb.TX, tenantID string) *gdb.Model {
	return buildCmsArticleModel(ctx, tx, tenantID, false).
		Where("a.type", consts.CmsDocumentType).
		Where("a.status", consts.StatusEnabled).
		Where("c.type", consts.CmsDocumentType).
		Where("c.path_status", consts.StatusEnabled)
}

// publicDocumentsExistTx 判断租户有没有门户能看到的文档：一条找到一行就停的查询，门户据此显示「文档」入口，
// 不用为此取目录。
func publicDocumentsExistTx(ctx context.Context, tx gdb.TX, tenantID string) (bool, error) {
	return publicDocumentModel(ctx, tx, tenantID).Exist()
}
