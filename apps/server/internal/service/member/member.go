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
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"
	"github.com/lib/pq"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/fieldpolicy"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/listfilter"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/relations"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/service/audituser"
	membersessions "vogo/internal/service/member/sessioncache"
	systemaccess "vogo/internal/service/system/access"
	systemattachment "vogo/internal/service/system/attachment"
	systemconfig "vogo/internal/service/system/config"
	systemcredential "vogo/internal/service/system/credential"
	systemcsvio "vogo/internal/service/system/csvio"
	systemsession "vogo/internal/service/system/session"
	systemuser "vogo/internal/service/system/user"
	tenantruntime "vogo/internal/service/tenant/runtime"
	"vogo/utility/batchids"
	"vogo/utility/passwordcheck"
	phonevalidation "vogo/utility/phone"
	"vogo/utility/snowflake"
)

type sMember struct{}

const (
	memberAvatarMaxBytes          int64 = 2 * 1024 * 1024
	memberUserIDGenerationRetries       = 5
	memberUserIDLength                  = 10
)

const memberUserIDAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

const portalMemberInsertSQL = `
	INSERT INTO tenant_member
		(id,tenant_id,user_id,username,phone,password,nickname,real_name,birthday,status,register_at,register_ip,
		 terms_version,privacy_version,legal_accepted_at)
	VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	ON CONFLICT (tenant_id,user_id) DO NOTHING`

var errGeneratedMemberUserIDConflict = errors.New("generated member user id conflict")

var memberAvatarMIMEByExtension = map[string]string{
	".jpeg": "image/jpeg",
	".jpg":  "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
}

var memberService = &sMember{}

func Member() *sMember {
	return memberService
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

func insertPortalMemberTx(ctx context.Context, tx gdb.TX, data do.TenantMember) error {
	result, err := tx.ExecContext(ctx, portalMemberInsertSQL,
		data.Id, data.TenantId, data.UserId, data.Username, data.Phone, data.Password,
		data.Nickname, data.RealName, data.Birthday, data.Status, data.RegisterAt, data.RegisterIp,
		data.TermsVersion, data.PrivacyVersion, data.LegalAcceptedAt,
	)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return errGeneratedMemberUserIDConflict
	}
	return nil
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
	result, err := systemattachment.Attachment().SignUrlForTenant(ctx, tenantId, attachmentId)
	if err != nil {
		g.Log().Warningf(ctx, "生成会员头像访问地址失败: attachment_id=%d error=%s", attachmentId, safelog.DiagnosticError(err))
		return ""
	}
	return result.URL
}

func (s *sMember) UploadAvatar(ctx context.Context, input *model.MemberAvatarUploadInput) (*model.MemberAvatarUploadOutput, error) {
	var file *multipart.FileHeader
	if input != nil {
		file = input.File
	}
	if err := validateMemberAvatarUpload(file); err != nil {
		return nil, err
	}
	attachmentId, err := systemattachment.Attachment().Upload(ctx, &model.AttachmentUploadInput{File: file})
	if err != nil {
		return nil, err
	}
	signed, err := systemattachment.Attachment().SignUrlForTenant(ctx, bizctx.TenantIDOrDefault(ctx), attachmentId)
	if err != nil {
		g.Log().Warningf(ctx, "生成会员头像访问地址失败: attachment_id=%d error=%s", attachmentId, safelog.DiagnosticError(err))
		return &model.MemberAvatarUploadOutput{AttachmentId: attachmentId}, nil
	}
	return &model.MemberAvatarUploadOutput{AttachmentId: attachmentId, URL: signed.URL}, nil
}

// List 获取租户会员列表。
func (s *sMember) List(ctx context.Context, req *model.MemberListInput) (*model.MemberListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些（导出复用 listTx，不带这个标记）。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, req.Page, req.PageSize); err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	result, err := s.listSnapshot(ctx, req)
	if err != nil {
		return nil, err
	}
	attachmentIDs := make([]int64, 0, len(result.Items))
	for _, item := range result.Items {
		if item.AvatarAttachmentId > 0 {
			attachmentIDs = append(attachmentIDs, item.AvatarAttachmentId)
		}
	}
	signedURLs, signErr := systemattachment.Attachment().SignURLsForTenant(ctx, tenantId, attachmentIDs)
	if signErr != nil {
		g.Log().Warningf(ctx, "批量生成会员头像访问地址失败 error=%s", safelog.DiagnosticError(signErr))
	}
	for index := range result.Items {
		if signed := signedURLs[result.Items[index].AvatarAttachmentId]; signed != nil {
			result.Items[index].AvatarUrl = signed.URL
		}
	}
	return result, nil
}

