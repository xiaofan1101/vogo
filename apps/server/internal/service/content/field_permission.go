package content

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/bizctx"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/fieldpolicy"
	"vogo/internal/model/do"
	contentschema "vogo/internal/service/content/schema"
	systemservice "vogo/internal/service/system"
)

// 字段守卫比对文章、文档和文档分类的字段前，先做与写入时相同的创建人数据范围检查：范围外的记录按服务层的
// “无数据权限”返回，不会因提交的字段值猜对猜错而得到不同结果。文档与文章同表。
func init() {
	fieldpolicy.RegisterRecordAccess("cms:article", fieldpolicy.Int64RecordAccess(func(ctx context.Context, tx gdb.TX, id int64) error {
		return validateArticleRecordTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), id)
	}))
	fieldpolicy.RegisterRecordAccess("cms:doc", fieldpolicy.Int64RecordAccess(func(ctx context.Context, tx gdb.TX, id int64) error {
		return validateDocumentArticleTx(ctx, tx, bizctx.TenantIDOrDefault(ctx), id)
	}))
	fieldpolicy.RegisterRecordAccess("cms:doc-category", fieldpolicy.Int64RecordAccess(checkCategoryDataScopeTx))
}

// validateArticleRecordTx 确认 id 是本租户的文章（不是同表的文档），再按创建人数据范围判断操作人能否操作它。
func validateArticleRecordTx(ctx context.Context, tx gdb.TX, tenantID string, id int64) error {
	count, err := dao.CmsArticle.Ctx(ctx).TX(tx).
		Where(do.CmsArticle{Id: id, TenantId: tenantID, Type: contentschema.ArticleType}).Count()
	if err != nil {
		return err
	}
	if count != 1 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文章不存在")
	}
	return checkArticleDataScopeTx(ctx, tx, id)
}

// checkArticleDataScopeTx 判断操作人能否操作文章或文档 id（按创建人数据范围），调用方先确认记录类型。
func checkArticleDataScopeTx(ctx context.Context, tx gdb.TX, id int64) error {
	return systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_article", "a", id)
}

// checkCategoryDataScopeTx 判断操作人能否操作文档分类 id（按创建人数据范围）。
func checkCategoryDataScopeTx(ctx context.Context, tx gdb.TX, id int64) error {
	return systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_category", "cat", id)
}
