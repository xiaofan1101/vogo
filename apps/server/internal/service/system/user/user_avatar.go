package user

import (
	"context"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemattachment "vogo/internal/service/system/attachment"
)

// 后台账号的头像是上传的图片：admin_user 存附件 ID，接口按附件签名下发有时效的访问地址，前端在地址过期前重新读取。
// 格式和大小限制与会员头像一致。

// userAvatarMaxBytes 是头像图片的大小上限。前端裁剪后上传的图片通常只有几十 KB。
const userAvatarMaxBytes int64 = 2 * 1024 * 1024

// userAvatarMIMEByExtension 是允许的头像格式：按扩展名确定应有的类型，再核对文件内容。
var userAvatarMIMEByExtension = map[string]string{
	".jpeg": "image/jpeg",
	".jpg":  "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
}

// validateUserAvatarUpload 检查上传的头像文件：大小、扩展名，以及文件内容确实是扩展名对应的图片。
func validateUserAvatarUpload(file *multipart.FileHeader) error {
	if file == nil {
		return inputerror.New(consts.CodeParamMissing, "user.avatar_required")
	}
	if file.Size <= 0 {
		return inputerror.Invalid("user.avatar_empty")
	}
	if file.Size > userAvatarMaxBytes {
		return inputerror.Invalid("user.avatar_too_large")
	}
	expectedMIME, ok := userAvatarMIMEByExtension[strings.ToLower(filepath.Ext(file.Filename))]
	if !ok {
		return inputerror.Invalid("user.avatar_format_unsupported")
	}
	opened, err := file.Open()
	if err != nil {
		return err
	}
	defer opened.Close()
	header, err := io.ReadAll(io.LimitReader(opened, 512))
	if err != nil {
		return err
	}
	detectedMIME := http.DetectContentType(header)
	if detectedMIME != expectedMIME {
		return inputerror.Invalid("user.avatar_content_mismatch")
	}
	file.Header.Set("Content-Type", detectedMIME)
	return nil
}

// UploadAvatar 上传头像图片并返回附件 ID 和访问地址。上传本身不改任何账号的头像：
// 个人中心随后调用 SetCurrentAvatar，用户管理在保存账号时引用这个附件。
func (s *sUser) UploadAvatar(ctx context.Context, file *multipart.FileHeader) (*model.UserAvatarUploadOutput, error) {
	if err := validateUserAvatarUpload(file); err != nil {
		return nil, err
	}
	attachmentId, err := systemattachment.Attachment().Upload(ctx, &model.AttachmentUploadInput{File: file})
	if err != nil {
		return nil, err
	}
	url, expiresAt := signUserAvatar(ctx, bizctx.TenantIDOrDefault(ctx), attachmentId)
	return &model.UserAvatarUploadOutput{AttachmentId: attachmentId, URL: url, ExpiresAt: expiresAt}, nil
}

// SetCurrentAvatar 设置当前账号的头像；attachmentId 为 0 表示移除头像。
// 头像不属于目录同步的资料，目录账号也可以自己设置。
func (s *sUser) SetCurrentAvatar(ctx context.Context, attachmentId int64) error {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var current struct {
			Id                 int64 `json:"id"`
			AvatarAttachmentId int64 `json:"avatar_attachment_id"`
		}
		if err := dao.AdminUser.Ctx(ctx).TX(tx).
			Fields("id, COALESCE(avatar_attachment_id, 0) AS avatar_attachment_id").
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			LockUpdate().Scan(&current); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		if current.Id == 0 {
			return inputerror.New(consts.CodeUserNotFound, "user.not_found")
		}
		if err := validateUserAvatarAttachmentTx(ctx, tx, tenantId, attachmentId, userId, current.AvatarAttachmentId); err != nil {
			return err
		}
		// 只改头像这一列，不更新修改时间和修改人：换头像不算修改账号资料。
		columns := dao.AdminUser.Columns()
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Unscoped().
			Where(do.AdminUser{Id: userId, TenantId: tenantId}).
			WhereNull(columns.DeletedAt).
			Data(columns.AvatarAttachmentId, userAvatarAttachmentValue(attachmentId)).
			Update()
		return err
	})
}

