package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"

	commonv1 "vogo/api/admin/common"
	portalv1 "vogo/api/admin/content"
	v1 "vogo/api/admin/member"
	tenantpublicv1 "vogo/api/admin/tenant"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sMember struct{}

const (
	memberAvatarMaxBytes          int64 = 2 * 1024 * 1024
	memberUserIDGenerationRetries       = 5
	memberUserIDLength                  = 10
)

const memberUserIDAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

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
	return "", gerror.NewCode(gcode.New(consts.CodeUserExists, "", nil), "系统生成用户ID冲突，请重试")
}

func insertMemberInNestedTransaction(ctx context.Context, data do.TenantMember) error {
	return g.DB().TransactionWithOptions(ctx, gdb.TxOptions{
		Propagation: gdb.PropagationNested,
	}, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(data).Insert()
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
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "出生日期格式必须为 YYYY-MM-DD")
	}
	return gtime.NewFromTime(parsed), nil
}

func isMemberUserIDConflict(err error) bool {
	if err == nil {
		return false
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) {
		return string(pqErr.Code) == "23505" && pqErr.Constraint == "uk_tenant_member_user_id"
	}
	return strings.Contains(strings.ToLower(err.Error()), "uk_tenant_member_user_id")
}

func validateMemberAvatarUpload(file *ghttp.UploadFile) error {
	if file == nil || file.FileHeader == nil {
		return gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "请选择头像图片")
	}
	if file.Size <= 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "头像图片不能为空")
	}
	if file.Size > memberAvatarMaxBytes {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "头像图片不能超过 2MB")
	}
	expectedMIME, ok := memberAvatarMIMEByExtension[strings.ToLower(filepath.Ext(file.Filename))]
	if !ok {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "头像仅支持 JPG、PNG、WEBP 格式")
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
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "头像文件内容与图片格式不匹配")
	}
	file.Header.Set("Content-Type", detectedMIME)
	return nil
}

func userIdFromContext(ctx context.Context) int64 {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		if v := r.GetCtxVar(consts.CtxKeyUserId); !v.IsEmpty() {
			return v.Int64()
		}
	}
	return 0
}

func nowString() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func registerClientIpFromContext(ctx context.Context) string {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		return r.GetClientIp()
	}
	return ""
}

func validateMemberAvatarAttachment(ctx context.Context, tenantId string, attachmentId int64) error {
	if attachmentId <= 0 {
		return nil
	}
	var attachment struct {
		Id       int64  `json:"id"`
		Size     int64  `json:"size"`
		Ext      string `json:"ext"`
		MimeType string `json:"mime_type"`
		Status   int    `json:"status"`
	}
	if err := dao.SysAttachment.Ctx(ctx).
		Fields("id, size, ext, mime_type, status").
		Where(do.SysAttachment{Id: attachmentId, TenantId: tenantId}).
		Scan(&attachment); err != nil {
		return err
	}
	expectedMIME, supported := memberAvatarMIMEByExtension["."+strings.TrimPrefix(strings.ToLower(attachment.Ext), ".")]
	actualMIME := strings.ToLower(strings.TrimSpace(strings.Split(attachment.MimeType, ";")[0]))
	if attachment.Id == 0 || attachment.Status != consts.StatusEnabled || attachment.Size <= 0 || attachment.Size > memberAvatarMaxBytes || !supported || actualMIME != expectedMIME {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "头像附件不存在或格式无效")
	}
	return nil
}

func memberAvatarURL(ctx context.Context, tenantId string, attachmentId int64) string {
	if attachmentId <= 0 {
		return ""
	}
	result, err := Attachment().SignUrlForTenant(ctx, tenantId, attachmentId)
	if err != nil {
		g.Log().Warningf(ctx, "生成会员头像访问地址失败: attachment_id=%d error=%v", attachmentId, err)
		return ""
	}
	return result.Url
}

func (s *sMember) UploadAvatar(ctx context.Context, file *ghttp.UploadFile) (int64, string, error) {
	if err := validateMemberAvatarUpload(file); err != nil {
		return 0, "", err
	}
	attachmentId, err := Attachment().Upload(ctx, &commonv1.AttachmentUploadReq{File: file})
	if err != nil {
		return 0, "", err
	}
	signed, err := Attachment().SignUrl(ctx, attachmentId)
	if err != nil {
		return 0, "", err
	}
	return attachmentId, signed.Url, nil
}

