package content

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
)

// 文档分类的有效状态（cms_category.path_status）：自己和全部上级分类都启用时为启用，否则为停用。门户文档中心的目录、
// 按分类取文档、搜索、详情、首页的 hasDocs、站点地图都只认它：停用一个分类，它下面整枝的分类和文档都不公开。
// 结果存在分类上，分类新建、改状态、改上级、从回收站恢复时在同一事务里整枝重算，读的时候只看这一列。不在每次请求里沿 pid
// 递归找上级：1000 万档的大租户（9.5 万个文档分类、18 万篇已发布文档）按请求递归时 hasDocs 约 0.17 秒、搜索 0.3–1.1 秒、
// 站点地图 12 秒，存成一列后和只看分类自己的状态一样（hasDocs 0.02–0.07 毫秒、搜索取页 0.3–15 毫秒、站点地图 43–69 毫秒）；
// 停用、启用一个有 400 来个下级的顶层分类整枝重算约 20–50 毫秒。

// documentCategoryTreeLockSuffix 拼在租户号后面，是同一租户改文档分类树（新建、改状态、改上级、恢复）时串行用的
// 事务级咨询锁：整枝重算先读上级的有效状态再写下级，两个事务同时改同一枝的上下级时，不串行的话后提交的一方会按
// 读到的旧状态写下级（例如停用上级的同时启用下级，下级最后仍是启用）。
const documentCategoryTreeLockSuffix = ":doc-category-tree"

// lockDocumentCategoryTreeTx 拿本租户文档分类树的写锁，事务结束时释放。
func lockDocumentCategoryTreeTx(ctx context.Context, tx gdb.TX, tenantID string) error {
	_, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", tenantID+documentCategoryTreeLockSuffix)
	return err
}

// documentCategoryPathStatus 返回分类的有效状态：自己启用、上级的有效状态也是启用（顶层按上级启用算）时为启用。
func documentCategoryPathStatus(status, parentPathStatus int) int {
	if status == consts.StatusEnabled && parentPathStatus == consts.StatusEnabled {
		return consts.StatusEnabled
	}
	return consts.StatusDisabled
}

// documentCategoryParentPathStatusTx 返回上级分类 pid 的有效状态：顶层（pid 为 0）按启用算；上级不存在、已删除或不是
// 文档分类时按停用算（这样的分类在门户目录里也点不到）。
func documentCategoryParentPathStatusTx(ctx context.Context, tx gdb.TX, tenantID string, pid int64) (int, error) {
	if pid == 0 {
		return consts.StatusEnabled, nil
	}
	value, err := dao.CmsCategory.Ctx(ctx).TX(tx).Fields("path_status").
		Where(do.CmsCategory{Id: pid, TenantId: tenantID, Type: consts.CmsDocumentType}).Value()
	if err != nil {
		return 0, err
	}
	if value.IsEmpty() {
		return consts.StatusDisabled, nil
	}
	return value.Int(), nil
}

// documentCategoryPathStatusTx 返回挂在上级 pid 下、状态为 status 的分类应有的有效状态。
func documentCategoryPathStatusTx(ctx context.Context, tx gdb.TX, tenantID string, pid int64, status int) (int, error) {
	parentPathStatus, err := documentCategoryParentPathStatusTx(ctx, tx, tenantID, pid)
	if err != nil {
		return 0, err
	}
	return documentCategoryPathStatus(status, parentPathStatus), nil
}

// 后台按分类筛选时包含本级和所有下级，停用的分类也能管理。UNION 按 ID 去重，遇到环时递归能终止。
func filterDocumentCategoryBranch(query *gdb.Model, tenantID string, categoryID int64) *gdb.Model {
	return query.Where(`a.category_id IN (
		WITH RECURSIVE branch AS (
			SELECT id FROM cms_category
			WHERE tenant_id = ? AND type = ? AND id = ? AND deleted_at IS NULL
			UNION
			SELECT c.id FROM cms_category c JOIN branch ON c.pid = branch.id
			WHERE c.tenant_id = ? AND c.type = ? AND c.deleted_at IS NULL
		)
		SELECT id FROM branch
	)`, tenantID, consts.CmsDocumentType, categoryID, tenantID, consts.CmsDocumentType)
}

// documentCategoryDescendantsSQL 从分类 $2（它自己的有效状态已经写好）往下沿 pid 走完整枝，按「自己启用且上级有效」
// 逐个算出下级的有效状态，只改算出来不一样的行。$3、$4 是启用、停用，$5 是文档分类的类型。UNION 去掉重复的行：
// 数据里有环时走一圈就停。
const documentCategoryDescendantsSQL = `WITH RECURSIVE branch AS (
	SELECT id, path_status
	FROM cms_category WHERE tenant_id = $1 AND id = $2 AND type = $5 AND deleted_at IS NULL
	UNION
	SELECT c.id, (CASE WHEN c.status = $3 AND branch.path_status = $3 THEN $3 ELSE $4 END)::smallint
	FROM cms_category c JOIN branch ON c.tenant_id = $1 AND c.pid = branch.id
	WHERE c.type = $5 AND c.deleted_at IS NULL
) UPDATE cms_category c SET path_status = branch.path_status
FROM branch WHERE c.tenant_id = $1 AND c.id = branch.id AND c.path_status <> branch.path_status`

// refreshDocumentCategoryDescendantsTx 按分类 id 现在的有效状态重算它下面整枝的有效状态。调用方已持有分类树的写锁，
// 并已把这个分类的状态、上级和有效状态一起改好（停用时有效状态必须同一条语句改成停用，表上的检查约束不允许
// 停用的分类有效状态仍是启用）。
func refreshDocumentCategoryDescendantsTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) error {
	_, err := tx.ExecContext(ctx, documentCategoryDescendantsSQL, tenantID, id,
		consts.StatusEnabled, consts.StatusDisabled, consts.CmsDocumentType)
	return err
}

// PrepareDocumentCategoryRestoreTx 在回收站恢复文档分类之前调用（分类还是已删除状态）：上级分类必须还在；按上级现在的
// 有效状态和分类自己的状态重算它的有效状态，删除期间上级可能被停用或启用过。被删除的分类下面没有未删除的子分类
// （删除前要求为空，子分类要等它恢复后才能恢复），所以只算它自己这一行。
func PrepareDocumentCategoryRestoreTx(ctx context.Context, tx gdb.TX, tenantID string, id, pid int64) error {
	if err := lockDocumentCategoryTreeTx(ctx, tx, tenantID); err != nil {
		return err
	}
	if pid > 0 {
		if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, pid, true); err != nil {
			return err
		}
	}
	deleted := func() *gdb.Model {
		return dao.CmsCategory.Ctx(ctx).TX(tx).Unscoped().
			Where(do.CmsCategory{Id: id, TenantId: tenantID, Type: consts.CmsDocumentType}).WhereNotNull("deleted_at")
	}
	var row struct {
		Status int `json:"status"`
	}
	if err := deleted().Fields("status").Scan(&row); err != nil {
		if pgmodel.IsNoRows(err) {
			return cmsDocumentParamError("content.category_not_found")
		}
		return err
	}
	pathStatus, err := documentCategoryPathStatusTx(ctx, tx, tenantID, pid, row.Status)
	if err != nil {
		return err
	}
	_, err = deleted().Data(do.CmsCategory{PathStatus: pathStatus}).Update()
	return err
}