// validateUserAvatarAttachmentTx 校验要设为头像的附件。头像地址直接签名下发、不经过附件的查看授权，
// 所以只能引用两类附件：账号现有的头像（保持不变，不再校验），或操作人自己上传的、可用的、符合头像要求的图片。
// 不存在和无权引用给同一个提示，不暴露别人的附件是否存在。
func validateUserAvatarAttachmentTx(ctx context.Context, tx gdb.TX, tenantId string, attachmentId, uploaderId, currentAttachmentId int64) error {
	if attachmentId <= 0 || attachmentId == currentAttachmentId {
		return nil
	}
	var attachment struct {
		Id        int64  `json:"id"`
		Size      int64  `json:"size"`
		Ext       string `json:"ext"`
		MimeType  string `json:"mime_type"`
		Status    int    `json:"status"`
		CreatedBy int64  `json:"created_by"`
	}
	if err := dao.SysAttachment.Ctx(ctx).TX(tx).
		Fields("id, size, ext, mime_type, status, COALESCE(created_by, 0) AS created_by").
		Where(do.SysAttachment{Id: attachmentId, TenantId: tenantId}).
		Scan(&attachment); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	expectedMIME, supported := userAvatarMIMEByExtension["."+strings.TrimPrefix(strings.ToLower(attachment.Ext), ".")]
	actualMIME := strings.ToLower(strings.TrimSpace(strings.Split(attachment.MimeType, ";")[0]))
	permitted := uploaderId > 0 && attachment.CreatedBy == uploaderId
	if attachment.Id == 0 || !permitted || attachment.Status != consts.StatusEnabled || attachment.Size <= 0 ||
		attachment.Size > userAvatarMaxBytes || !supported || actualMIME != expectedMIME {
		return inputerror.Invalid("user.avatar_attachment_invalid")
	}
	return nil
}

// userAvatarAttachmentValue 是写进 avatar_attachment_id 的值：0 表示没有头像，写 NULL。
func userAvatarAttachmentValue(attachmentId int64) any {
	if attachmentId <= 0 {
		return gdb.Raw("NULL")
	}
	return attachmentId
}

// newUserAvatarAttachmentId 是新建账号时写的头像附件：0 时不写这一列（保持 NULL）。
func newUserAvatarAttachmentId(attachmentId int64) any {
	if attachmentId <= 0 {
		return nil
	}
	return attachmentId
}

// signUserAvatars 给一页账号批量生成头像访问地址；签名失败时记日志，这一页显示默认头像。
func signUserAvatars(ctx context.Context, tenantId string, items []model.UserItem) {
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if item.AvatarAttachmentId > 0 {
			ids = append(ids, item.AvatarAttachmentId)
		}
	}
	if len(ids) == 0 {
		return
	}
	signed, err := systemattachment.Attachment().SignURLsForTenant(ctx, tenantId, ids)
	if err != nil {
		g.Log().Warningf(ctx, "批量生成后台账号头像访问地址失败 error=%s", safelog.DiagnosticError(err))
	}
	for index := range items {
		if url := signed[items[index].AvatarAttachmentId]; url != nil {
			items[index].Avatar = url.URL
		}
	}
}

// signUserAvatar 生成头像的访问地址和过期时间（Unix 秒）。没有头像或签名失败时返回空地址，页面显示默认头像。
func signUserAvatar(ctx context.Context, tenantId string, attachmentId int64) (string, int64) {
	if attachmentId <= 0 {
		return "", 0
	}
	signed, err := systemattachment.Attachment().SignUrlForTenant(ctx, tenantId, attachmentId)
	if err != nil {
		g.Log().Warningf(ctx, "生成后台账号头像访问地址失败: attachment_id=%d error=%s", attachmentId, safelog.DiagnosticError(err))
		return "", 0
	}
	return signed.URL, signed.ExpiresAt
}