func (s *sMember) listSnapshot(ctx context.Context, req *model.MemberListInput) (*model.MemberListOutput, error) {
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var result *model.MemberListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, err = s.listTx(ctx, tx, tenantId, req, memberListOptions{withTotal: true})
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// memberListOptions 是导出逐页读取时对会员列表查询的调整，页面列表用 withTotal: true。
type memberListOptions struct {
	// withTotal 为 false 时不数总数（Total 为 0）：导出逐页读到不满一页为止，用不着每页都把符合条件的会员重新数一遍。
	withTotal bool
	// after 非空时取排在这个会员后面的一页（游标的列和方向须与列表完全一致），忽略 req.Page：
	// 按页码跳过前面的行时，越往后的页要跳过的行越多，带筛选条件时翻到第几百页要几秒。
	after *memberListCursor
	// 已预检的导出总数只用于选择查询方式，查询本身仍按当前权限与筛选条件取数。
	expectedTotal *int
}

// memberListCursor 是导出读到的上一页最后一个会员的排序键。
type memberListCursor struct {
	username  string
	createdAt *gtime.Time
	id        int64
}

func (s *sMember) listTx(ctx context.Context, tx gdb.TX, tenantId string, req *model.MemberListInput, opts memberListOptions) (*model.MemberListOutput, error) {
	dataScope, err := systemaccess.CurrentDataScopeTx(ctx, tx)
	if err != nil {
		return nil, err
	}

	ctx, policyErr := systemaccess.PrepareExportReadContext(ctx, "member:tenant-member", req)
	if policyErr != nil {
		return nil, policyErr
	}
	fieldPermissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return nil, err
	}
	filters, err := listfilter.Prepare(ctx, tx, tenantId, "member", req.Filters, func(field string) bool { return fieldPermissions.CanView("member:tenant-member", field) })
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		// 连表的等级、分组、创建人在 ON 里已经只匹配未删除的行。Unscoped 不让 GoFrame 再给这三张表在 WHERE 里补
		// 「deleted_at IS NULL」：那几条恒为真，却让数据库在只数总数时省不掉这几次连表（500 万会员时总数要多花 1.6 秒）；
		// 会员自己的「未删除」条件显式写上。
		model := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().
			As("m").
			LeftJoin("tenant_member_level l", "l.id = m.level_id AND l.tenant_id = m.tenant_id AND l.deleted_at IS NULL").
			LeftJoin("tenant_member_group member_group", "member_group.id = m.group_id AND member_group.tenant_id = m.tenant_id AND member_group.deleted_at IS NULL").
			LeftJoin("admin_user creator", "creator.id = m.created_by AND creator.tenant_id = m.tenant_id AND creator.deleted_at IS NULL").
			Where("m.tenant_id", tenantId).
			WhereNull("m.deleted_at")
		if req.Status >= 0 {
			model = model.Where("m.status", req.Status)
		}
		if req.LevelId > 0 {
			model = model.Where("m.level_id", req.LevelId)
		}
		if req.GroupId > 0 {
			model = model.Where("m.group_id", req.GroupId)
		}
		return systemaccess.ApplyDataScopeModelCondition(model, systemaccess.DataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	scoped := filters.Apply(baseModel())
	search, err := prepareMemberKeyword(ctx, tx, scoped, fieldPermissions, req.Keyword, opts.withTotal)
	if err != nil {
		return nil, err
	}
	buildModel := func() *gdb.Model { return search.apply(scoped.Clone()) }
	total, totalCapped := 0, false
	if opts.withTotal {
		if total, totalCapped, err = pgmodel.ListTotal(ctx, buildModel()); err != nil {
			return nil, err
		}
	}

	pageQuery := buildModel()
	if opts.after != nil {
		switch {
		case !listfilter.Active(ctx, "member"):
			pageQuery = pageQuery.Where("(m.created_at, m.id) < (?, ?)", opts.after.createdAt, opts.after.id)
		case listfilter.Descending(ctx, "member"):
			pageQuery = pageQuery.Where("(LOWER(m.username), m.id) < (LOWER(?), ?)", opts.after.username, opts.after.id)
		default:
			pageQuery = pageQuery.Where("(LOWER(m.username), m.id) > (LOWER(?), ?)", opts.after.username, opts.after.id)
		}
	}
	// 关键词命中稀疏时，沿用户名索引逐行检查可能要扫过百万条才能凑够一页。
	// 先用关键词索引找少量候选。探测多取一条，超出时完全不限制 ID，不能截掉排序范围。
	const candidateLimit = 1000
	small := opts.withTotal && !totalCapped && total <= candidateLimit ||
		!opts.withTotal && (opts.expectedTotal == nil || *opts.expectedTotal <= candidateLimit)
	usernameOrder := listfilter.Active(ctx, "member")
	if small && req.Keyword != "" && usernameOrder {
		ids, err := pageQuery.Clone().Fields("m.id").Limit(candidateLimit + 1).Array()
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			pageQuery = pageQuery.Where("1 = 0")
		} else if len(ids) <= candidateLimit {
			pageQuery = pageQuery.WhereIn("m.id", ids)
		}
	}
	order := listfilter.Order(ctx, "member", "m.", "m.created_at DESC, m.id DESC")
	switch {
	case opts.withTotal && search.combined && !usernameOrder:
		ids := memberKeywordPageIDs(ctx, tx, scoped, pageQuery, order, req.Page, req.PageSize)
		pageQuery = pageQuery.WhereIn("m.id", ids)
	case opts.withTotal:
		pageQuery = pageQuery.Page(req.Page, req.PageSize)
	default:
		// 导出直接从上批游标向后取，不使用页码或偏移量。
		pageQuery = pageQuery.Limit(req.PageSize)
	}
	var items []model.MemberItem
	if err := pageQuery.
		Fields(`m.id, m.user_id, m.username, m.phone, m.email, m.email_verified_at IS NOT NULL AS email_verified, m.nickname, m.real_name,
				COALESCE(m.avatar_attachment_id, 0) AS avatar_attachment_id, m.gender,
			        COALESCE(TO_CHAR(m.birthday, 'YYYY-MM-DD'), '') AS birthday,
			        COALESCE(m.level_id, 0) AS level_id, COALESCE(l.name, '') AS level_name,
		        COALESCE(m.group_id, 0) AS group_id, COALESCE(member_group.name, '') AS group_name,
		        m.mfa_enabled_at IS NOT NULL AS mfa_enabled, (m.local_login_enabled AND m.password <> '') AS has_local_password,
                 m.password_change_request_id <> 0 AS password_change_requested,
                 m.locked_until > now() AS is_locked, m.locked_until, m.valid_from, m.valid_until,
                 m.points, m.balance, m.status, m.register_at, m.register_ip, m.last_login_at, m.remark,
		        m.terms_version, m.privacy_version, m.legal_accepted_at,
		        m.created_by, m.updated_by, m.created_at, m.updated_at`).
		Order(order).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.MemberItem{}
	}
	for index := range items {
		if !fieldPermissions.CanView("member:tenant-member", "phone") {
			items[index].Phone = ""
		}
		if !fieldPermissions.CanView("member:tenant-member", "email") {
			items[index].Email = ""
			items[index].EmailVerified = false
		}
		if !fieldPermissions.CanView("member:tenant-member", "realName") {
			items[index].RealName = ""
		}
		if !fieldPermissions.CanView("member:tenant-member", "birthday") {
			items[index].Birthday = ""
		}
		if !fieldPermissions.CanView("member:tenant-member", "balance") {
			items[index].Balance = 0
		}
		if !fieldPermissions.CanView("member:tenant-member", "points") {
			items[index].Points = 0
		}
		if !fieldPermissions.CanView("member:tenant-member", "remark") {
			items[index].Remark = ""
		}
	}
	if err := audituser.FillTx(ctx, tx, tenantId, items, func(item *model.MemberItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	searchable := []string{}
	for _, field := range []string{"phone", "email", "realName", "birthday", "balance", "points", "remark"} {
		if fieldPermissions.CanView("member:tenant-member", field) {
			searchable = append(searchable, field)
		}
	}
	return &model.MemberListOutput{Items: items, Total: total, TotalCapped: totalCapped, SearchableFields: searchable}, nil
}

func (s *sMember) ExportCSV(ctx context.Context, input model.MemberCSVExportInput) (*systemcsvio.CSVDownload, int64, error) {
	return systemaccess.PrepareFieldCSVDownload(ctx, "member:tenant-member", func(writer *systemcsvio.CsvDownloadWriter) error {
		if err := writer.Write([]string{
			"user_id", "username", "password", "phone", "email", "nickname", "real_name", "birthday", "gender", "level_id",
			"level_name", "points", "status", "register_at", "register_ip", "remark", "created_at",
		}); err != nil {
			return err
		}
		// 逐页读到不满一页为止，下一页从上一页最后一个会员之后接着读（不按页码跳过前面的行），也不再每页都数一遍总数：
		// 最多 5 万行的导出要读 500 页，按页码跳行时越往后越慢，每页数总数要把符合条件的会员全数一遍。
		written := 0
		var after *memberListCursor
		for {
			result, err := s.exportCSVPage(ctx, input, 1, memberListOptions{after: after})
			if err != nil {
				return err
			}
			written += len(result.Items)
			if input.ExpectedTotal != nil && (written > *input.ExpectedTotal || len(result.Items) < memberCSVExportPageSize && written != *input.ExpectedTotal) {
				return inputerror.Invalid("export.data_scope_changed")
			}
			for _, item := range result.Items {
				if err := writer.Write([]string{
					item.UserId, item.Username, "", item.Phone, item.Email, item.Nickname, item.RealName,
					item.Birthday, strconv.Itoa(item.Gender),
					strconv.FormatInt(item.LevelId, 10), item.LevelName, strconv.FormatInt(item.Points, 10),
					strconv.Itoa(item.Status), item.RegisterAt.String(), item.RegisterIp, item.Remark, item.CreatedAt.String(),
				}); err != nil {
					return err
				}
			}
			if err := writer.Flush(); err != nil {
				return err
			}
			if len(result.Items) < memberCSVExportPageSize {
				return systemsession.ValidateAdminCSVExportActor(
					ctx,
					bizctx.TenantIDOrDefault(ctx),
					input.ActorUserId,
					input.ActorSessionVersion,
				)
			}
			last := result.Items[len(result.Items)-1]
			after = &memberListCursor{createdAt: last.CreatedAt, id: last.Id, username: last.Username}
		}
	})
}

// memberCSVExportPageSize 是导出会员时每页读的行数。
const memberCSVExportPageSize = 100

// ExportCSVPage 读导出的一页会员，带符合条件的会员总数（导出任务按它判断是否超过行数上限）。
func (s *sMember) ExportCSVPage(ctx context.Context, input model.MemberCSVExportInput, page int) (*model.MemberListOutput, error) {
	return s.exportCSVPage(ctx, input, page, memberListOptions{withTotal: true})
}

func (s *sMember) exportCSVPage(ctx context.Context, input model.MemberCSVExportInput, page int, opts memberListOptions) (*model.MemberListOutput, error) {
	opts.expectedTotal = input.ExpectedTotal
	tenantId := bizctx.TenantIDOrDefault(ctx)
	var result *model.MemberListOutput
	err := tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantId, input.ActorUserId, input.ActorSessionVersion); err != nil {
			return err
		}
		var err error
		result, err = s.listTx(ctx, tx, tenantId, &model.MemberListInput{
			Filters: input.Filters,
			Page:    page, PageSize: memberCSVExportPageSize, Keyword: input.Keyword, Status: input.Status, LevelId: input.LevelId, GroupId: input.GroupId,
		}, opts)
		if err != nil {
			return err
		}
		return systemsession.ValidateAdminCSVExportActorTx(ctx, tx, tenantId, input.ActorUserId, input.ActorSessionVersion)
	})
	return result, err
}

