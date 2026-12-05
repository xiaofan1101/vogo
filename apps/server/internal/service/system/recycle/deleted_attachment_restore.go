package recycle

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/inputerror"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
)

type deletedAttachmentProof struct {
	path, driver string
	size         int64
	locator      systemservice.AttachmentObjectLocator
}

type deletedAttachmentProofKey struct{}

// Authorization and locators are loaded in a short transaction; storage I/O
// happens after it commits. The mutation rechecks the same locator under lock.
func verifyDeletedAttachments(ctx context.Context, ids []int64) (context.Context, error) {
	proofs := map[int64]deletedAttachmentProof{}
	err := tenancy.Service().WithTenantContext(ctx, bizctx.TenantID(ctx), func(ctx context.Context, tx gdb.TX) error {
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
			return inputerror.Invalid("recycle.attachment_unavailable")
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
			return ctx, inputerror.Invalid("recycle.attachment_original_missing")
		}
	}
	return context.WithValue(ctx, deletedAttachmentProofKey{}, proofs), nil
}

func deletedAttachmentProofTx(ctx context.Context, tx gdb.TX, row gdb.Record) (deletedAttachmentProof, error) {
	generated, err := systemservice.IsSystemDeletedAttachmentTx(ctx, tx, bizctx.TenantID(ctx), row["id"].Int64())
	if err != nil {
		return deletedAttachmentProof{}, err
	}
	if generated {
		return deletedAttachmentProof{}, inputerror.Invalid("recycle.attachment_generated")
	}
	root := dao.SysAttachmentDeleteQueue.Ctx(ctx).TX(tx).Where(do.SysAttachmentDeleteQueue{TenantId: bizctx.TenantID(ctx), AttachmentId: row["id"].Int64()})
	blocked, err := root.Where("status <> ? OR purge_requested = TRUE", systemservice.AttachmentQueueStatusDone).Fields("id").Limit(1).LockUpdate().One()
	if err != nil {
		return deletedAttachmentProof{}, err
	}
	if !blocked.IsEmpty() {
		return deletedAttachmentProof{}, inputerror.Invalid("recycle.attachment_purging")
	}
	queue, err := root.Fields("url").Order("id DESC").Limit(1).LockUpdate().One()
	if err != nil {
		return deletedAttachmentProof{}, err
	}
	locator, err := systemservice.AttachmentLocatorFromSnapshot(queue["url"].String(), row["driver"].String(), row["path"].String())
	if err != nil {
		return deletedAttachmentProof{}, inputerror.Invalid("recycle.attachment_locator_incomplete")
	}
	return deletedAttachmentProof{path: row["path"].String(), driver: row["driver"].String(), size: row["size"].Int64(), locator: locator}, nil
}

func verifyDeletedAttachmentObject(ctx context.Context, tenantID string, proof deletedAttachmentProof) error {
	locator := proof.locator
	if locator.Driver == "local" {
		path, err := systemservice.ResolveLocalAttachmentDownloadPath(locator.Path, locator.LocalRoot, tenantID)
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
	if err := systemservice.ValidateRemoteDeleteTarget(locator.Endpoint, locator.Bucket, locator.Path); err != nil {
		return err
	}
	target := fmt.Sprintf("%s/%s/%s", strings.TrimRight(locator.Endpoint, "/"), locator.Bucket, systemservice.EscapeObjectKey(locator.Path))
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, target, nil)
	if err != nil {
		return err
	}
	switch locator.Driver {
	case "s3", "minio":
		creds, err := systemservice.ResolveStorageCredentials(ctx, locator)
		if err != nil {
			return err
		}
		systemservice.SignS3RequestWithToken(req, nil, locator.Region, creds.AccessKey, creds.SecretKey, creds.SessionToken, time.Now())
	case "oss":
		creds, err := systemservice.ResolveStorageCredentials(ctx, locator)
		if err != nil {
			return err
		}
		key, secret := creds.AccessKey, creds.SecretKey
		date := time.Now().UTC().Format(http.TimeFormat)
		req.Header.Set("Date", date)
		systemservice.SignOssRequest(req, locator.Bucket, locator.Path, "", date, key, secret)
	default:
		return fmt.Errorf("unsupported storage driver")
	}
	client, err := systemservice.AttachmentOutboundHTTPClient(ctx)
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
		return inputerror.Invalid("recycle.attachment_not_verified")
	}
	current, err := deletedAttachmentProofTx(ctx, tx, row)
	if err != nil {
		return err
	}
	if current != proof {
		return inputerror.Invalid("recycle.attachment_locator_changed")
	}
	// 回收站里的文件已计入存储用量，恢复不增加用量，不再按配额检查。
	return nil
}
