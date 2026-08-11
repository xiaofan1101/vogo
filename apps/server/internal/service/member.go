package service

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"
	"golang.org/x/crypto/bcrypt"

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
			model = model.Where("(m.username ILIKE ? OR m.nickname ILIKE ? OR m.phone ILIKE ? OR m.email ILIKE ?)", keyword, keyword, keyword, keyword)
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
		Fields(`m.id, m.username, m.phone, m.email, m.nickname, m.avatar, m.gender,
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
	return &v1.TenantMemberListRes{Items: items, Total: total}, nil
}

func (s *sMember) ExportCSV(ctx context.Context, input model.MemberCSVExportInput) ([]byte, error) {
	rows := [][]string{{
		"username", "password", "phone", "email", "nickname", "gender", "level_id",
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
				item.Username, "", item.Phone, item.Email, item.Nickname, strconv.Itoa(item.Gender),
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
	seen := make(map[string]struct{}, len(records))
	for index, record := range records {
		line := index + 2
		username := strings.TrimSpace(record["username"])
		password := record["password"]
		if username == "" || password == "" {
			appendCSVImportFailure(&result, line, fmt.Errorf("username 和 password 不能为空"))
			continue
		}
		normalizedUsername := normalizeMemberIdentity(username)
		if _, exists := seen[normalizedUsername]; exists {
			appendCSVImportFailure(&result, line, fmt.Errorf("username 在文件中重复"))
			continue
		}
		seen[normalizedUsername] = struct{}{}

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
			Nickname: record["nickname"], Avatar: record["avatar"], Gender: gender, LevelId: levelId,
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

	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	username := normalizeMemberIdentity(req.Username)
	email := normalizeMemberIdentity(req.Email)
	phone := strings.TrimSpace(req.Phone)

	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", req.Id); err != nil {
			return err
		}
		data := do.TenantMember{
			Username:  username,
			Phone:     phone,
			Email:     email,
			Nickname:  req.Nickname,
			Avatar:    req.Avatar,
			Gender:    req.Gender,
			LevelId:   nilMemberLevelId(req.LevelId),
			Status:    req.Status,
			Remark:    req.Remark,
			UpdatedBy: userId,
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
		_, err := dao.TenantMember.Ctx(ctx).
			Where(do.TenantMember{Id: req.Id, TenantId: tenantId}).
			Data(data).
			Update()
		return err
	}

	password := req.Password
	if password == "" {
		return gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "创建会员时密码不能为空")
	}
	if err := Auth().ValidatePassword(ctx, password); err != nil {
		return err
	}
	hash, err := Auth().HashPassword(password)
	if err != nil {
		return err
	}
	_, err = dao.TenantMember.Ctx(ctx).Data(do.TenantMember{
		Id:         utility.GenID(),
		TenantId:   tenantId,
		Username:   username,
		Phone:      phone,
		Email:      email,
		Password:   hash,
		Nickname:   req.Nickname,
		Avatar:     req.Avatar,
		Gender:     req.Gender,
		LevelId:    nilMemberLevelId(req.LevelId),
		Status:     req.Status,
		Remark:     req.Remark,
		RegisterAt: gtime.Now(),
		RegisterIp: registerClientIpFromContext(ctx),
		CreatedBy:  userId,
	}).Insert()
	return err
}

func nilMemberLevelId(levelId int64) interface{} {
	if levelId <= 0 {
		return gdb.Raw("NULL")
	}
	return levelId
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
	return Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		_, err := dao.TenantMember.Ctx(ctx).Data(do.TenantMember{
			Id:         utility.GenID(),
			TenantId:   site.TenantId,
			Username:   username,
			Phone:      strings.TrimSpace(req.Phone),
			Email:      normalizeMemberIdentity(req.Email),
			Password:   hash,
			Nickname:   req.Nickname,
			Status:     consts.StatusEnabled,
			RegisterAt: gtime.Now(),
			RegisterIp: registerClientIpFromContext(ctx),
		}).Insert()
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
			Fields("id, username, password, nickname, status").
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
		return dao.TenantMember.Ctx(ctx).
			Fields("id, tenant_id, username, phone, email, nickname, avatar, gender, COALESCE(level_id, 0) AS level_id, points, status, register_at, register_ip").
			Where(do.TenantMember{Id: claims.MemberId, TenantId: claims.TenantId}).
			Scan(&profile)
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