// List 获取租户会员列表。
func (s *sMember) List(ctx context.Context, req *v1.TenantMemberListReq) (*v1.TenantMemberListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.TenantMember.Ctx(ctx).
			As("m").
			LeftJoin("tenant_member_level l", "l.id = m.level_id AND l.tenant_id = m.tenant_id AND l.deleted_at IS NULL").
			LeftJoin("admin_user creator", "creator.id = m.created_by AND creator.tenant_id = m.tenant_id AND creator.deleted_at IS NULL").
			Where("m.tenant_id", tenantId)
		if req.Keyword != "" {
			keyword := "%" + strings.TrimSpace(req.Keyword) + "%"
			model = model.Where("(m.user_id ILIKE ? OR m.username ILIKE ? OR m.nickname ILIKE ? OR m.real_name ILIKE ? OR m.phone ILIKE ? OR m.email ILIKE ?)", keyword, keyword, keyword, keyword, keyword, keyword)
		}
		if req.Status >= 0 {
			model = model.Where("m.status", req.Status)
		}
		if req.LevelId > 0 {
			model = model.Where("m.level_id", req.LevelId)
		}
		return applyDataScopeModelCondition(model, dataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var items []v1.TenantMemberItem
	if err := buildModel().
		Fields(`m.id, m.user_id, m.username, m.phone, m.email, m.nickname, m.real_name,
				COALESCE(m.avatar_attachment_id, 0) AS avatar_attachment_id, m.gender,
			        COALESCE(TO_CHAR(m.birthday, 'YYYY-MM-DD'), '') AS birthday,
			        COALESCE(m.level_id, 0) AS level_id, COALESCE(l.name, '') AS level_name,
		        m.points, m.status, m.register_at, m.register_ip, m.last_login_at, m.remark, m.created_at`).
		Order("m.created_at DESC, m.id DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantMemberItem{}
	}
	for index := range items {
		items[index].AvatarUrl = memberAvatarURL(ctx, tenantId, items[index].AvatarAttachmentId)
	}
	return &v1.TenantMemberListRes{Items: items, Total: total}, nil
}

func (s *sMember) ExportCSV(ctx context.Context, input model.MemberCSVExportInput) ([]byte, error) {
	rows := [][]string{{
		"user_id", "username", "password", "phone", "email", "nickname", "real_name", "birthday", "gender", "level_id",
		"level_name", "points", "status", "register_at", "register_ip", "remark", "created_at",
	}}
	for page := 1; ; page++ {
		result, err := s.List(ctx, &v1.TenantMemberListReq{
			Page: page, PageSize: 100, Keyword: input.Keyword, Status: input.Status, LevelId: input.LevelId,
		})
		if err != nil {
			return nil, err
		}
		for _, item := range result.Items {
			rows = append(rows, []string{
				item.UserId, item.Username, "", item.Phone, item.Email, item.Nickname, item.RealName,
				item.Birthday, strconv.Itoa(item.Gender),
				strconv.FormatInt(item.LevelId, 10), item.LevelName, strconv.FormatInt(item.Points, 10),
				strconv.Itoa(item.Status), item.RegisterAt, item.RegisterIp, item.Remark, item.CreatedAt,
			})
		}
		if page*100 >= result.Total {
			break
		}
	}
	return encodeCSVForDownload(rows)
}

func (s *sMember) ImportCSV(ctx context.Context, reader io.Reader) (model.CSVImportResult, error) {
	records, err := decodeCSVImport(reader, []string{"username", "password"}, 2000)
	if err != nil {
		return model.CSVImportResult{}, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), err.Error())
	}
	result := model.CSVImportResult{Errors: []string{}}
	seenUsernames := make(map[string]struct{}, len(records))
	for index, record := range records {
		line := index + 2
		username := strings.TrimSpace(record["username"])
		password := record["password"]
		if username == "" || password == "" {
			appendCSVImportFailure(&result, line, fmt.Errorf("username 和 password 不能为空"))
			continue
		}
		normalizedUsername := normalizeMemberIdentity(username)
		if _, exists := seenUsernames[normalizedUsername]; exists {
			appendCSVImportFailure(&result, line, fmt.Errorf("username 在文件中重复"))
			continue
		}
		seenUsernames[normalizedUsername] = struct{}{}
		gender, genderErr := parseCSVInt(record["gender"], 0)
		if genderErr == nil && (gender < 0 || gender > 2) {
			genderErr = fmt.Errorf("gender 只能是 0、1 或 2")
		}
		levelId, levelErr := parseCSVInt64(record["level_id"], 0)
		status, statusErr := parseCSVStatus(record["status"], consts.StatusEnabled)
		if genderErr != nil || levelErr != nil || statusErr != nil {
			appendCSVImportFailure(&result, line, firstCSVImportError(genderErr, levelErr, statusErr))
			continue
		}

		err = s.Edit(ctx, &v1.TenantMemberEditReq{
			Username: username, Password: password, Phone: record["phone"], Email: record["email"],
			Nickname: record["nickname"], RealName: record["real_name"], Birthday: record["birthday"],
			Gender: gender, LevelId: levelId,
			Status: status, Remark: record["remark"],
		})
		if err != nil {
			appendCSVImportFailure(&result, line, safeCSVWriteError(err))
			continue
		}
		result.Imported++
	}
	return result, nil
}

