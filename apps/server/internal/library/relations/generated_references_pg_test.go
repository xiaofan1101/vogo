package relations_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/relations"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// missingCategoryKey 是测试里引用列的「父记录不在」提示编码，要是翻译表里有的编码（生成的模块按生成配置填自己的编码）。
const missingCategoryKey = "content.category_not_found"

func categoryReference(id int64) relations.ReferenceValue {
	return relations.ReferenceValue{Column: "category_id", Value: id, MissingKey: missingCategoryKey}
}

func insertCategoryTx(ctx context.Context, tx gdb.TX, tenantID string) (int64, error) {
	id := snowflake.GenID()
	_, err := dao.CmsCategory.Ctx(ctx).TX(tx).Data(do.CmsCategory{
		Id: id, TenantId: tenantID, Name: fmt.Sprintf("引用父记录%d", id), Slug: fmt.Sprintf("ref-parent-%d", id),
		Type: consts.CmsArticleType, Status: consts.StatusEnabled,
	}).Insert()
	return id, err
}

// 代码生成的模块保存带引用列的记录前，按登记的引用逐个确认父记录还在：有效的父记录通过，值为 0 表示没有引用；
// 不存在、已删进回收站（cms_article.category_id 是强关系）、负数都按调用方给的编码拒绝，报给前端；没登记的列是
// 程序错误，不能当成用户输入错误。这里借手写登记的 cms_article.category_id 演示生成的模块会走的同一条路径。
func TestLockReferenceParentsAcceptsOnlyLiveParentsPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		live, err := insertCategoryTx(ctx, tx, consts.DefaultTenantId)
		if err != nil {
			return err
		}
		deleted, err := insertCategoryTx(ctx, tx, consts.DefaultTenantId)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE cms_category SET deleted_at=NOW() WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, deleted); err != nil {
			return err
		}
		if err := relations.LockReferenceParentsTx(ctx, tx, "cms_article", categoryReference(live), categoryReference(0)); err != nil {
			return fmt.Errorf("a live parent and an empty reference were rejected: %w", err)
		}
		for name, value := range map[string]int64{"deleted": deleted, "missing": snowflake.GenID(), "negative": -1} {
			err := relations.LockReferenceParentsTx(ctx, tx, "cms_article", categoryReference(live), categoryReference(value))
			if err := bizfixture.ExpectClientError(err, missingCategoryKey); err != nil {
				return fmt.Errorf("%s parent: %w", name, err)
			}
		}
		err = relations.LockReferenceParentsTx(ctx, tx, "cms_article", relations.ReferenceValue{Column: "author_id", Value: live, MissingKey: missingCategoryKey})
		if err == nil || inputerror.IsClientError(err) {
			return fmt.Errorf("an unregistered reference column must be a programming error, got %v", err)
		}
		return nil
	})
}

// 引用检查对父记录加共享锁，和删除父记录时的 FOR UPDATE 互斥：删除先拿到锁、还没提交时，保存要等它提交，
// 之后看到父记录已删除并拒绝。否则保存会在删除前的引用检查之后写进一条指向已删除父记录的孤儿数据。
func TestLockReferenceParentsWaitsForAConcurrentParentDeletionPostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID})
	var category int64
	if err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		category, err = insertCategoryTx(ctx, tx, tenantID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	contenderErr, err := pgtest.ContendWithHeldLocks(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		// 与删除分类的写法一致：先 FOR UPDATE 锁住父记录，再软删除。
		if _, err := tx.ExecContext(ctx, "SELECT id FROM cms_category WHERE tenant_id=$1 AND id=$2 FOR UPDATE", tenantID, category); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "UPDATE cms_category SET deleted_at=NOW() WHERE tenant_id=$1 AND id=$2", tenantID, category)
		return err
	}, func() error {
		return tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
			return relations.LockReferenceParentsTx(ctx, tx, "cms_article", categoryReference(category))
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := bizfixture.ExpectClientError(contenderErr, missingCategoryKey); err != nil {
		t.Fatalf("a save racing the parent deletion: %v", err)
	}
	deletedAt, err := g.DB().GetValue(ctx, "SELECT deleted_at FROM shared.cms_category WHERE tenant_id=$1 AND id=$2", tenantID, category)
	if err != nil {
		t.Fatal(err)
	}
	if deletedAt.IsEmpty() {
		t.Fatal("the parent deletion did not commit")
	}
}
