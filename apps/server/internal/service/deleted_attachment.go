package service

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/dbmodel"
	"vogo/internal/model/do"
)

type deletedAttachmentProof struct {
	path, driver string
	size         int64
	locator      attachmentObjectLocator
}
type deletedAttachmentProofKey struct{}

// Authorization and locators are loaded in a short transaction; storage I/O
// happens after it commits. The mutation rechecks the same locator under lock.
func verifyDeletedAttachments(ctx context.Context, ids []int64) (context.Context, error) {
	proofs := map[int64]deletedAttachmentProof{}
	err := Tenant().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
		resource, err := authorizeDeletedData(ctx, "system:attachment", "restore")
		if err != nil {
			return err
		}
		scope, err := currentDeletedDataScopeTx(ctx, tx)
		if err != nil {
			return err
		}
		rows, err := deletedDataQuery(ctx, tx, resource, scope).WhereIn("d.id", ids).Fields("d.id,d.path,d.driver,d.size").All()
		if err != nil {
			return err
		}
		if len(rows) != len(ids) {
			return deletedDataInputError("附件不存在、未删除或无权访问")
		}
		for _, row := range rows {
			proof, err := deletedAttachmentProofTx(ctx, tx, row)
			if err != nil {
				return err
			}
			proofs[row["id"].Int64()] = proof
		}
		return nil
	})
	if err != nil {
		return ctx, err
	}
	for _, proof := range proofs {
		if err := verifyDeletedAttachmentObject(ctx, bizctx.TenantID(ctx), proof); err != nil {
			return ctx, deletedDataInputError("原文件不存在、内容大小已变化或无法验证，不能恢复")
		}
	}
	return context.WithValue(ctx, deletedAttachmentProofKey{}, proofs), nil
}

func deletedAttachmentProofTx(ctx context.Context, tx gdb.TX, row gdb.Record) (deletedAttachmentProof, error) {
	root := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: bizctx.TenantID(ctx), AttachmentId: row["id"].Int64()})
	blocked, err := root.Where("status <> ? OR purge_requested = TRUE", attachmentQueueStatusDone).Fields("id").Limit(1).LockUpdate().One()
	if err != nil {
		return deletedAttachmentProof{}, err
	}
	if !blocked.IsEmpty() {
		return deletedAttachmentProof{}, deletedDataInputError("文件正在清理或已请求永久删除，不能恢复")
	}
	queue, err := root.Fields("url").Order("id DESC").Limit(1).LockUpdate().One()
	if err != nil {
		return deletedAttachmentProof{}, err
	}
	locator, err := attachmentLocatorFromSnapshot(queue["url"].String(), row["driver"].String(), row["path"].String())
	if err != nil {
		return deletedAttachmentProof{}, deletedDataInputError("原文件定位信息不完整，不能保证恢复")
	}
	return deletedAttachmentProof{path: row["path"].String(), driver: row["driver"].String(), size: row["size"].Int64(), locator: locator}, nil
}

func verifyDeletedAttachmentObject(ctx context.Context, tenantID string, proof deletedAttachmentProof) error {
	locator := proof.locator
	if locator.Driver == "local" {
		path, err := resolveLocalAttachmentDownloadPath(locator.Path, locator.LocalRoot, tenantID)
		if err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() != proof.size {
			return fmt.Errorf("attachment object mismatch")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := validateRemoteDeleteTarget(locator.Endpoint, locator.Bucket, locator.Path); err != nil {
		return err
	}
	target := fmt.Sprintf("%s/%s/%s", strings.TrimRight(locator.Endpoint, "/"), locator.Bucket, escapeObjectKey(locator.Path))
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	if err != nil {
		return err
	}
	switch locator.Driver {
	case "s3", "minio":
		creds, err := resolveS3CredentialsForTenantOutsideTransaction(ctx, tenantID, locator.Driver)
		if err != nil {
			return err
		}
		signS3RequestWithToken(req, nil, locator.Region, creds.AccessKey, creds.SecretKey, creds.SessionToken, time.Now())
	case "oss":
		key := g.Cfg().MustGet(ctx, "upload.oss.accessKey", "").String()
		secret := g.Cfg().MustGet(ctx, "upload.oss.secretKey", "").String()
		if key == "" || secret == "" {
			return fmt.Errorf("missing storage credentials")
		}
		date := time.Now().UTC().Format(http.TimeFormat)
		req.Header.Set("Date", date)
		signOssRequest(req, locator.Bucket, locator.Path, "", date, key, secret)
	default:
		return fmt.Errorf("unsupported storage driver")
	}
	client, err := attachmentOutboundHTTPClient(ctx)
	if err != nil {
		return err
	}
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength != proof.size {
		return fmt.Errorf("attachment object unavailable")
	}
	return nil
}

func restoreDeletedAttachmentTx(ctx context.Context, tx gdb.TX, row gdb.Record) error {
	proofs, _ := ctx.Value(deletedAttachmentProofKey{}).(map[int64]deletedAttachmentProof)
	proof, ok := proofs[row["id"].Int64()]
	if !ok {
		return deletedDataInputError("附件尚未完成原文件验证")
	}
	current, err := deletedAttachmentProofTx(ctx, tx, row)
	if err != nil {
		return err
	}
	if current != proof {
		return deletedDataInputError("文件定位已变化，请重新验证")
	}
	if err := ensureAttachmentQuotaAvailableTx(ctx, tx, bizctx.TenantID(ctx), row["size"].Int64()); err != nil {
		return err
	}
	return nil
}

func ensureAttachmentQuotaAvailableTx(ctx context.Context, tx gdb.TX, tenantID string, size int64) error {
	tenant, err := dbmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: tenantID}).Fields("id").LockUpdate().One()
	if err != nil {
		return err
	}
	if tenant.IsEmpty() {
		return deletedDataInputError("当前租户不可用")
	}
	return Tenant().EnsureQuotaAvailable(ctx, tenantID, "max_storage", bytesToMegabytes(size))
}

