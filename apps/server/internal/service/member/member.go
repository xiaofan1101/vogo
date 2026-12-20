package member

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"math/big"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemattachment "vogo/internal/service/system/attachment"
	configservice "vogo/internal/service/system/config"
	runtimeservice "vogo/internal/service/tenant/runtime"
)

type MemberService struct {
	attachmentSvc    *systemattachment.Service
	configSvc        *configservice.Service
	tenantRuntimeSvc *runtimeservice.Service
}

const (
	memberAvatarMaxBytes          int64 = 2 * 1024 * 1024
	memberUserIDGenerationRetries       = 5
	memberUserIDLength                  = 10
)

const memberUserIDAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

var errGeneratedMemberUserIDConflict = errors.New("generated member user id conflict")

var memberAvatarMIMEByExtension = map[string]string{
	".jpeg": "image/jpeg",
	".jpg":  "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
}

func NewMemberService() *MemberService {
	return &MemberService{
		attachmentSvc:    systemattachment.Default(),
		configSvc:        configservice.New(),
		tenantRuntimeSvc: runtimeservice.New(),
	}
}

func normalizeMemberIdentity(identity string) string {
	return strings.ToLower(strings.TrimSpace(identity))
}

func isValidMemberIdentity(identity string) bool {
	return normalizeMemberIdentity(identity) != ""
}

func validateMemberStoredValues(gender, status int) error {
	if gender < 0 || gender > 2 {
		return inputerror.New(consts.CodeParamInvalid, "member.gender_invalid")
	}
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "member.status_invalid")
	}
	return nil
}

func validateMemberLevelValues(pointsMin int64, discount float64, status int) error {
	if pointsMin < 0 {
		return inputerror.New(consts.CodeParamInvalid, "member.level_points_min_negative")
	}
	if discount < 0 || discount > 1 {
		return inputerror.New(consts.CodeParamInvalid, "member.level_discount_invalid")
	}
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "member.level_status_invalid")
	}
	return nil
}

func generateMemberUserID() (string, error) {
	for {
		value := make([]byte, memberUserIDLength)
		hasLetter := false
		hasDigit := false
		for index := range value {
			randomIndex, err := rand.Int(rand.Reader, big.NewInt(int64(len(memberUserIDAlphabet))))
			if err != nil {
				return "", err
			}
			value[index] = memberUserIDAlphabet[randomIndex.Int64()]
			hasLetter = hasLetter || value[index] >= 'a' && value[index] <= 'z'
			hasDigit = hasDigit || value[index] >= '0' && value[index] <= '9'
		}
		if hasLetter && hasDigit {
			return string(value), nil
		}
	}
}

func insertMemberWithGeneratedUserID(generate func() (string, error), insert func(string) error) (string, error) {
	for range memberUserIDGenerationRetries {
		userID, err := generate()
		if err != nil {
			return "", err
		}
		if err = insert(userID); err == nil {
			return userID, nil
		} else if !isMemberUserIDConflict(err) {
			return "", err
		}
	}
	return "", inputerror.New(consts.CodeUserExists, "member.user_id_conflict")
}

func insertMemberInNestedTransaction(ctx context.Context, tx gdb.TX, data do.TenantMember) error {
	return tx.TransactionWithOptions(ctx, gdb.TxOptions{
		Propagation: gdb.PropagationNested,
	}, func(ctx context.Context, nestedTx gdb.TX) error {
		_, err := dao.TenantMember.Ctx(ctx).TX(nestedTx).Data(data).Insert()
		return err
	})
}

func parseMemberBirthday(value string) (*gtime.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return nil, inputerror.New(consts.CodeParamInvalid, "member.birthday_format_invalid")
	}
	return gtime.NewFromTime(parsed), nil
}

func isMemberUserIDConflict(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errGeneratedMemberUserIDConflict) {
		return true
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return string(pqErr.Code) == "23505" && pqErr.Constraint == "uk_tenant_member_user_id"
	}
	return strings.Contains(strings.ToLower(err.Error()), "uk_tenant_member_user_id")
}

