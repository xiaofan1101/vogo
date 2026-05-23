package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"golang.org/x/crypto/bcrypt"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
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
	where := "m.tenant_id = $1 AND m.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (m.username ILIKE $%d OR m.nickname ILIKE $%d OR m.phone ILIKE $%d OR m.email ILIKE $%d)", argIdx, argIdx, argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND m.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	if req.LevelId > 0 {
		where += fmt.Sprintf(" AND m.level_id = $%d", argIdx)
		args = append(args, req.LevelId)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("m", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx

	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM tenant_member m"+creatorJoin+" WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT m.id, m.username, m.phone, m.email, m.nickname, m.avatar, m.gender,
		       COALESCE(m.level_id, 0) AS level_id, COALESCE(l.name, '') AS level_name,
		       m.points, m.status, m.register_at, m.register_ip, m.last_login_at, m.remark, m.created_at
		  FROM tenant_member m
		  `+creatorJoin+`
		  LEFT JOIN tenant_member_level l ON l.id = m.level_id AND l.tenant_id = m.tenant_id AND l.deleted_at IS NULL
		 WHERE %s
		 ORDER BY m.created_at DESC, m.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var items []v1.TenantMemberItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantMemberItem{}
	}
	return &v1.TenantMemberListRes{Items: items, Total: totalVal.Int()}, nil
}

// Edit 创建或更新租户会员。
func (s *sMember) Edit(ctx context.Context, req *v1.TenantMemberEditReq) error {
	if !isValidMemberIdentity(req.Username) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "会员账号不能为空")
	}

	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	username := normalizeMemberIdentity(req.Username)
	email := normalizeMemberIdentity(req.Email)
	phone := strings.TrimSpace(req.Phone)
	now := nowString()

	if req.Id > 0 {
		if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", req.Id); err != nil {
			return err
		}
		if req.Password != "" {
			hash, err := Auth().HashPassword(req.Password)
			if err != nil {
				return err
			}
			_, err = g.DB().Ctx(ctx).Exec(ctx,
				`UPDATE tenant_member
				    SET username=$1, phone=$2, email=$3, password=$4, nickname=$5, avatar=$6, gender=$7,
				        level_id=NULLIF($8, 0), status=$9, remark=$10, updated_by=$11, updated_at=$12
				  WHERE id=$13 AND tenant_id=$14 AND deleted_at IS NULL`,
				username, phone, email, hash, req.Nickname, req.Avatar, req.Gender, req.LevelId, req.Status, req.Remark, userId, now, req.Id, tenantId,
			)
			return err
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE tenant_member
			    SET username=$1, phone=$2, email=$3, nickname=$4, avatar=$5, gender=$6,
			        level_id=NULLIF($7, 0), status=$8, remark=$9, updated_by=$10, updated_at=$11
			  WHERE id=$12 AND tenant_id=$13 AND deleted_at IS NULL`,
			username, phone, email, req.Nickname, req.Avatar, req.Gender, req.LevelId, req.Status, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}

	password := req.Password
	if password == "" {
		password = "123456"
	}
	hash, err := Auth().HashPassword(password)
	if err != nil {
		return err
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO tenant_member
		    (id, tenant_id, username, phone, email, password, nickname, avatar, gender, level_id, status, remark, register_at, register_ip, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, 0), $11, $12, $13, $14, $15, $16)`,
		utility.GenID(), tenantId, username, phone, email, hash, req.Nickname, req.Avatar, req.Gender, req.LevelId, req.Status, req.Remark,
		now, registerClientIpFromContext(ctx), userId, now,
	)
	return err
}

func (s *sMember) Delete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	now := nowString()
	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", id); err != nil {
			return err
		}
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE tenant_member SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *sMember) SetStatus(ctx context.Context, id int64, status int) error {
	if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", id); err != nil {
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE tenant_member SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userIdFromContext(ctx), nowString(), id, tenantIdFromContext(ctx),
	)
	return err
}