// ImportCSV 逐行新建会员。进程内和每个租户同时运行的导入数有上限；账号已存在的行在写库前直接记失败，不做密码哈希。
func (s *sMember) ImportCSV(ctx context.Context, reader io.Reader) (model.CSVImportResult, error) {
	release, err := acquireMemberImportSlot(bizctx.TenantIDOrDefault(ctx))
	if err != nil {
		return model.CSVImportResult{}, err
	}
	defer release()
	records, err := systemcsvio.DecodeCSVImport(reader, []string{"username", "password"}, 2000)
	if err != nil {
		return model.CSVImportResult{}, systemcsvio.CsvImportClientError(err)
	}
	existing, err := existingImportMemberUsernames(ctx, bizctx.TenantIDOrDefault(ctx), records)
	if err != nil {
		return model.CSVImportResult{}, err
	}
	result := model.CSVImportResult{Errors: []string{}}
	seenUsernames := make(map[string]struct{}, len(records))
	for _, row := range records {
		line, record := row.Line, row.Values
		username := strings.TrimSpace(record["username"])
		password := record["password"]
		if username == "" || password == "" {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("member.import_username_password_required"))
			continue
		}
		normalizedUsername := normalizeMemberIdentity(username)
		if _, exists := seenUsernames[normalizedUsername]; exists {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("member.import_username_duplicate"))
			continue
		}
		seenUsernames[normalizedUsername] = struct{}{}
		if _, taken := existing[normalizedUsername]; taken {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, inputerror.Invalid("member.import_username_exists"))
			continue
		}
		gender, genderErr := systemcsvio.ParseCSVInt(record["gender"], 0)
		if genderErr == nil && (gender < 0 || gender > 2) {
			genderErr = inputerror.Invalid("member.import_gender_invalid")
		}
		levelId, levelErr := systemcsvio.ParseCSVInt64(record["level_id"], 0)
		status, statusErr := systemcsvio.ParseCSVStatus(record["status"], consts.StatusEnabled)
		if genderErr != nil || levelErr != nil || statusErr != nil {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, systemcsvio.FirstCSVImportError(genderErr, levelErr, statusErr))
			continue
		}

		err = s.Edit(ctx, &model.MemberEditInput{
			Username: username, Password: password, Phone: record["phone"], Email: record["email"],
			Nickname: record["nickname"], RealName: record["real_name"], Birthday: record["birthday"],
			Gender: gender, LevelId: levelId,
			Status: status, Remark: record["remark"],
		})
		if err != nil {
			systemcsvio.AppendCSVImportFailure(ctx, &result, line, systemcsvio.SafeCSVWriteError(ctx, err))
			continue
		}
		result.Imported++
	}
	return result, nil
}

