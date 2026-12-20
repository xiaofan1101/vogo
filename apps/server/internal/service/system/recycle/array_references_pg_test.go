package recycle

import (
	"context"
	"fmt"
	"strconv"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/relations"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func TestRecycleArrayReferencesPostgres(t *testing.T) {
	registered := relations.TenantRestoreReferenceColumns["admin_notice"]
	relations.RegisterGeneratedArrayReference("admin_notice", "target_ids", "sys_attachment")
	t.Cleanup(func() {
		if registered == nil {
			delete(relations.TenantRestoreReferenceColumns, "admin_notice")
		} else {
			relations.TenantRestoreReferenceColumns["admin_notice"] = registered
		}
	})
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		first, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "first.png", "png")
		if err != nil {
			return err
		}
		last, err := bizfixture.InsertTestAttachment(ctx, tx, f.Actor, "last.png", "png")
		if err != nil {
			return err
		}
		ids := []string{strconv.FormatInt(first, 10), strconv.FormatInt(last, 10)}
		childID := snowflake.GenID()
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Data(do.AdminNotice{Id: childID, TenantId: consts.DefaultTenantId, Title: "array", TargetIds: gjson.New(ids)}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{Id: childID, TenantId: consts.DefaultTenantId}).Delete(); err != nil {
			return err
		}
		if err := relations.RestrictDeletedDataChildrenTx(ctx, tx, "sys_attachment", last); err != nil {
			return fmt.Errorf("deleted child must not block soft deletion: %w", err)
		}
		if err := bizfixture.ExpectClientError(relations.ValidateDeletedDataReferences(ctx, tx, "sys_attachment", last, false), "relations.purge_dependents_exist"); err != nil {
			return err
		}
		row, err := dao.AdminNotice.Ctx(ctx).TX(tx).Unscoped().Where(do.AdminNotice{Id: childID, TenantId: consts.DefaultTenantId}).One()
		if err != nil {
			return err
		}
		if err := validateDeletedDataParents(ctx, tx, "admin_notice", row); err != nil {
			return fmt.Errorf("valid parents rejected: %w", err)
		}
		if _, err := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{Id: last, TenantId: consts.DefaultTenantId}).Delete(); err != nil {
			return err
		}
		return bizfixture.ExpectClientError(validateDeletedDataParents(ctx, tx, "admin_notice", row), "recycle.dependency_missing")
	})
}
