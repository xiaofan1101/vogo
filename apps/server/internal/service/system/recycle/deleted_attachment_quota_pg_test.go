package recycle

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// 回收站里的文件已经计入存储用量，恢复不增加用量，不能再按配额拒绝；即使已经超额也能恢复。
func TestRestoringAnAttachmentDoesNotCountItTwiceAgainstTheQuotaPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		tenant := bizctx.TenantID(ctx)
		if _, err := dbmodel.PublicTX(ctx, tx, dao.TenantQuota).Data(do.TenantQuota{Id: fmt.Sprint(utility.GenID()), TenantId: tenant, QuotaKey: "max_storage", QuotaValue: 1}).Insert(); err != nil {
			return err
		}
		id := utility.GenID()
		path := tenant + "/restore/quota.bin"
		if _, err := tx.Exec("INSERT INTO shared.sys_attachment (id, tenant_id, name, url, size, driver, path, deleted_at) VALUES ($1, $2, 'quota.bin', '/quota.bin', $3, 'local', $4, NOW())", id, tenant, 5<<20, path); err != nil {
			return err
		}
		snapshot, err := json.Marshal(systemservice.AttachmentObjectLocator{Version: 1, Driver: "local", Path: path, LocalRoot: "./storage/uploads"})
		if err != nil {
			return err
		}
		if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Data(do.SysAttachmentDeleteQueue{Id: utility.GenID(), TenantId: tenant, AttachmentId: id, Driver: "local", Path: path, Url: string(snapshot), Status: systemservice.AttachmentQueueStatusDone}).Insert(); err != nil {
			return err
		}
		row, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenant, Id: id}).Fields("id,path,driver,size").One()
		if err != nil {
			return err
		}
		proof, err := deletedAttachmentProofTx(ctx, tx, row)
		if err != nil {
			return err
		}
		ctx = context.WithValue(ctx, deletedAttachmentProofKey{}, map[int64]deletedAttachmentProof{id: proof})
		if err := restoreDeletedAttachmentTx(ctx, tx, row); err != nil {
			return fmt.Errorf("restoring a file already counted in the usage must not be rejected by the quota: %w", err)
		}
		return nil
	})
}