// Edit 创建或更新租户会员。
func (s *sMember) Edit(ctx context.Context, req *v1.TenantMemberEditReq) error {
	if !isValidMemberIdentity(req.Username) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "会员账号不能为空")
	}
	if err := validateOptionalPhone(req.Phone); err != nil {
		return err
	}
	birthday, err := parseMemberBirthday(req.Birthday)
	if err != nil {
		return err
	}

	var (
		tenantId = tenantIdFromContext(ctx)
		userId   = userIdFromContext(ctx)
		username = normalizeMemberIdentity(req.Username)
		email    = normalizeMemberIdentity(req.Email)
		phone    = strings.TrimSpace(req.Phone)
	)
	if err := validateMemberAvatarAttachment(ctx, tenantId, req.AvatarAttachmentId); err != nil {
		return err
	}
	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", req.Id); err != nil {
			return err
		}
		var current struct {
			LevelId int64 `json:"level_id"`
		}
		if err := dao.TenantMember.Ctx(ctx).
			Fields("COALESCE(level_id, 0) AS level_id").
			Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
			Scan(&current); err != nil {
			return err
		}
		if err := validateMemberLevel(ctx, tenantId, req.LevelId, current.LevelId); err != nil {
			return err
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
			Status:             req.Status,
			Remark:             req.Remark,
			UpdatedBy:          userId,
		}
		if req.Password != "" {
			if err := Auth().ValidatePassword(ctx, req.Password); err != nil {
				return err
			}
			hash, err := Auth().HashPassword(req.Password)
			if err != nil {
				return err
			}
			data.Password = hash
		}
		return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			if _, err := dao.TenantMember.Ctx(ctx).TX(tx).
				Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
				Data(data).
				Update(); err != nil {
				return err
			}
			_, err := dao.TenantMember.Ctx(ctx).TX(tx).
				Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
				Data(struct {
					Birthday any `orm:"birthday"`
				}{Birthday: birthday}).
				Update()
			return err
		})
	}

	password := req.Password
	if password == "" {
		return gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "创建会员时密码不能为空")
	}
	if err := Auth().ValidatePassword(ctx, password); err != nil {
		return err
	}
	if err := validateMemberLevel(ctx, tenantId, req.LevelId, 0); err != nil {
		return err
	}
	hash, err := Auth().HashPassword(password)
	if err != nil {
		return err
	}
	memberId := utility.GenID()
	_, err = insertMemberWithGeneratedUserID(generateMemberUserID, func(memberUserID string) error {
		return insertMemberInNestedTransaction(ctx, do.TenantMember{
			Id:                 memberId,
			TenantId:           tenantId,
			UserId:             memberUserID,
			Username:           username,
			Phone:              phone,
			Email:              email,
			Password:           hash,
			Nickname:           req.Nickname,
			RealName:           strings.TrimSpace(req.RealName),
			AvatarAttachmentId: nilMemberAvatarAttachmentId(req.AvatarAttachmentId),
			Gender:             req.Gender,
			Birthday:           birthday,
			LevelId:            nilMemberLevelId(req.LevelId),
			Status:             req.Status,
			Remark:             req.Remark,
			RegisterAt:         gtime.Now(),
			RegisterIp:         registerClientIpFromContext(ctx),
			CreatedBy:          userId,
		})
	})
	return err
}

func validateMemberLevel(ctx context.Context, tenantId string, levelId, currentLevelId int64) error {
	if levelId <= 0 {
		return nil
	}
	levelModel := dao.TenantMemberLevel.Ctx(ctx).
		Where(do.TenantMemberLevel{Id: levelId, TenantId: tenantId})
	if levelId != currentLevelId {
		levelModel = levelModel.Where(do.TenantMemberLevel{Status: consts.StatusEnabled})
	}
	count, err := levelModel.Count()
	if err != nil {
		return err
	}
	if count == 0 {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "会员等级不存在或已停用")
	}
	return nil
}

