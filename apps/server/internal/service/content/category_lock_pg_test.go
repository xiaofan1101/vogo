package content

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/lib/pq"

	"vogo/internal/base/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/internal/testutil/sourcecheck"
	"vogo/utility/snowflake"
)

// 往分类下挂文档或子分类与删除分类互斥：保存时的分类校验持有分类行的共享锁，删除分类要拿排他锁，
// 只能等保存提交后再统计子项，不会在校验和插入之间删掉分类、留下指向已删除分类的文档或子分类。
func TestDocumentCategoryValidationBlocksConcurrentDeletePostgres(t *testing.T) {
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	categoryID := snowflake.GenID()
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.cms_category (id, tenant_id, name, slug, type, status)
		VALUES ($1, $2, '加锁分类', $3, 'doc', 1)`, categoryID, tenantID, fmt.Sprintf("lock-%d", categoryID)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.cms_category WHERE tenant_id=$1", tenantID); err != nil {
			t.Errorf("cleanup cms_category: %v", err)
		}
	})
	blocked := errors.New("delete lock blocked as expected")
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if err := tenancy.SetTenantScopeTx(ctx, tx, tenantID); err != nil {
			return err
		}
		if err := ValidateDocumentCategoryTx(ctx, tx, tenantID, categoryID, false); err != nil {
			return err
		}
		return g.DB().Transaction(context.Background(), func(ctx context.Context, other gdb.TX) error {
			if _, err := other.Exec("SET LOCAL lock_timeout = '300ms'"); err != nil {
				return err
			}
			_, err := other.GetValue("SELECT id FROM shared.cms_category WHERE id=$1 FOR UPDATE", categoryID)
			var pqErr *pq.Error
			if errors.As(err, &pqErr) && pqErr.Code == "55P03" {
				return blocked
			}
			return fmt.Errorf("deleting the category was not blocked by a save validating it (err=%v)", err)
		})
	})
	if !errors.Is(err, blocked) {
		t.Fatal(err)
	}
}

func TestDocumentCategoryDeleteLocksBeforeCountingChildren(t *testing.T) {
	body := sourcecheck.MethodBody(t, sourcecheck.Read(t, "cms_document.go"), "DocumentCategoryDelete")
	lock, count := strings.Index(body, "lockDocumentCategoryTx(ctx, tx, tenantID, id, true)"), strings.Index(body, "Count()")
	if lock < 0 || count < 0 || lock > count {
		t.Fatal("DocumentCategoryDelete must take the exclusive category lock before counting children")
	}
}