// Edit 创建或更新租户会员。
func (s *sMember) Edit(ctx context.Context, req *model.MemberEditInput) error {
	// 新建只认 id=0：负数会走到新建分支，却跳过只对 id=0 做的字段权限和密码必填检查。
	if req.Id < 0 {
		return inputerror.New(consts.CodeParamInvalid, "member.id_invalid")
	}
	if err := systemuser.ValidateAccountRemark(req.Remark); err != nil {
		return err
	}
	fieldPermissions, err := systemaccess.CurrentFieldPermissions(ctx)
	if err != nil {
		return err
	}
	if req.Id == 0 {
		for _, check := range []struct {
			field   string
			changed bool
		}{
			{field: "phone", changed: strings.TrimSpace(req.Phone) != ""},
			{field: "email", changed: strings.TrimSpace(req.Email) != ""},
			{field: "realName", changed: strings.TrimSpace(req.RealName) != ""},
			{field: "birthday", changed: strings.TrimSpace(req.Birthday) != ""},
			{field: "remark", changed: strings.TrimSpace(req.Remark) != ""},
		} {
			if err := systemaccess.EnsureFieldWritable(fieldPermissions, "member:tenant-member", check.field, check.changed); err != nil {
				return err
			}
		}
	}
	if !isValidMemberIdentity(req.Username) {
		return inputerror.New(consts.CodeParamInvalid, "member.username_required")
	}
	if err := validateMemberStoredValues(req.Gender, req.Status); err != nil {
		return err
	}
	if err := phonevalidation.ValidateOptionalPhone(req.Phone); err != nil {
		return err
	}
	birthday, err := parseMemberBirthday(req.Birthday)
	if err != nil {
		return err
	}

	var (
		tenantId = bizctx.TenantIDOrDefault(ctx)
		userId   = bizctx.UserID(ctx)
		username = normalizeMemberIdentity(req.Username)
		email    = normalizeMemberIdentity(req.Email)
		phone    = strings.TrimSpace(req.Phone)
	)
	if req.Id == 0 && req.Password == "" {
		return inputerror.New(consts.CodeParamMissing, "member.password_required_on_create")
	}
	// 修改已有会员的密码有单独的「重置密码」权限，编辑接口不处理。
	if req.Id > 0 && req.Password != "" {
		return inputerror.New(consts.CodeParamInvalid, "member.password_change_use_reset")
	}
	// 新建会员的密码在开事务之前、在本租户的管理名额内哈希（与后台管理员为他人设密码共用按租户计数的池，不占登录的名额）：
	// 名额只包住 bcrypt，各项检查和写入不占名额，也不在事务里做 bcrypt。
	var passwordHash string
	if req.Id == 0 {
		if err := systemcredential.ValidatePassword(ctx, req.Password); err != nil {
			return err
		}
		if passwordHash, err = hashManagedMemberPassword(ctx, tenantId, req.Password); err != nil {
			return err
		}
	}

	invalidateSessions := false
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := systemaccess.ValidateFieldServiceInput(ctx, "member:tenant-member", req); err != nil {
			return err
		}

		if req.Id > 0 {
			if err := checkMemberDataScopeTx(ctx, tx, req.Id); err != nil {
				return err
			}
			var current struct {
				LevelId            int64  `json:"level_id"`
				AvatarAttachmentId int64  `json:"avatar_attachment_id"`
				Status             int    `json:"status"`
				Username           string `json:"username"`
				Phone              string `json:"phone"`
				Email              string `json:"email"`
				RealName           string `json:"real_name"`
				Birthday           string `json:"birthday"`
				Remark             string `json:"remark"`
			}
			if err := dao.TenantMember.Ctx(ctx).TX(tx).
				Fields("COALESCE(level_id, 0) AS level_id, COALESCE(avatar_attachment_id, 0) AS avatar_attachment_id, status, username, phone, email, real_name, COALESCE(TO_CHAR(birthday, 'YYYY-MM-DD'), '') AS birthday, remark").
				Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
				Scan(&current); err != nil {
				if pgmodel.IsNoRows(err) {
					return inputerror.New(consts.CodeUserNotFound, "member.not_found")
				}
				return err
			}
			if err := validateMemberAvatarAttachment(ctx, tx, tenantId, req.AvatarAttachmentId, userId, current.AvatarAttachmentId); err != nil {
				return err
			}
			for _, check := range []struct {
				field   string
				changed bool
			}{
				{field: "phone", changed: current.Phone != phone},
				{field: "email", changed: current.Email != email},
				{field: "realName", changed: current.RealName != strings.TrimSpace(req.RealName)},
				{field: "birthday", changed: current.Birthday != strings.TrimSpace(req.Birthday)},
				{field: "remark", changed: current.Remark != req.Remark},
			} {
				if err := systemaccess.EnsureFieldWritable(fieldPermissions, "member:tenant-member", check.field, check.changed); err != nil {
					return err
				}
			}
			if err := validateMemberLevel(ctx, tx, tenantId, req.LevelId, current.LevelId); err != nil {
				return err
			}
			if err := validateMemberGroup(ctx, tx, tenantId, req.GroupId); err != nil {
				return err
			}
			// 后台改了邮箱（包括清空），原来的验证不再代表新地址：先清除验证时间再写新邮箱，满足「已验证的邮箱不能为空」约束。
			if current.Email != email {
				if err := clearMemberEmailVerificationTx(ctx, tx, tenantId, req.Id); err != nil {
					return err
				}
			}
			data := do.TenantMember{
				Username:           username,
				Phone:              phone,
				Email:              email,
				Nickname:           req.Nickname,
				RealName:           strings.TrimSpace(req.RealName),
				AvatarAttachmentId: nilMemberAvatarAttachmentId(req.AvatarAttachmentId),
				Gender:             req.Gender,
				LevelId:            nilMemberLevelId(req.LevelId),
				GroupId:            nilMemberGroupId(req.GroupId),
				Status:             req.Status,
				Remark:             req.Remark,
				UpdatedBy:          userId,
			}
			if _, err := dao.TenantMember.Ctx(ctx).TX(tx).
				Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
				Data(data).
				Update(); err != nil {
				return err
			}
			if _, err := dao.TenantMember.Ctx(ctx).TX(tx).
				Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
				Data(struct {
					Birthday any `orm:"birthday"`
				}{Birthday: birthday}).
				Update(); err != nil {
				return err
			}
			invalidateSessions = req.Status != current.Status || username != current.Username
			if invalidateSessions {
				return systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, req.Id)
			}
			return nil
		}

		if err := validateMemberAvatarAttachment(ctx, tx, tenantId, req.AvatarAttachmentId, userId, 0); err != nil {
			return err
		}
		if err := validateMemberLevel(ctx, tx, tenantId, req.LevelId, 0); err != nil {
			return err
		}
		if err := validateMemberGroup(ctx, tx, tenantId, req.GroupId); err != nil {
			return err
		}
		memberId := snowflake.GenID()
		_, err = insertMemberWithGeneratedUserID(generateMemberUserID, func(memberUserID string) error {
			return insertMemberInNestedTransaction(ctx, tx, do.TenantMember{
				Id:                 memberId,
				TenantId:           tenantId,
				UserId:             memberUserID,
				Username:           username,
				Phone:              phone,
				Email:              email,
				Password:           passwordHash,
				MustChangePassword: systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, tenantId, "security.password.forceChangeOnReset", false),
				Nickname:           req.Nickname,
				RealName:           strings.TrimSpace(req.RealName),
				AvatarAttachmentId: nilMemberAvatarAttachmentId(req.AvatarAttachmentId),
				Gender:             req.Gender,
				Birthday:           birthday,
				LevelId:            nilMemberLevelId(req.LevelId),
				GroupId:            nilMemberGroupId(req.GroupId),
				Status:             req.Status,
				Remark:             req.Remark,
				RegisterAt:         gtime.Now(),
				RegisterIp:         registerClientIpFromContext(ctx),
				CreatedBy:          userId,
			})
		})
		return err
	})
	if err != nil {
		return memberUniqueConflictError(err, true)
	}
	if invalidateSessions {
		membersessions.Cleanup(ctx, tenantId, req.Id)
	}
	return nil
}