func nilMemberLevelId(levelId int64) interface{} {
	if levelId <= 0 {
		return gdb.Raw("NULL")
	}
	return levelId
}

func nilMemberAvatarAttachmentId(attachmentId int64) interface{} {
	if attachmentId <= 0 {
		return gdb.Raw("NULL")
	}
	return attachmentId
}

func (s *sMember) Delete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", id); err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).
			Where(do.TenantMember{Id: id, TenantId: tenantId}).
			Data(do.TenantMember{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.TenantMember.Ctx(ctx).
			Where(do.TenantMember{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

func (s *sMember) SetStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", id); err != nil {
		return err
	}
	_, err := dao.TenantMember.Ctx(ctx).
		Where(do.TenantMember{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.TenantMember{Status: status, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
}

func (s *sMember) ResetPassword(ctx context.Context, id int64, password string) error {
	if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", id); err != nil {
		return err
	}
	if err := Auth().ValidatePassword(ctx, password); err != nil {
		return err
	}
	hash, err := Auth().HashPassword(password)
	if err != nil {
		return err
	}
	_, err = dao.TenantMember.Ctx(ctx).
		Where(do.TenantMember{Id: id, TenantId: tenantIdFromContext(ctx)}).
		Data(do.TenantMember{Password: hash, UpdatedBy: userIdFromContext(ctx)}).
		Update()
	return err
}

func (s *sMember) LevelList(ctx context.Context, req *v1.TenantMemberLevelListReq) (*v1.TenantMemberLevelListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	buildModel := func() *gdb.Model {
		model := dao.TenantMemberLevel.Ctx(ctx).Where(do.TenantMemberLevel{TenantId: tenantId})
		if req.Keyword != "" {
			keyword := "%" + strings.TrimSpace(req.Keyword) + "%"
			model = model.Where("(name ILIKE ? OR code ILIKE ?)", keyword, keyword)
		}
		if req.Status >= 0 {
			model = model.Where("status", req.Status)
		}
		return model
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []v1.TenantMemberLevelItem
	if err := buildModel().
		Fields("id, name, code, points_min, discount, status, sort, remark, created_at").
		Order("sort ASC, id ASC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantMemberLevelItem{}
	}
	return &v1.TenantMemberLevelListRes{Items: items, Total: total}, nil
}

func (s *sMember) LevelEdit(ctx context.Context, req *v1.TenantMemberLevelEditReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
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
				Sort:      req.Sort,
				Remark:    req.Remark,
				UpdatedBy: userId,
			}).
			Update()
		return err
	}
	_, err := dao.TenantMemberLevel.Ctx(ctx).Data(do.TenantMemberLevel{
		Id:        utility.GenID(),
		TenantId:  tenantId,
		Name:      req.Name,
		Code:      code,
		PointsMin: req.PointsMin,
		Discount:  req.Discount,
		Status:    req.Status,
		Sort:      req.Sort,
		Remark:    req.Remark,
		CreatedBy: userId,
	}).Insert()
	return err
}

func (s *sMember) LevelDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	for _, id := range ids {
		if _, err := dao.TenantMemberLevel.Ctx(ctx).
			Where(do.TenantMemberLevel{Id: id, TenantId: tenantId}).
			Data(do.TenantMemberLevel{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.TenantMemberLevel.Ctx(ctx).
			Where(do.TenantMemberLevel{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
	}
	return nil
}

func (s *sMember) AdjustPoints(ctx context.Context, req *v1.TenantMemberPointsAdjustReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", req.MemberId); err != nil {
		return err
	}
	return g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		result, err := tx.ExecContext(ctx, memberAdjustPointsUpdateSQL(), req.Points, userId, nowString(), req.MemberId, tenantId)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "积分余额不足或会员不存在")
		}
		val, err := tx.Ctx(ctx).Raw(memberPointsSelectSQL(), req.MemberId, tenantId).Value()
		if err != nil {
			return err
		}
		if val.IsNil() {
			return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "积分余额不足或会员不存在")
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO tenant_member_points_log
			    (id, tenant_id, member_id, change_type, points, balance, reason, created_by, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			utility.GenID(), tenantId, req.MemberId, "adjust", req.Points, val.Int64(), req.Reason, userId, nowString(),
		)
		return err
	})
}

