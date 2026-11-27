package content

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/fieldpolicy"
	systemservice "vogo/internal/service/system"
)

// 字段守卫比对文章、文档和文档分类的字段前，先做与写入时相同的创建人数据范围检查：范围外的记录按服务层的
// “无数据权限”返回，不会因提交的字段值猜对猜错而得到不同结果。文档与文章同表。
func init() {
	fieldpolicy.RegisterRecordAccess("cms:article", fieldpolicy.Int64RecordAccess(checkArticleDataScopeTx))
	fieldpolicy.RegisterRecordAccess("cms:doc", fieldpolicy.Int64RecordAccess(checkArticleDataScopeTx))
	fieldpolicy.RegisterRecordAccess("cms:doc-category", fieldpolicy.Int64RecordAccess(checkCategoryDataScopeTx))
}

// checkArticleDataScopeTx 判断操作人能否操作文章或文档 id（按创建人数据范围）。
func checkArticleDataScopeTx(ctx context.Context, tx gdb.TX, id int64) error {
	return systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_article", "a", id)
}

// checkCategoryDataScopeTx 判断操作人能否操作文档分类 id（按创建人数据范围）。
func checkCategoryDataScopeTx(ctx context.Context, tx gdb.TX, id int64) error {
	return systemservice.CheckCreatorDataScopeAccessTx(ctx, tx, "cms_category", "cat", id)
}