func validateMemberLevel(ctx context.Context, tx gdb.TX, tenantId string, levelId, currentLevelId int64) error {
	if levelId <= 0 {
		return nil
	}
	levelModel := dao.TenantMemberLevel.Ctx(ctx).TX(tx).
		Where(do.TenantMemberLevel{Id: levelId, TenantId: tenantId})
	if levelId != currentLevelId {
		levelModel = levelModel.Where(do.TenantMemberLevel{Status: consts.StatusEnabled})
	}
	var level struct {
		Id int64 `json:"id"`
	}
	if err := levelModel.Fields("id").LockUpdate().Scan(&level); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if level.Id == 0 {
		return inputerror.New(consts.CodeParamInvalid, "member.level_unavailable")
	}
	return nil
}

func nilMemberLevelId(levelId int64) interface{} {
	if levelId <= 0 {
		return gdb.Raw("NULL")
	}
	return levelId
}

func validateMemberGroup(ctx context.Context, tx gdb.TX, tenantId string, groupId int64) error {
	if groupId <= 0 {
		return nil
	}
	var group struct {
		Id int64 `json:"id"`
	}
	if err := dao.TenantMemberGroup.Ctx(ctx).TX(tx).Fields("id").
		Where(do.TenantMemberGroup{Id: groupId, TenantId: tenantId, Status: consts.StatusEnabled}).
		LockUpdate().Scan(&group); err != nil && !pgmodel.IsNoRows(err) {
		return err
	}
	if group.Id == 0 {
		return inputerror.New(consts.CodeParamInvalid, "member.group_unavailable")
	}
	return nil
}

func nilMemberGroupId(groupId int64) interface{} {
	if groupId <= 0 {
		return gdb.Raw("NULL")
	}
	return groupId
}

func nilMemberAvatarAttachmentId(attachmentId int64) interface{} {
	if attachmentId <= 0 {
		return gdb.Raw("NULL")
	}
	return attachmentId
}

func (s *sMember) Delete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := memberAuthLockTx(ctx, tx, tenantId); err != nil {
			return err
		}
		for _, id := range ids {
			if err := checkMemberDataScopeTx(ctx, tx, id); err != nil {
				return err
			}
			// 只打删除标记，登录方式不动：在回收站恢复后会员照常使用；本人登录不能撤销管理员的删除。
			if err := softDeleteMemberTx(ctx, tx, tenantId, id, userId); err != nil {
				return err
			}
			if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		membersessions.Cleanup(ctx, tenantId, id)
	}
	return nil
}

func (s *sMember) SetStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "member.status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range ids {
			if err := checkMemberDataScopeTx(ctx, tx, id); err != nil {
				return err
			}
			result, updateErr := dao.TenantMember.Ctx(ctx).TX(tx).
				Where(do.TenantMember{Id: id, TenantId: tenantId}).
				Data(do.TenantMember{Status: status, UpdatedBy: bizctx.UserID(ctx)}).
				Update()
			if updateErr != nil {
				return updateErr
			}
			if affected, _ := result.RowsAffected(); affected != 1 {
				return inputerror.New(consts.CodeParamInvalid, "member.not_found")
			}
			if err := systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range ids {
		membersessions.Cleanup(ctx, tenantId, id)
	}
	return nil
}

// hashManagedMemberPassword 管理员为会员设置密码时，在本租户的管理名额内做 bcrypt，名额只包住哈希；调用方不能持有事务。
func hashManagedMemberPassword(ctx context.Context, tenantId, password string) (string, error) {
	release, err := systemcredential.AcquireManagedPasswordSlot(ctx, tenantId)
	if err != nil {
		return "", err
	}
	defer release()
	return systemcredential.HashPassword(password)
}

// ResetPassword 管理员重置会员密码：先在短事务里做数据范围和目标检查，通过后才在本租户的管理名额内哈希新密码
// （名额只包住 bcrypt，不在事务里，不占登录的名额）；哈希期间会员可能被移出范围或删除，写入事务里重新检查。
func (s *sMember) ResetPassword(ctx context.Context, id int64, password string) error {
	if err := systemcredential.ValidatePassword(ctx, password); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	checkTarget := func(ctx context.Context, tx gdb.TX) error {
		if err := checkMemberDataScopeTx(ctx, tx, id); err != nil {
			return err
		}
		target, err := dao.TenantMember.Ctx(ctx).TX(tx).Where(do.TenantMember{Id: id, TenantId: tenantId, LocalLoginEnabled: true}).Fields("id").LockUpdate().Value()
		if err != nil {
			return err
		}
		if target.Int64() == 0 {
			return inputerror.New(consts.CodeUserNotFound, "member.not_found")
		}
		return nil
	}
	if err := tenancy.Service().WithTenantContext(ctx, tenantId, checkTarget); err != nil {
		return err
	}
	hash, err := hashManagedMemberPassword(ctx, tenantId, password)
	if err != nil {
		return err
	}
	err = tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := checkTarget(ctx, tx); err != nil {
			return err
		}
		if err := setMemberPasswordTx(ctx, tx, tenantId, do.TenantMember{Id: id, TenantId: tenantId}, "", hash, false,
			do.TenantMember{MustChangePassword: systemconfig.Config().RuntimeBoolForTenantTx(ctx, tx, tenantId, "security.password.forceChangeOnReset", false), LoginFailureResetAt: gtime.Now(), UpdatedBy: bizctx.UserID(ctx)}); err != nil {
			return err
		}
		return systemsession.BumpMemberSessionVersionTx(ctx, tx, tenantId, id)
	})
	if err != nil {
		return err
	}
	membersessions.Cleanup(ctx, tenantId, id)
	return nil
}

func (s *sMember) LevelList(ctx context.Context, req *model.MemberLevelListInput) (*model.MemberLevelListOutput, error) {
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "memberLevel", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.TenantMemberLevel.Ctx(ctx).Where(do.TenantMemberLevel{TenantId: tenantId})
		if req.Keyword != "" {
			keyword := pgmodel.LikeContains(strings.TrimSpace(req.Keyword))
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "(name ILIKE ? OR code ILIKE ?)"), keyword, keyword)
		}
		if req.Status >= 0 {
			model = model.Where("status", req.Status)
		}
		model = createdRange.Apply(model, "created_at")
		return model
	}
	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.MemberLevelItem
	if err := buildModel().
		Fields("id, name, code, points_min, discount, status, remark, created_by, updated_by, created_at, updated_at").
		Order(listfilter.Order(ctx, "memberLevel", "", "points_min ASC, id ASC")).
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.MemberLevelItem{}
	}
	if err := audituser.Fill(ctx, tenantId, items, func(item *model.MemberLevelItem) *model.AuditInfo {
		return &item.AuditInfo
	}); err != nil {
		return nil, err
	}
	return &model.MemberLevelListOutput{Items: items, Total: total}, nil
}