func memberAdjustPointsUpdateSQL() string {
	return `UPDATE tenant_member
	   SET points = points + $1, updated_by = $2, updated_at = $3
	 WHERE id = $4
	   AND tenant_id = $5
	   AND deleted_at IS NULL
	   AND points + $1 >= 0`
}

func memberPointsSelectSQL() string {
	return `SELECT points
	  FROM tenant_member
	 WHERE id = $1
	   AND tenant_id = $2
	   AND deleted_at IS NULL`
}

func (s *sMember) PointsLogList(ctx context.Context, req *v1.TenantMemberPointsLogListReq) (*v1.TenantMemberPointsLogListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	buildModel := func() *gdb.Model {
		model := dao.TenantMemberPointsLog.Ctx(ctx).
			As("l").
			LeftJoin("tenant_member m", "m.id = l.member_id AND m.tenant_id = l.tenant_id").
			Where("l.tenant_id", tenantId)
		if req.MemberId > 0 {
			model = model.Where("l.member_id", req.MemberId)
		}
		return model
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []v1.TenantMemberPointsLogItem
	if err := buildModel().
		Fields("l.id, l.member_id, COALESCE(m.username, '') AS username, l.change_type, l.points, l.balance, l.reason, l.created_at").
		Order("l.created_at DESC, l.id DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantMemberPointsLogItem{}
	}
	return &v1.TenantMemberPointsLogListRes{Items: items, Total: total}, nil
}

func (s *sMember) LoginLogList(ctx context.Context, req *v1.TenantMemberLoginLogListReq) (*v1.TenantMemberLoginLogListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	buildModel := func() *gdb.Model {
		model := dao.TenantMemberLoginLog.Ctx(ctx).Where(do.TenantMemberLoginLog{TenantId: tenantId})
		if req.Keyword != "" {
			model = model.Where("username ILIKE ?", "%"+strings.TrimSpace(req.Keyword)+"%")
		}
		if req.Success != "" {
			model = model.Where("success", req.Success == "true" || req.Success == "1")
		}
		return model
	}
	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	var items []v1.TenantMemberLoginLogItem
	if err := buildModel().
		Fields("id, COALESCE(member_id, 0) AS member_id, username, ip, user_agent, success, message, created_at").
		Order("created_at DESC, id DESC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantMemberLoginLogItem{}
	}
	return &v1.TenantMemberLoginLogListRes{Items: items, Total: total}, nil
}

func (s *sMember) PortalRegister(ctx context.Context, req *portalv1.PortalMemberRegisterReq) error {
	site, err := Tenant().PublicConfig(ctx, &tenantpublicv1.TenantPublicConfigReq{TenantId: req.TenantId, Host: portalRequestHost(ctx)})
	if err != nil {
		return err
	}
	username := normalizeMemberIdentity(req.Username)
	if !isValidMemberIdentity(username) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "账号不能为空")
	}
	if err := Auth().ValidatePassword(ctx, req.Password); err != nil {
		return err
	}
	hash, err := Auth().HashPassword(req.Password)
	if err != nil {
		return err
	}
	birthday, err := parseMemberBirthday(req.Birthday)
	if err != nil {
		return err
	}
	return Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		memberId := utility.GenID()
		_, err := insertMemberWithGeneratedUserID(generateMemberUserID, func(memberUserID string) error {
			return insertMemberInNestedTransaction(ctx, do.TenantMember{
				Id:         memberId,
				TenantId:   site.TenantId,
				UserId:     memberUserID,
				Username:   username,
				Phone:      strings.TrimSpace(req.Phone),
				Email:      normalizeMemberIdentity(req.Email),
				Password:   hash,
				Nickname:   req.Nickname,
				RealName:   strings.TrimSpace(req.RealName),
				Birthday:   birthday,
				Status:     consts.StatusEnabled,
				RegisterAt: gtime.Now(),
				RegisterIp: registerClientIpFromContext(ctx),
			})
		})
		return err
	})
}

