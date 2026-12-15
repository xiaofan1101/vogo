package attachment

import (
	"context"
	"errors"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

// CleanupExpiredChunkUploadsCron 删除超过 24 小时没有新分片的续传记录：放弃对象存储里的分片上传或删除本地分片，再删除记录；
// 已完成、已失败的记录保留 24 小时供浏览器查看结果后删除。由每小时的运维清理任务调用。
func CleanupExpiredChunkUploadsCron(ctx context.Context) error {
	return Attachment().cleanupExpiredChunkUploads(ctx, time.Now())
}

func (s *sAttachment) cleanupExpiredChunkUploads(ctx context.Context, now time.Time) error {
	scopes, err := tenancy.Service().ListWritableTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	cutoff := gtime.New(now.Add(-attachmentChunkIdleExpiry))
	var failures []error
	for _, scope := range scopes {
		var rows []entity.SysAttachmentChunkUpload
		err := WithAttachmentTenantTransaction(ctx, scope.Id, gdb.PropagationRequiresNew, func(ctx context.Context, tx gdb.TX) error {
			return dao.SysAttachmentChunkUpload.Ctx(ctx).TX(tx).
				Where(do.SysAttachmentChunkUpload{TenantId: scope.Id}).WhereLT("active_at", cutoff).
				Order("active_at ASC").Limit(attachmentChunkCleanupBatch).Scan(&rows)
		})
		if err != nil {
			failures = append(failures, err)
			continue
		}
		for _, row := range rows {
			// 合并中的记录心跳还新时不动，等合并结束。
			if row.Status == chunkUploadStatusMerging && !chunkMergeStale(row, now) {
				continue
			}
			if _, err := s.removeChunkUpload(ctx, row, i18n.M("upload.chunk_expired"), cutoff); err != nil {
				g.Log().Warningf(ctx, "清理过期的大文件续传记录失败 tenantId=%s uploadId=%d error=%s", scope.Id, row.Id, safelog.DiagnosticError(err))
				failures = append(failures, err)
			}
		}
	}
	return errors.Join(failures...)
}