func softDeleteAttachmentsRetainingObjectsTx(ctx context.Context, tx gdb.TX, ids []int64) error {
	for _, id := range ids {
		if err := RestrictDeletedDataChildrenTx(ctx, tx, "sys_attachment", id); err != nil {
			return err
		}
		if err := validateAttachmentPublicReferencesTx(ctx, tx, id); err != nil {
			return err
		}
		root := dao.SysAttachment.Ctx(ctx).TX(tx).Where(do.SysAttachment{TenantId: bizctx.TenantID(ctx), Id: id})
		if _, err := root.Data(do.SysAttachment{DeletedBy: bizctx.UserID(ctx)}).Update(); err != nil {
			return err
		}
		if _, err := root.Delete(); err != nil {
			return err
		}
	}
	return nil
}

func validateAttachmentPublicReferencesTx(ctx context.Context, tx gdb.TX, id int64) error {
	for _, query := range []*gdb.Model{dbmodel.PublicTX(ctx, tx, dao.TenantContract), dbmodel.PublicTX(ctx, tx, dao.TenantInvoice)} {
		found, err := query.Unscoped().Where("tenant_id", bizctx.TenantID(ctx)).Where("attachment_id", id).Fields("id").Limit(1).LockUpdate().One()
		if err != nil {
			return err
		}
		if !found.IsEmpty() {
			return deletedDataInputError("文件仍被合同或发票引用")
		}
	}
	return nil
}

func requestAttachmentPurgeTx(ctx context.Context, tx gdb.TX, id int64) error {
	if err := validateAttachmentPublicReferencesTx(ctx, tx, id); err != nil {
		return err
	}
	queue := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: bizctx.TenantID(ctx), AttachmentId: id})
	row, err := queue.Fields("id,status,purge_requested,url,driver,path").Order("id DESC").Limit(1).LockUpdate().One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return deletedDataInputError("缺少文件清理定位信息，不能请求永久删除")
	}
	if _, err := attachmentLocatorFromSnapshot(row["url"].String(), row["driver"].String(), row["path"].String()); err != nil {
		return deletedDataInputError("文件定位快照无效")
	}
	if row["purge_requested"].Bool() && (row["status"].String() == attachmentQueueStatusPending || row["status"].String() == attachmentQueueStatusProcessing) {
		return nil
	}
	_, err = queue.Where("id", row["id"].Int64()).Data(do.SysAttachmentDeleteQueue{PurgeRequested: true, Status: attachmentQueueStatusPending, RetryCount: 0, Error: ""}).Update()
	return err
}

func finalizeAttachmentPurgeTx(ctx context.Context, tx gdb.TX, tenantID string, queueID int64) error {
	row, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantID, Id: queueID, PurgeRequested: true, Status: attachmentQueueStatusDone}).Fields("attachment_id").One()
	if err != nil {
		return err
	}
	if row.IsEmpty() {
		return nil
	}
	id := row["attachment_id"].Int64()
	// Queue owns the immutable locator until object deletion is confirmed.
	state, err := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantID, Id: id}).Fields("id,deleted_at").LockUpdate().One()
	if err != nil {
		return err
	}
	if !state.IsEmpty() && state["deleted_at"].IsNil() {
		return deletedDataInputError("附件状态已变化，不能清除定位快照")
	}
	root := dao.SysAttachment.Ctx(ctx).TX(tx).Unscoped().Where(do.SysAttachment{TenantId: tenantID, Id: id}).WhereNotNull("deleted_at")
	if _, err := root.Delete(); err != nil {
		return err
	}
	_, err = dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: tenantID, AttachmentId: id}).Delete()
	return err
}