func validateMemberAvatarUpload(file *multipart.FileHeader) error {
	if file == nil {
		return inputerror.New(consts.CodeParamMissing, "member.avatar_required")
	}
	if file.Size <= 0 {
		return inputerror.New(consts.CodeParamInvalid, "member.avatar_empty")
	}
	if file.Size > memberAvatarMaxBytes {
		return inputerror.New(consts.CodeParamInvalid, "member.avatar_too_large")
	}
	expectedMIME, ok := memberAvatarMIMEByExtension[strings.ToLower(filepath.Ext(file.Filename))]
	if !ok {
		return inputerror.New(consts.CodeParamInvalid, "member.avatar_format_unsupported")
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
		return inputerror.New(consts.CodeParamInvalid, "member.avatar_content_mismatch")
	}
	file.Header.Set("Content-Type", detectedMIME)
	return nil
}

func nowString() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func registerClientIpFromContext(ctx context.Context) string {
	return bizctx.ClientIP(ctx)
}

// validateMemberAvatarAttachment 校验会员头像附件。头像地址按租户签名直接下发、不经过附件授权，
// 所以只能引用两类附件：会员现有头像（currentAttachmentId，保持不变、不再校验），或 uploaderId 上传的图片。
// 附件表只用 created_by 记录上传人、没有用途字段，头像上传也按操作人记录 created_by，这是能确认来源的最窄条件。
// 门户没有头像上传入口，会员也不是附件上传人，门户传 uploaderId=0，只能保留或清除现有头像。
func validateMemberAvatarAttachment(ctx context.Context, tx gdb.TX, tenantId string, attachmentId, uploaderId, currentAttachmentId int64) error {
	// 保留现有头像不是新的引用，不再校验附件本身：头像文件被删除或停用后，会员资料的其他字段仍可保存。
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
	expectedMIME, supported := memberAvatarMIMEByExtension["."+strings.TrimPrefix(strings.ToLower(attachment.Ext), ".")]
	actualMIME := strings.ToLower(strings.TrimSpace(strings.Split(attachment.MimeType, ";")[0]))
	permitted := uploaderId > 0 && attachment.CreatedBy == uploaderId
	// 无权引用与不存在使用同一提示，不暴露其他附件是否存在。
	if attachment.Id == 0 || !permitted || attachment.Status != consts.StatusEnabled || attachment.Size <= 0 || attachment.Size > memberAvatarMaxBytes || !supported || actualMIME != expectedMIME {
		return inputerror.New(consts.CodeParamInvalid, "member.avatar_attachment_invalid")
	}
	return nil
}

func memberAvatarURL(ctx context.Context, tenantId string, attachmentId int64) string {
	if attachmentId <= 0 {
		return ""
	}
	result, err := systemattachment.Default().SignUrlForTenant(ctx, tenantId, attachmentId)
	if err != nil {
		g.Log().Warningf(ctx, "生成会员头像访问地址失败: attachment_id=%d error=%s", attachmentId, safelog.DiagnosticError(err))
		return ""
	}
	return result.URL
}

func (s *MemberService) UploadAvatar(ctx context.Context, input *model.MemberAvatarUploadInput) (*model.MemberAvatarUploadOutput, error) {
	var file *multipart.FileHeader
	if input != nil {
		file = input.File
	}
	if err := validateMemberAvatarUpload(file); err != nil {
		return nil, err
	}
	attachmentId, err := s.attachmentSvc.Upload(ctx, &model.AttachmentUploadInput{File: file})
	if err != nil {
		return nil, err
	}
	signed, err := s.attachmentSvc.SignUrlForTenant(ctx, bizctx.TenantIDOrDefault(ctx), attachmentId)
	if err != nil {
		g.Log().Warningf(ctx, "生成会员头像访问地址失败: attachment_id=%d error=%s", attachmentId, safelog.DiagnosticError(err))
		return &model.MemberAvatarUploadOutput{AttachmentId: attachmentId}, nil
	}
	return &model.MemberAvatarUploadOutput{AttachmentId: attachmentId, URL: signed.URL}, nil
}