func (s *sMember) ResetPassword(ctx context.Context, id int64, password string) error {
	if err := checkCreatorDataScopeAccess(ctx, "tenant_member", "m", id); err != nil {
		return err
	}
	hash, err := Auth().HashPassword(password)
	if err != nil {
		return err
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE tenant_member SET password=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		hash, userIdFromContext(ctx), nowString(), id, tenantIdFromContext(ctx),
	)
	return err
}

func (s *sMember) LevelList(ctx context.Context, req *v1.TenantMemberLevelListReq) (*v1.TenantMemberLevelListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1 AND deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND (name ILIKE $%d OR code ILIKE $%d)", argIdx, argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.Status >= 0 {
		where += fmt.Sprintf(" AND status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM tenant_member_level WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, name, code, points_min, discount, status, sort, remark, created_at FROM tenant_member_level WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.TenantMemberLevelItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantMemberLevelItem{}
	}
	return &v1.TenantMemberLevelListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sMember) LevelEdit(ctx context.Context, req *v1.TenantMemberLevelEditReq) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	code := normalizeMemberIdentity(req.Code)
	now := nowString()
	if req.Id > 0 {
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE tenant_member_level
			    SET name=$1, code=$2, points_min=$3, discount=$4, status=$5, sort=$6, remark=$7, updated_by=$8, updated_at=$9
			  WHERE id=$10 AND tenant_id=$11 AND deleted_at IS NULL`,
			req.Name, code, req.PointsMin, req.Discount, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		return err
	}
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO tenant_member_level
		    (id, tenant_id, name, code, points_min, discount, status, sort, remark, created_by, created_at)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		utility.GenID(), tenantId, req.Name, code, req.PointsMin, req.Discount, req.Status, req.Sort, req.Remark, userId, now,
	)
	return err
}

func (s *sMember) LevelDelete(ctx context.Context, ids []int64) error {
	tenantId := tenantIdFromContext(ctx)
	userId := userIdFromContext(ctx)
	now := nowString()
	for _, id := range ids {
		if _, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE tenant_member_level SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		); err != nil {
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
	where := "l.tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.MemberId > 0 {
		where += fmt.Sprintf(" AND l.member_id = $%d", argIdx)
		args = append(args, req.MemberId)
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM tenant_member_points_log l WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(`
		SELECT l.id, l.member_id, COALESCE(m.username, '') AS username, l.change_type, l.points, l.balance, l.reason, l.created_at
		  FROM tenant_member_points_log l
		  LEFT JOIN tenant_member m ON m.id = l.member_id AND m.tenant_id = l.tenant_id
		 WHERE %s
		 ORDER BY l.created_at DESC, l.id DESC
		 LIMIT $%d OFFSET $%d`, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.TenantMemberPointsLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantMemberPointsLogItem{}
	}
	return &v1.TenantMemberPointsLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sMember) LoginLogList(ctx context.Context, req *v1.TenantMemberLoginLogListReq) (*v1.TenantMemberLoginLogListRes, error) {
	tenantId := tenantIdFromContext(ctx)
	where := "tenant_id = $1"
	args := []interface{}{tenantId}
	argIdx := 2
	if req.Keyword != "" {
		where += fmt.Sprintf(" AND username ILIKE $%d", argIdx)
		args = append(args, "%"+strings.TrimSpace(req.Keyword)+"%")
		argIdx++
	}
	if req.Success != "" {
		where += fmt.Sprintf(" AND success = $%d", argIdx)
		args = append(args, req.Success == "true" || req.Success == "1")
		argIdx++
	}
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM tenant_member_login_log WHERE "+where, args...).Value()
	if err != nil {
		return nil, err
	}
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT id, COALESCE(member_id, 0) AS member_id, username, ip, user_agent, success, message, created_at FROM tenant_member_login_log WHERE %s ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)
	var items []v1.TenantMemberLoginLogItem
	if err := g.DB().Ctx(ctx).Raw(query, args...).Scan(&items); err != nil {
		return nil, err
	}
	if items == nil {
		items = []v1.TenantMemberLoginLogItem{}
	}
	return &v1.TenantMemberLoginLogListRes{Items: items, Total: totalVal.Int()}, nil
}

func (s *sMember) PortalRegister(ctx context.Context, req *v1.PortalMemberRegisterReq) error {
	site, err := Tenant().PublicConfig(ctx, &v1.TenantPublicConfigReq{TenantId: req.TenantId, Host: portalRequestHost(ctx)})
	if err != nil {
		return err
	}
	username := normalizeMemberIdentity(req.Username)
	if !isValidMemberIdentity(username) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "账号不能为空")
	}
	hash, err := Auth().HashPassword(req.Password)
	if err != nil {
		return err
	}
	return Tenant().WithTenantContext(ctx, site.TenantId, func(ctx context.Context) error {
		now := nowString()
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO tenant_member
			    (id, tenant_id, username, phone, email, password, nickname, status, register_at, register_ip, created_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, 1, $8, $9, $10)`,
			utility.GenID(), site.TenantId, username, strings.TrimSpace(req.Phone),
			normalizeMemberIdentity(req.Email), hash, req.Nickname, now, registerClientIpFromContext(ctx), now,
		)
		return err
	})
}

