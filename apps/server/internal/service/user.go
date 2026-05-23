package service

import (
	"context"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sUser struct{}

var userService = &sUser{}

func User() *sUser {
	return userService
}

// GetUserInfo 获取当前用户信息
func (s *sUser) GetUserInfo(ctx context.Context, userId int64) (res *v1.GetUserInfoRes, err error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	var user struct {
		Id                 int64  `json:"id"`
		Username           string `json:"username"`
		RealName           string `json:"real_name"`
		Avatar             string `json:"avatar"`
		MustChangePassword bool   `json:"must_change_password"`
	}

	err = g.DB().Ctx(ctx).Raw(
		"SELECT id, username, real_name, avatar, must_change_password FROM admin_user WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL",
		userId, tenantId,
	).Scan(&user)
	if err != nil || user.Id == 0 {
		return nil, authSessionExpiredError()
	}

	// 查询用户角色编码
	roleCodeVals, err := g.DB().Ctx(ctx).Raw(
		`SELECT r.code FROM admin_role r
		INNER JOIN admin_user_role ur ON ur.role_id = r.id
		WHERE ur.user_id = $1 AND ur.tenant_id = $2 AND r.status = 1 AND r.deleted_at IS NULL`,
		userId, tenantId,
	).Array()
	if err != nil {
		return nil, err
	}
	roleCodes := make([]string, 0, len(roleCodeVals))
	for _, v := range roleCodeVals {
		roleCodes = append(roleCodes, v.String())
	}

	return &v1.GetUserInfoRes{
		UserId:             user.Id,
		Username:           user.Username,
		RealName:           user.RealName,
		Avatar:             user.Avatar,
		Roles:              roleCodes,
		HomePath:           Config().RuntimeString(ctx, "tenant.defaultHomePath", "", "/analytics"),
		Desc:               "",
		MustChangePassword: user.MustChangePassword,
	}, nil
}

// List 获取用户分页列表
func (s *sUser) List(ctx context.Context, req *v1.UserListReq) (*v1.UserListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "u.tenant_id = $1 AND u.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Username != "" {
		where += fmt.Sprintf(" AND u.username ILIKE $%d", argIdx)
		args = append(args, "%"+req.Username+"%")
		argIdx++
	}
	if req.RealName != "" {
		where += fmt.Sprintf(" AND u.real_name ILIKE $%d", argIdx)
		args = append(args, "%"+req.RealName+"%")
		argIdx++
	}
	if req.DeptId > 0 {
		where += fmt.Sprintf(" AND u.dept_id = $%d", argIdx)
		args = append(args, req.DeptId)
		argIdx++
	}
	if req.Status > 0 {
		where += fmt.Sprintf(" AND u.status = $%d", argIdx)
		args = append(args, req.Status)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	dataScopeWhere, dataScopeArgs, nextArgIdx := buildDataScopeConditionWithColumns(dataScopeColumns{
		Alias:        "u",
		UserIdColumn: "id",
		DeptIdColumn: "dept_id",
	}, dataScope, argIdx)
	where += dataScopeWhere
	args = append(args, dataScopeArgs...)
	argIdx = nextArgIdx

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM admin_user u WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf(
		`SELECT u.id, u.username, u.real_name, u.avatar, u.email, u.phone, u.gender, u.dept_id, u.post_ids, u.status, u.sort, u.remark, u.created_at, COALESCE(d.name, '') as dept_name
		FROM admin_user u
		LEFT JOIN admin_dept d ON d.id = u.dept_id AND d.deleted_at IS NULL
		WHERE %s ORDER BY u.sort ASC, u.id ASC LIMIT $%d OFFSET $%d`,
		where, argIdx, argIdx+1,
	)
	args = append(args, req.PageSize, offset)

	// 使用命名类型避免 GoFrame Scan 匿名结构体限制
	type userRow struct {
		Id        int64  `json:"id"`
		Username  string `json:"username"`
		RealName  string `json:"real_name"`
		Avatar    string `json:"avatar"`
		Email     string `json:"email"`
		Phone     string `json:"phone"`
		Gender    int    `json:"gender"`
		DeptId    int64  `json:"dept_id"`
		DeptName  string `json:"dept_name"`
		PostIds   string `json:"post_ids"`
		Status    int    `json:"status"`
		Sort      int    `json:"sort"`
		Remark    string `json:"remark"`
		CreatedAt string `json:"created_at"`
	}
	var items []userRow
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&items)
	if err != nil {
		return nil, err
	}

	result := make([]v1.UserItem, 0, len(items))
	for _, item := range items {
		// 查询用户角色ID
		roleIdVals, _ := g.DB().Ctx(ctx).Raw(
			"SELECT role_id FROM admin_user_role WHERE user_id = $1 AND tenant_id = $2",
			item.Id, tenantId,
		).Array()
		roleIds := make([]int64, 0, len(roleIdVals))
		for _, v := range roleIdVals {
			roleIds = append(roleIds, v.Int64())
		}
		deptScopeIds, err := loadUserDeptScopeIds(ctx, tenantId, item.Id)
		if err != nil {
			return nil, err
		}

		result = append(result, v1.UserItem{
			Id:           item.Id,
			Username:     item.Username,
			RealName:     item.RealName,
			Avatar:       item.Avatar,
			Email:        item.Email,
			Phone:        item.Phone,
			Gender:       item.Gender,
			DeptId:       item.DeptId,
			DeptName:     item.DeptName,
			PostIds:      item.PostIds,
			RoleIds:      stringifyInt64Slice(roleIds),
			DeptScopeIds: stringifyInt64Slice(deptScopeIds),
			Status:       item.Status,
			Sort:         item.Sort,
			Remark:       item.Remark,
			CreatedAt:    item.CreatedAt,
		})
	}

	return &v1.UserListRes{Items: result, Total: total}, nil
}