func (s *sMember) PortalLogin(ctx context.Context, req *portalv1.PortalMemberLoginReq) (res *portalv1.PortalMemberLoginRes, err error) {
	site, err := Tenant().PublicConfig(ctx, &tenantpublicv1.TenantPublicConfigReq{TenantId: req.TenantId, Host: portalRequestHost(ctx)})
	if err != nil {
		return nil, err
	}
	username := normalizeMemberIdentity(req.Username)
	var member struct {
		Id       int64  `json:"id"`
		UserId   string `json:"user_id"`
		Username string `json:"username"`
		Password string `json:"password"`
		Nickname string `json:"nickname"`
		Status   int    `json:"status"`
	}
	defer func() {
		success := err == nil
		message := "登录成功"
		if !success {
			message = "登录失败"
			if err != nil {
				message = err.Error()
			}
		}
		if logErr := s.recordPortalLogin(ctx, site.TenantId, member.Id, username, success, message); logErr != nil {
			g.Log().Warningf(ctx, "写入会员登录日志失败: %v", logErr)
		}
	}()
	err = Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		if err := dao.TenantMember.Ctx(ctx).
			Fields("id, user_id, username, password, nickname, status").
			Where(do.TenantMember{TenantId: site.TenantId, Username: username}).
			Scan(&member); err != nil {
			return err
		}
		if member.Id == 0 || bcrypt.CompareHashAndPassword([]byte(member.Password), []byte(req.Password)) != nil {
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "账号或密码错误")
		}
		if member.Status != consts.StatusEnabled {
			return gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "会员已禁用")
		}
		_, err := dao.TenantMember.Ctx(ctx).
			Where(do.TenantMember{Id: member.Id, TenantId: site.TenantId}).
			Data(do.TenantMember{LastLoginAt: gtime.Now()}).
			Update()
		return err
	})
	if err != nil {
		return nil, err
	}
	sessionId := fmt.Sprintf("%d", utility.GenID())
	token, err := utility.GenerateMemberAccessToken(ctx, member.Id, site.TenantId, member.Username, sessionId)
	if err != nil {
		return nil, err
	}
	return &portalv1.PortalMemberLoginRes{
		AccessToken: token,
		TenantId:    site.TenantId,
		MemberId:    member.Id,
		UserId:      member.UserId,
		Username:    member.Username,
		Nickname:    member.Nickname,
	}, nil
}

func (s *sMember) PortalProfile(ctx context.Context) (*portalv1.PortalMemberProfileRes, error) {
	claims, err := s.memberClaimsFromRequest(ctx)
	if err != nil {
		return nil, err
	}
	var profile portalv1.PortalMemberProfileRes
	err = Tenant().WithTenantContext(ctx, claims.TenantId, func(ctx context.Context) error {
		if err := dao.TenantMember.Ctx(ctx).
			Fields("id, tenant_id, user_id, username, phone, email, nickname, real_name, COALESCE(avatar_attachment_id, 0) AS avatar_attachment_id, gender, COALESCE(TO_CHAR(birthday, 'YYYY-MM-DD'), '') AS birthday, COALESCE(level_id, 0) AS level_id, points, status, register_at, register_ip").
			Where(do.TenantMember{Id: claims.MemberId, TenantId: claims.TenantId}).
			Scan(&profile); err != nil {
			return err
		}
		profile.AvatarUrl = memberAvatarURL(ctx, claims.TenantId, profile.AvatarAttachmentId)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if profile.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "会员不存在")
	}
	return &profile, nil
}

func (s *sMember) memberClaimsFromRequest(ctx context.Context) (*utility.MemberJwtClaims, error) {
	r := ghttp.RequestFromCtx(ctx)
	if r == nil {
		return nil, gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "未登录")
	}
	token := strings.TrimSpace(strings.TrimPrefix(r.GetHeader("Authorization"), "Bearer "))
	if token == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeNotLoggedIn, "", nil), "未登录")
	}
	return utility.ParseMemberAccessToken(ctx, token)
}

func (s *sMember) recordPortalLogin(ctx context.Context, tenantId string, memberId int64, username string, success bool, message string) error {
	var ip, userAgent string
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		ip = r.GetClientIp()
		userAgent = r.UserAgent()
	}
	return Tenant().WithTenantContext(ctx, tenantId, func(ctx context.Context) error {
		_, err := dao.TenantMemberLoginLog.Ctx(ctx).Data(do.TenantMemberLoginLog{
			Id:        utility.GenID(),
			TenantId:  tenantId,
			MemberId:  nilMemberId(memberId),
			Username:  username,
			Ip:        ip,
			UserAgent: userAgent,
			Success:   success,
			Message:   message,
		}).Insert()
		return err
	})
}

func nilMemberId(memberId int64) interface{} {
	if memberId <= 0 {
		return gdb.Raw("NULL")
	}
	return memberId
}

func portalRequestHost(ctx context.Context) string {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		return r.Host
	}
	return ""
}