func (s *sMember) LevelEdit(ctx context.Context, req *model.MemberLevelEditInput) error {
	if err := validateMemberLevelValues(req.PointsMin, req.Discount, req.Status); err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	code := normalizeMemberIdentity(req.Code)
	if req.Id > 0 {
		_, err := dao.TenantMemberLevel.Ctx(ctx).
			Where(do.TenantMemberLevel{Id: req.Id, TenantId: tenantId}).
			Data(do.TenantMemberLevel{
				Name:      req.Name,
				Code:      code,
				PointsMin: req.PointsMin,
				Discount:  req.Discount,
				Status:    req.Status,
				Remark:    req.Remark,
				UpdatedBy: userId,
			}).
			Update()
		return err
	}
	_, err := dao.TenantMemberLevel.Ctx(ctx).Data(do.TenantMemberLevel{
		Id:        snowflake.GenID(),
		TenantId:  tenantId,
		Name:      req.Name,
		Code:      code,
		PointsMin: req.PointsMin,
		Discount:  req.Discount,
		Status:    req.Status,
		Remark:    req.Remark,
		CreatedBy: userId,
	}).Insert()
	return err
}

func (s *sMember) LevelDelete(ctx context.Context, ids []int64) error {
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	userId := bizctx.UserID(ctx)
	return tenancy.Service().WithTenantContext(ctx, tenantId, func(ctx context.Context, tx gdb.TX) error {
		for _, id := range batchids.UniqueInt64s(ids) {
			var level struct {
				Id int64 `json:"id"`
			}
			if err := dao.TenantMemberLevel.Ctx(ctx).TX(tx).Fields("id").
				Where(do.TenantMemberLevel{Id: id, TenantId: tenantId}).LockUpdate().Scan(&level); err != nil && !pgmodel.IsNoRows(err) {
				return err
			}
			if level.Id == 0 {
				continue
			}
			// 只看有没有会员在用，不数有多少：等级下有几十万会员时数一遍要近 1 秒。
			inUse, err := dao.TenantMember.Ctx(ctx).TX(tx).
				Where(do.TenantMember{TenantId: tenantId, LevelId: id}).Exist()
			if err != nil {
				return err
			}
			if inUse {
				return inputerror.New(consts.CodeParamInvalid, "member.level_in_use")
			}
			if err := relations.ValidateDeletedDataReferences(ctx, tx, "tenant_member_level", id, true); err != nil {
				return err
			}
			// 回收站里的会员不占用等级，但不会被彻底删除，之后可能由后台或本人恢复：一并改为无等级，
			// 免得恢复后指向已删除的等级。
			if _, err = dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().
				Where(do.TenantMember{TenantId: tenantId, LevelId: id}).WhereNotNull("deleted_at").
				Data(do.TenantMember{LevelId: nilMemberLevelId(0)}).Update(); err != nil {
				return err
			}
			if _, err = dao.TenantMemberLevel.Ctx(ctx).TX(tx).
				Where(do.TenantMemberLevel{Id: id, TenantId: tenantId}).
				Data(do.TenantMemberLevel{DeletedBy: userId}).Update(); err != nil {
				return err
			}
			if _, err = dao.TenantMemberLevel.Ctx(ctx).TX(tx).
				Where(do.TenantMemberLevel{Id: id, TenantId: tenantId}).Delete(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *sMember) LevelStatus(ctx context.Context, ids []int64, status int) error {
	if status != consts.StatusEnabled && status != consts.StatusDisabled {
		return inputerror.New(consts.CodeParamInvalid, "member.level_status_invalid")
	}
	ids, err := batchids.NormalizeInt64(ids)
	if err != nil {
		return err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	result, err := dao.TenantMemberLevel.Ctx(ctx).
		Where(do.TenantMemberLevel{TenantId: tenantId}).WhereIn("id", ids).
		Data(do.TenantMemberLevel{Status: status, UpdatedBy: bizctx.UserID(ctx)}).Update()
	if err != nil {
		return err
	}
	if affected, _ := result.RowsAffected(); affected != int64(len(ids)) {
		return inputerror.New(consts.CodeParamInvalid, "member.levels_partially_missing")
	}
	return nil
}

func memberAdjustPointsUpdateSQL() string {
	return `UPDATE tenant_member
	   SET points = points + $1, updated_by = $2, updated_at = $3
	 WHERE id = $4
	   AND tenant_id = $5
	   AND deleted_at IS NULL
	   AND points + $1 >= 0`
}

func (s *sMember) PointsLogList(ctx context.Context, req *model.MemberPointsLogListInput) (*model.MemberPointsLogListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, req.Page, req.PageSize); err != nil {
		return nil, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "memberPointsLog", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	dataScope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := memberChildListModel(dao.TenantMemberPointsLog.Ctx(ctx), "l", tenantId)
		model = applyMemberRowScope(ctx, model, tenantId, "l.member_id", dataScope)
		if req.MemberId > 0 {
			model = model.Where("l.member_id", req.MemberId)
		}
		model = createdRange.Apply(model, "l.created_at")
		if req.Username != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "m.username ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Username)))
		}
		if req.ChangeType != "" {
			model = model.Where("l.change_type", strings.TrimSpace(req.ChangeType))
		}
		return applyMemberPointsReasonKeyword(ctx, model, req.Reason)
	}
	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}
	order := listfilter.Order(ctx, "memberPointsLog", "l.", "l.created_at DESC, l.id DESC")
	ids, err := memberChildPageIDs(buildModel(), "l", order, req.Page, req.PageSize)
	if err != nil {
		return nil, err
	}
	var items []model.MemberPointsLogItem
	if len(ids) > 0 {
		if err := memberChildPageModel(dao.TenantMemberPointsLog.Ctx(ctx), "l", tenantId, ids).
			Fields("l.id, l.member_id, COALESCE(m.username, '') AS username, l.change_type, l.points, l.balance, l.reason, l.created_at").
			Order(order).
			Scan(&items); err != nil {
			return nil, err
		}
	}
	return &model.MemberPointsLogListOutput{Items: localizeMemberPointsLogItems(ctx, items), Total: total, TotalCapped: totalCapped}, nil
}

func (s *sMember) LoginLogList(ctx context.Context, req *model.MemberLoginLogListInput) (*model.MemberLoginLogListOutput, error) {
	// 页面列表：总数只数到上限，只能翻看前面这些。
	ctx = pgmodel.WithCappedListTotal(ctx)
	if err := pgmodel.CheckListPage(ctx, req.Page, req.PageSize); err != nil {
		return nil, err
	}
	createdRange, err := listfilter.ParseListCreatedRange(req.CreatedFrom, req.CreatedTo)
	if err != nil {
		return nil, err
	}
	tenantId := bizctx.TenantIDOrDefault(ctx)
	filters, err := listfilter.Prepare(ctx, nil, bizctx.TenantIDOrDefault(ctx), "memberLoginLog", req.Filters, nil)
	if err != nil {
		return nil, err
	}
	dataScope, err := systemaccess.CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	baseModel := func() *gdb.Model {
		model := dao.TenantMemberLoginLog.Ctx(ctx).Where(do.TenantMemberLoginLog{TenantId: tenantId})
		model = applyMemberRowScope(ctx, model, tenantId, "member_id", dataScope)
		if req.Keyword != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "username ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Keyword)))
		}
		if req.Success != "" {
			model = model.Where("success", req.Success == "true" || req.Success == "1")
		}
		model = createdRange.Apply(model, "created_at")
		if req.Ip != "" {
			model = model.Where(fieldpolicy.KeywordSQL(ctx, "ip ILIKE ?"), pgmodel.LikeContains(strings.TrimSpace(req.Ip)))
		}
		return model
	}
	buildModel := func() *gdb.Model { return filters.Apply(baseModel()) }
	total, totalCapped, err := pgmodel.ListTotal(ctx, buildModel())
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []model.MemberLoginLogItem
	if err := buildModel().
		Fields("id, COALESCE(member_id, 0) AS member_id, username, ip, user_agent, success, message, created_at").
		Order(listfilter.Order(ctx, "memberLoginLog", "", "created_at DESC, id DESC")).
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	return &model.MemberLoginLogListOutput{Items: localizeMemberLoginLogItems(ctx, items), Total: total, TotalCapped: totalCapped}, nil
}

// portalRegisterIPLimit 会员门户注册按 IP 限流：同一 IP 每分钟允许的注册请求次数。注册不需要登录，每次都要做 bcrypt。
const portalRegisterIPLimit = 20

// PortalRegister 会员门户注册：限流、各项输入检查和协议同意检查在 bcrypt 之前；哈希前领取会员门户的密码名额，不占后台登录的名额。
func (s *sMember) PortalRegister(ctx context.Context, input *model.MemberPortalRegisterInput) error {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return err
	}
	if err = memberAuthIPRate(ctx, site.TenantId, "register-ip", portalRegisterIPLimit, 60); err != nil {
		return err
	}
	if err = ensureMemberTenantUsable(ctx, site.TenantId); err != nil {
		return err
	}
	username := normalizeMemberIdentity(input.Username)
	if !isValidMemberIdentity(username) {
		return inputerror.New(consts.CodeParamInvalid, "member.account_required")
	}
	if err := systemcredential.ValidatePassword(ctx, input.Password); err != nil {
		return err
	}
	birthday, err := parseMemberBirthday(input.Birthday)
	if err != nil {
		return err
	}
	legal, err := memberLegalAcceptanceFor(ctx, site.TenantId, memberLegalConsent{Agreed: input.Agreed, TermsVersion: input.TermsVersion, PrivacyVersion: input.PrivacyVersion})
	if err != nil {
		return err
	}
	release, err := systemcredential.AcquireMemberPortalPasswordSlot(ctx)
	if err != nil {
		return err
	}
	defer release()
	hash, err := systemcredential.HashPassword(input.Password)
	if err != nil {
		return err
	}
	return tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		memberId := snowflake.GenID()
		_, err := insertMemberWithGeneratedUserID(generateMemberUserID, func(memberUserID string) error {
			return insertPortalMemberTx(ctx, tx, do.TenantMember{
				Id:         memberId,
				TenantId:   site.TenantId,
				UserId:     memberUserID,
				Username:   username,
				Phone:      "", // 联系手机号由后台录入；登录手机号经短信验证后单独绑定。邮箱注册后在会员中心验证绑定。
				Password:   hash,
				Nickname:   input.Nickname,
				RealName:   strings.TrimSpace(input.RealName),
				Birthday:   birthday,
				Status:     consts.StatusEnabled,
				RegisterAt: gtime.Now(),
				RegisterIp: registerClientIpFromContext(ctx),
				// 会员同意的协议版本和同意时间，与会员记录一起写入。
				TermsVersion:    legal.TermsVersion,
				PrivacyVersion:  legal.PrivacyVersion,
				LegalAcceptedAt: legal.AcceptedAt,
			})
		})
		return memberUniqueConflictError(err, false)
	})
}