// Edit 创建或更新用户
func (s *sUser) Edit(ctx context.Context, req *v1.UserEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	var (
		targetUserId int64
		createdUser  bool
	)

	if req.Id > 0 {
		if err := checkUserDataScopeAccess(ctx, req.Id); err != nil {
			return err
		}
		targetUserId = req.Id
		// 更新用户基本信息
		updateSQL := `UPDATE admin_user SET username=$1, real_name=$2, avatar=$3, email=$4, phone=$5, gender=$6, dept_id=$7, post_ids=$8, status=$9, sort=$10, remark=$11, updated_by=$12, updated_at=$13 WHERE id=$14 AND tenant_id=$15 AND deleted_at IS NULL`
		_, err := g.DB().Ctx(ctx).Exec(ctx, updateSQL,
			req.Username, req.RealName, req.Avatar, req.Email, req.Phone, req.Gender, req.DeptId, req.PostIds, req.Status, req.Sort, req.Remark, userId, now, req.Id, tenantId,
		)
		if err != nil {
			return err
		}

		// 如果密码不为空则更新密码
		if req.Password != "" {
			hash, err := Auth().HashPassword(req.Password)
			if err != nil {
				return err
			}
			mustChangePassword := Config().RuntimeBool(ctx, "security.password.forceChangeOnReset", "", true)
			_, err = g.DB().Ctx(ctx).Exec(ctx,
				`UPDATE admin_user SET password=$1, must_change_password=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
				hash, mustChangePassword, now, req.Id, tenantId,
			)
			if err != nil {
				return err
			}
			if err := Online().RemoveSession(ctx, tenantId, req.Id); err != nil {
				g.Log().Warningf(ctx, "重置用户会话失败: %v", err)
			}
		}
	} else {
		// 创建用户 - 密码必填
		if req.Password == "" {
			return gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "创建用户时密码不能为空")
		}

		// 检查用户名是否重复
		countVal, err := g.DB().Ctx(ctx).Raw(
			"SELECT COUNT(*) FROM admin_user WHERE username = $1 AND tenant_id = $2 AND deleted_at IS NULL",
			req.Username, tenantId,
		).Value()
		if err != nil {
			return err
		}
		if countVal.Int() > 0 {
			return gerror.NewCode(gcode.New(consts.CodeUserExists, "", nil), "用户名已存在")
		}
		if err := Tenant().EnsureQuotaAvailable(ctx, tenantId, "max_users", 1); err != nil {
			return err
		}

		hash, err := Auth().HashPassword(req.Password)
		if err != nil {
			return err
		}

		targetUserId = utility.GenID()
		mustChangePassword := Config().RuntimeBool(ctx, "security.password.forceChangeOnReset", "", true)
		_, err = g.DB().Ctx(ctx).Exec(ctx,
			`INSERT INTO admin_user (id, tenant_id, username, password, real_name, avatar, email, phone, gender, dept_id, post_ids, status, sort, remark, must_change_password, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
			targetUserId, tenantId, req.Username, hash, req.RealName, req.Avatar, req.Email, req.Phone, req.Gender, req.DeptId, req.PostIds, req.Status, req.Sort, req.Remark, mustChangePassword, userId, now,
		)
		if err != nil {
			return err
		}
		createdUser = true
	}

	if req.DeptScopeIds != nil {
		if err := ensureTenantDeptIdsAssignable(ctx, tenantId, req.DeptScopeIds); err != nil {
			return err
		}
		if err := ensureDeptScopeGrantAssignable(ctx, req.DeptScopeIds); err != nil {
			return err
		}
	}

	// 更新用户角色关联
	if req.RoleIds != nil {
		_, _ = g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM admin_user_role WHERE user_id = $1 AND tenant_id = $2`,
			targetUserId, tenantId,
		)
		for _, roleId := range req.RoleIds {
			_, err := g.DB().Ctx(ctx).Exec(ctx,
				`INSERT INTO admin_user_role (id, tenant_id, user_id, role_id, created_at) VALUES ($1, $2, $3, $4, $5)`,
				utility.GenID(), tenantId, targetUserId, roleId, now,
			)
			if err != nil {
				return err
			}
		}
	}
	if req.DeptScopeIds != nil {
		if err := replaceUserDeptScopeIds(ctx, tenantId, targetUserId, req.DeptScopeIds, userId, now); err != nil {
			return err
		}
	}

	if createdUser {
		if err := Tenant().NotifyQuotaThreshold(ctx, tenantId, "max_users"); err != nil {
			g.Log().Warningf(ctx, "生成用户数配额通知失败: %v", err)
		}
	}

	return nil
}

// Delete 删除用户
func (s *sUser) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	for _, id := range ids {
		if err := checkUserDataScopeAccess(ctx, id); err != nil {
			return err
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`UPDATE admin_user SET deleted_by=$1, deleted_at=$2 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL`,
			userId, now, id, tenantId,
		)
		if err != nil {
			return err
		}
		// 删除用户角色关联
		_, _ = g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM admin_user_role WHERE user_id = $1 AND tenant_id = $2`,
			id, tenantId,
		)
		_, _ = g.DB().Ctx(ctx).Exec(ctx,
			`DELETE FROM admin_user_data_scope WHERE user_id = $1 AND tenant_id = $2`,
			id, tenantId,
		)
		if err := Online().RemoveSession(ctx, tenantId, id); err != nil {
			g.Log().Warningf(ctx, "删除用户会话失败: %v", err)
		}
	}
	return nil
}

// SetStatus 修改用户状态
func (s *sUser) SetStatus(ctx context.Context, id int64, status int) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")
	if err := checkUserDataScopeAccess(ctx, id); err != nil {
		return err
	}

	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE admin_user SET status=$1, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		status, userId, now, id, tenantId,
	)
	if err == nil && status != consts.StatusEnabled {
		if removeErr := Online().RemoveSession(ctx, tenantId, id); removeErr != nil {
			g.Log().Warningf(ctx, "禁用用户会话失败: %v", removeErr)
		}
	}
	return err
}

