package recycle

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func TestDeletedDataConcurrentRestoreAndPurgePostgres(t *testing.T) {
	// Concurrency needs committed fixtures visible to separate connections.
	// It must never run against a developer's business database.
	parsed, err := url.Parse(os.Getenv(pgtest.PostgresDSNEnv))
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" || err != nil || !strings.HasPrefix(parsed.Path, "/vogo_deleted_test_") {
		t.Skip("requires a dedicated vogo_deleted_test_* database initialized from current SQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ids := []int64{snowflake.GenID(), snowflake.GenID(), snowflake.GenID()}
	var actor int64
	err = tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		value, err := dao.AdminRole.Ctx(ctx).TX(tx).As("r").
			InnerJoin("admin_user_role ur", "ur.role_id=r.id AND ur.tenant_id=r.tenant_id AND ur.deleted_at IS NULL").
			Where("r.tenant_id", consts.DefaultTenantId).Where("r.code", consts.RoleCodePlatformSuperAdmin).
			Fields("ur.user_id").Limit(1).Value()
		if err != nil {
			return err
		}
		actor = value.Int64()
		if actor <= 0 {
			return errors.New("missing seeded test administrator")
		}
		for index, id := range ids {
			code := fmt.Sprintf("deleted_race_%d", ids[0])
			if index == 2 {
				code += "_purge"
			}
			if _, err := dao.AdminPost.Ctx(ctx).TX(tx).Data(do.AdminPost{Id: id, TenantId: consts.DefaultTenantId,
				Name: "并发删除恢复回归", Code: code, CreatedBy: actor, DeletedBy: actor, DeletedAt: gtime.Now()}).Insert(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tenancy.Service().WithTenantContext(context.Background(), consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
			_, err := dao.AdminPost.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminPost{TenantId: consts.DefaultTenantId}).WhereIn("id", ids).Delete()
			return err
		}); err != nil {
			t.Errorf("cleanup own concurrency fixtures: %v", err)
		}
	})
	ctx = bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: actor})
	race := func(actions ...func() error) {
		t.Helper()
		start, results := make(chan struct{}), make(chan error, len(actions))
		for _, action := range actions {
			go func(action func() error) { <-start; results <- action() }(action)
		}
		close(start)
		successes := 0
		for range actions {
			if err := <-results; err == nil {
				successes++
			}
		}
		if successes != 1 {
			t.Fatalf("concurrent operations succeeded %d times, want exactly one", successes)
		}
	}
	input := func(id int64) *model.DeletedDataMutationInput {
		return &model.DeletedDataMutationInput{Resource: "system:post", Ids: []int64{id}}
	}
	race(func() error { return DeletedData().Restore(ctx, input(ids[0])) }, func() error { return DeletedData().Restore(ctx, input(ids[1])) })
	err = tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		count, err := dao.AdminPost.Ctx(ctx).TX(tx).Where(do.AdminPost{TenantId: consts.DefaultTenantId}).WhereIn("id", ids[:2]).Count()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("concurrent recovery violated active business-key uniqueness")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	race(func() error { return DeletedData().Restore(ctx, input(ids[2])) }, func() error { return DeletedData().Purge(ctx, input(ids[2])) })
	err = tenancy.Service().WithTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		row, err := dao.AdminPost.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminPost{TenantId: consts.DefaultTenantId, Id: ids[2]}).Fields("id,deleted_at").One()
		if err != nil {
			return err
		}
		if !row.IsEmpty() && !row["deleted_at"].IsNil() {
			return errors.New("concurrent restore/purge left an intermediate state")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