// 会员门户密码登录限流：同一 IP 每分钟、同一账号每 5 分钟允许的尝试次数。
const (
	portalLoginIPLimit      = 60
	portalLoginAccountLimit = 10
)

func (s *sMember) PortalLogin(ctx context.Context, input *model.MemberPortalLoginInput) (res *model.MemberPortalLoginOutput, err error) {
	site, err := tenantruntime.Service().PublicConfig(ctx, &model.TenantPublicConfigInput{TenantId: input.TenantId, Host: input.Host})
	if err != nil {
		return nil, err
	}
	username := normalizeMemberIdentity(input.Username)
	// 限流在查库和写登录日志之前：被拒绝的尝试不再消耗数据库和 bcrypt。
	if err = memberAuthIPRate(ctx, site.TenantId, "password-ip", portalLoginIPLimit, 60); err != nil {
		return nil, err
	}
	if err = memberAuthRate(ctx, site.TenantId, "password-account", username, portalLoginAccountLimit, 300); err != nil {
		return nil, err
	}
	if err = ensureMemberTenantUsable(ctx, site.TenantId); err != nil {
		return nil, err
	}
	// bcrypt 在下面的事务里执行：先领会员门户的密码名额再开事务，并发再多也只占有限的 CPU 和数据库连接。
	// 名额占满被拒绝的请求和限流一样不算一次登录尝试，不写登录日志。
	release, err := systemcredential.AcquireMemberPortalPasswordSlot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	var member entity.TenantMember
	var restored bool
	// 失败在这里记登录日志；成功（含待二次验证）由 beginMemberLogin 记录。
	defer func() {
		if err == nil {
			return
		}
		if logErr := recordMemberLogin(ctx, site.TenantId, member.Id, username, false, false, portalLoginAuditKey(err)); logErr != nil {
			g.Log().Warningf(ctx, "写入会员登录日志失败: %s", safelog.DiagnosticError(logErr))
		}
	}()
	var sessionVersion int64
	err = tenancy.Service().WithTenantContext(ctx, site.TenantId, func(ctx context.Context, tx gdb.TX) error {
		// 账号名唯一索引包含已删除的会员，按账号名最多查到一个；已删除的也要查到，本人注销的会员登录即恢复。
		if err := dao.TenantMember.Ctx(ctx).TX(tx).Unscoped().
			Fields("id, user_id, username, password, nickname, status, local_login_enabled, deleted_at, deleted_by, anonymized_at, login_failure_reset_at, valid_from, valid_until, locked_until").
			Where(do.TenantMember{TenantId: site.TenantId, Username: username}).
			LockUpdate().
			Scan(&member); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		// 同一 IP 对这个账号失败过多时暂停登录，在验证码和密码之前判断；不存在的账号同样检查。
		failureLocked, lockErr := portalLoginFailureLockedTx(ctx, tx, site.TenantId, username, bizctx.ClientIP(ctx), member.LoginFailureResetAt)
		if lockErr != nil {
			return lockErr
		}
		if failureLocked {
			return inputerror.New(consts.CodeNoPermission, portalLoginLockedKey)
		}
		// 失败较多时先校验图形验证码再核对密码；不存在的账号同样要求，提示不能用来判断账号是否存在。
		if err := checkPortalLoginCaptchaTx(ctx, tx, site.TenantId, username, bizctx.ClientIP(ctx), input.CaptchaId, input.CaptchaAnswer); err != nil {
			return err
		}
		// 账号不存在时 Password 为空，Matches 仍执行一次 bcrypt，避免响应时间暴露账号是否存在。
		matched := passwordcheck.Matches(member.Password, input.Password)
		if member.Id == 0 || !member.LocalLoginEnabled || !matched {
			return inputerror.New(consts.CodePasswordWrong, portalLoginFailureKey)
		}
		// 密码核对通过后才区分删除状态，不能用来判断账号是否存在。
		if member.DeletedAt != nil && !memberSelfDeletedRestorable(member) {
			return inputerror.New(consts.CodeUserNotFound, "member.account_unavailable")
		}
		if member.Status != consts.StatusEnabled {
			return inputerror.New(consts.CodeUserNotFound, "member.disabled")
		}
		if !memberAvailable(member, time.Now()) {
			return inputerror.Invalid("member.account_unavailable")
		}
		if member.DeletedAt != nil {
			if err := restoreSelfDeletedMemberTx(ctx, tx, site.TenantId, member.Id); err != nil {
				return err
			}
			restored = true
		}
		sessionVersion, err = systemsession.EnsureMemberSessionVersionTx(ctx, tx, site.TenantId, member.Id)
		if err != nil {
			return err
		}
		_, err := dao.TenantMember.Ctx(ctx).TX(tx).
			Where(do.TenantMember{Id: member.Id, TenantId: site.TenantId}).
			Data(do.TenantMember{LastLoginAt: gtime.Now()}).
			Update()
		return err
	})
	if err != nil {
		return nil, err
	}
	// 开启了二次验证的会员先不签发令牌，返回第二步票据。
	result, err := beginMemberLogin(ctx, site.TenantId, member, sessionVersion, memberSessionSource{Method: "password"}, restored)
	if err != nil {
		return nil, err
	}
	if result.Status == "mfa_required" {
		return &model.MemberPortalLoginOutput{TenantId: site.TenantId, MfaRequired: true, MfaTicket: result.MfaTicket}, nil
	}
	return &model.MemberPortalLoginOutput{
		AccessToken: result.AccessToken,
		TenantId:    site.TenantId,
		MemberId:    member.Id,
		UserId:      member.UserId,
		Username:    member.Username,
		Nickname:    member.Nickname,
		Restored:    restored,
	}, nil
}