// ResetPassword 重置密码
func (s *sUser) ResetPassword(ctx context.Context, id int64, password string) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")
	if err := checkUserDataScopeAccess(ctx, id); err != nil {
		return err
	}

	hash, err := Auth().HashPassword(password)
	if err != nil {
		return err
	}

	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE admin_user SET password=$1, must_change_password=$2, updated_by=$3, updated_at=$4 WHERE id=$5 AND tenant_id=$6 AND deleted_at IS NULL`,
		hash, Config().RuntimeBool(ctx, "security.password.forceChangeOnReset", "", true), userId, now, id, tenantId,
	)
	if err == nil {
		if removeErr := Online().RemoveSession(ctx, tenantId, id); removeErr != nil {
			g.Log().Warningf(ctx, "重置密码会话失败: %v", removeErr)
		}
	}
	return err
}

// ChangePassword 修改当前用户密码。
func (s *sUser) ChangePassword(ctx context.Context, oldPassword, newPassword string) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	var user struct {
		Id       int64  `json:"id"`
		Password string `json:"password"`
	}
	if err := g.DB().Ctx(ctx).Raw(
		`SELECT id, password FROM admin_user WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL`,
		userId, tenantId,
	).Scan(&user); err != nil {
		return err
	}
	if user.Id == 0 {
		return gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}
	if err := Auth().VerifyPassword(user.Password, oldPassword); err != nil {
		return err
	}
	hash, err := Auth().HashPassword(newPassword)
	if err != nil {
		return err
	}
	_, err = g.DB().Ctx(ctx).Exec(ctx,
		`UPDATE admin_user SET password=$1, must_change_password=FALSE, updated_by=$2, updated_at=$3 WHERE id=$4 AND tenant_id=$5 AND deleted_at IS NULL`,
		hash, userId, now, userId, tenantId,
	)
	if err == nil {
		if removeErr := Online().RemoveSession(ctx, tenantId, userId); removeErr != nil {
			g.Log().Warningf(ctx, "修改密码会话失效失败: %v", removeErr)
		}
	}
	return err
}