func (s *sMember) PortalLogin(ctx context.Context, req *v1.PortalMemberLoginReq) (res *v1.PortalMemberLoginRes, err error) {
	site, err := Tenant().PublicConfig(ctx, &v1.TenantPublicConfigReq{TenantId: req.TenantId, Host: portalRequestHost(ctx)})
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
		if err := g.DB().Ctx(ctx).Raw(
			`SELECT id, username, password, nickname, status
			   FROM tenant_member
			  WHERE tenant_id=$1 AND username=$2 AND deleted_at IS NULL`,
			site.TenantId, username,
		).Scan(&member); err != nil {
			return err
		}
		if member.Id == 0 || bcrypt.CompareHashAndPassword([]byte(member.Password), []byte(req.Password)) != nil {
			return gerror.NewCode(gcode.New(consts.CodePasswordWrong, "", nil), "账号或密码错误")
		}
		if member.Status != consts.StatusEnabled {
			return gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "会员已禁用")
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE tenant_member SET last_login_at=NOW(), updated_at=NOW() WHERE id=$1 AND tenant_id=$2`,
			member.Id, site.TenantId,
		)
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
	return &v1.PortalMemberLoginRes{
		AccessToken: token,
		TenantId:    site.TenantId,
		MemberId:    member.Id,
		Username:    member.Username,
		Nickname:    member.Nickname,
	}, nil
}

func (s *sMember) PortalProfile(ctx context.Context) (*v1.PortalMemberProfileRes, error) {
	claims, err := s.memberClaimsFromRequest(ctx)
	if err != nil {
		return nil, err
	}
	var profile v1.PortalMemberProfileRes
	err = Tenant().WithTenantContext(ctx, claims.TenantId, func(ctx context.Context) error {
		return g.DB().Ctx(ctx).Raw(
			`SELECT id, tenant_id, username, phone, email, nickname, avatar, gender,
			        COALESCE(level_id, 0) AS level_id, points, status, register_at, register_ip
			   FROM tenant_member
			  WHERE id=$1 AND tenant_id=$2 AND deleted_at IS NULL`,
			claims.MemberId, claims.TenantId,
		).Scan(&profile)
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
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO tenant_member_login_log
			    (id, tenant_id, member_id, username, ip, user_agent, success, message, created_at)
			 VALUES ($1, $2, NULLIF($3, 0), $4, $5, $6, $7, $8, $9)`,
			utility.GenID(), tenantId, memberId, username, ip, userAgent, success, message, nowString(),
		)
		return err
	})
}

func portalRequestHost(ctx context.Context) string {
	if r := ghttp.RequestFromCtx(ctx); r != nil {
		return r.Host
	}
	return ""
}