func (s *sMember) PortalProfile(ctx context.Context, input *model.MemberPortalProfileInput) (*model.MemberPortalProfileOutput, error) {
	if input == nil || !s.matchPortalMemberSession(ctx, input.TenantId, input.MemberId, input.SessionId, input.SessionVersion) {
		return nil, inputerror.New(consts.CodeNotLoggedIn, "member.session_expired")
	}
	var profile model.MemberPortalProfileOutput
	err := tenancy.Service().WithTenantContext(ctx, input.TenantId, func(ctx context.Context, tx gdb.TX) error {
		if err := dao.TenantMember.Ctx(ctx).TX(tx).
			Fields("id, tenant_id, user_id, username, phone, email, email_verified_at IS NOT NULL AS email_verified, nickname, real_name, COALESCE(avatar_attachment_id, 0) AS avatar_attachment_id, gender, COALESCE(TO_CHAR(birthday, 'YYYY-MM-DD'), '') AS birthday, COALESCE(level_id, 0) AS level_id, COALESCE(group_id, 0) AS group_id, points, balance, status, register_at, register_ip, COALESCE((SELECT version FROM auth_session_version WHERE tenant_id = tenant_member.tenant_id AND principal_type = 'member' AND principal_id = tenant_member.id), 0) AS session_version").
			Where(do.TenantMember{Id: input.MemberId, TenantId: input.TenantId}).
			Scan(&profile); err != nil && !pgmodel.IsNoRows(err) {
			return err
		}
		// 会员中心打开时读一次维护状态：租户在维护中时页面顶部显示提示条（只能看、不能改）。
		inMaintenance, err := tenancy.InMaintenanceTx(ctx, tx, input.TenantId)
		profile.TenantInMaintenance = inMaintenance
		return err
	})
	if err != nil {
		return nil, err
	}
	if profile.Id == 0 || profile.Status != consts.StatusEnabled || profile.Username != input.Username ||
		!systemsession.SessionVersionsMatch(profile.SessionVersion, input.SessionVersion) {
		return nil, inputerror.New(consts.CodeNotLoggedIn, "member.session_expired")
	}
	profile.AvatarUrl = memberAvatarURL(ctx, input.TenantId, profile.AvatarAttachmentId)
	profile.EmailChangeAvailable = memberEmailReady(ctx)
	def, _ := systemconfig.DefinitionFor(systemconfig.MemberDeletedRetentionYearsKey)
	profile.DeletedRetentionYears = systemconfig.Config().RuntimeIntForTenant(ctx, consts.DefaultTenantId, def.Key, gconv.Int(def.Default))
	return &profile, nil
}

// portalLoginAuditKey 返回会员登录日志里的说明编码：成功为登录成功；凭据、验证码类的失败记具体原因，其余记登录失败。
func portalLoginAuditKey(err error) string {
	if err == nil {
		return "member.login_succeeded"
	}
	switch gerror.Code(err).Code() {
	case consts.CodePasswordWrong, consts.CodeUserNotFound, consts.CodeCaptchaRequired, consts.CodeCaptchaInvalid:
		if message, ok := inputerror.Message(err); ok && len(message.Params) == 0 {
			return message.Key
		}
	}
	return "member.login_failed"
}

func nilMemberId(memberId int64) interface{} {
	if memberId <= 0 {
		return gdb.Raw("NULL")
	}
	return memberId
}

// localizeMemberLoginLogItems 按查看人的语言翻译会员登录日志里的说明；旧记录里的文字原样显示。
func localizeMemberLoginLogItems(ctx context.Context, items []model.MemberLoginLogItem) []model.MemberLoginLogItem {
	localized := make([]model.MemberLoginLogItem, 0, len(items))
	for _, item := range items {
		item.Message = i18n.T(ctx, item.Message, nil)
		localized = append(localized, item)
	}
	return localized
}
