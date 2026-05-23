package service

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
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

	err = dao.AdminUser.Ctx(ctx).
		Fields("id, username, real_name, avatar, must_change_password").
		Where(do.AdminUser{Id: userId, TenantId: tenantId}).
		Scan(&user)
	if err != nil || user.Id == 0 {
		return nil, authSessionExpiredError()
	}

	// 查询用户角色编码
	roleCodeVals, err := dao.AdminRole.Ctx(ctx).
		As("r").
		InnerJoin("admin_user_role ur", "ur.role_id = r.id").
		Fields("r.code").
		Where("ur.user_id", userId).
		Where("ur.tenant_id", tenantId).
		Where("r.status", 1).
		Array()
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

	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.AdminUser.Ctx(ctx).
			As("u").
			LeftJoin("admin_dept d", "d.id = u.dept_id AND d.deleted_at IS NULL").
			Where("u.tenant_id", tenantId)
		if req.Username != "" {
			model = model.Where("u.username ILIKE ?", "%"+req.Username+"%")
		}
		if req.RealName != "" {
			model = model.Where("u.real_name ILIKE ?", "%"+req.RealName+"%")
		}
		if req.DeptId > 0 {
			model = model.Where("u.dept_id", req.DeptId)
		}
		if req.Status > 0 {
			model = model.Where("u.status", req.Status)
		}
		return applyDataScopeModelCondition(model, dataScopeColumns{
			Alias:        "u",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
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
	if err := buildModel().
		Fields("u.id, u.username, u.real_name, u.avatar, u.email, u.phone, u.gender, u.dept_id, u.post_ids, u.status, u.sort, u.remark, u.created_at, COALESCE(d.name, '') as dept_name").
		Order("u.sort ASC, u.id ASC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}

	result := make([]v1.UserItem, 0, len(items))
	for _, item := range items {
		// 查询用户角色ID
		roleIdVals, _ := dao.AdminUserRole.Ctx(ctx).
			Fields("role_id").
			Where(do.AdminUserRole{UserId: item.Id, TenantId: tenantId}).
			Array()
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

	var (
		targetUserId int64
		createdUser  bool
	)

	if req.Id > 0 {
		if err := checkUserDataScopeAccess(ctx, req.Id); err != nil {
			return err
		}
		targetUserId = req.Id
		_, err := dao.AdminUser.Ctx(ctx).
			Where(do.AdminUser{Id: req.Id, TenantId: tenantId}).
			Data(do.AdminUser{
				Username:  req.Username,
				RealName:  req.RealName,
				Avatar:    req.Avatar,
				Email:     req.Email,
				Phone:     req.Phone,
				Gender:    req.Gender,
				DeptId:    req.DeptId,
				PostIds:   req.PostIds,
				Status:    req.Status,
				Sort:      req.Sort,
				Remark:    req.Remark,
				UpdatedBy: userId,
			}).
			Update()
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
			_, err = dao.AdminUser.Ctx(ctx).
				Where(do.AdminUser{Id: req.Id, TenantId: tenantId}).
				Data(do.AdminUser{Password: hash, MustChangePassword: mustChangePassword}).
				Update()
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
		count, err := dao.AdminUser.Ctx(ctx).
			Where(do.AdminUser{Username: req.Username, TenantId: tenantId}).
			Count()
		if err != nil {
			return err
		}
		if count > 0 {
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
		_, err = dao.AdminUser.Ctx(ctx).Data(do.AdminUser{
			Id:                 targetUserId,
			TenantId:           tenantId,
			Username:           req.Username,
			Password:           hash,
			RealName:           req.RealName,
			Avatar:             req.Avatar,
			Email:              req.Email,
			Phone:              req.Phone,
			Gender:             req.Gender,
			DeptId:             req.DeptId,
			PostIds:            req.PostIds,
			Status:             req.Status,
			Sort:               req.Sort,
			Remark:             req.Remark,
			MustChangePassword: mustChangePassword,
			CreatedBy:          userId,
		}).Insert()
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
		_, _ = dao.AdminUserRole.Ctx(ctx).Where(do.AdminUserRole{UserId: targetUserId, TenantId: tenantId}).Delete()
		for _, roleId := range req.RoleIds {
			if _, err := dao.AdminUserRole.Ctx(ctx).Data(do.AdminUserRole{
				Id:       utility.GenID(),
				TenantId: tenantId,
				UserId:   targetUserId,
				RoleId:   roleId,
			}).Insert(); err != nil {
				return err
			}
		}
	}
	if req.DeptScopeIds != nil {
		if err := replaceUserDeptScopeIds(ctx, tenantId, targetUserId, req.DeptScopeIds, userId); err != nil {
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

	for _, id := range ids {
		if err := checkUserDataScopeAccess(ctx, id); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).
			Where(do.AdminUser{Id: id, TenantId: tenantId}).
			Data(do.AdminUser{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.AdminUser.Ctx(ctx).
			Where(do.AdminUser{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
		_, _ = dao.AdminUserRole.Ctx(ctx).Where(do.AdminUserRole{UserId: id, TenantId: tenantId}).Delete()
		_, _ = dao.AdminUserDataScope.Ctx(ctx).Where(do.AdminUserDataScope{UserId: id, TenantId: tenantId}).Delete()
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
	if err := checkUserDataScopeAccess(ctx, id); err != nil {
		return err
	}

	_, err := dao.AdminUser.Ctx(ctx).
		Where(do.AdminUser{Id: id, TenantId: tenantId}).
		Data(do.AdminUser{Status: status, UpdatedBy: userId}).
		Update()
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
	if err := checkUserDataScopeAccess(ctx, id); err != nil {
		return err
	}

	hash, err := Auth().HashPassword(password)
	if err != nil {
		return err
	}

	_, err = dao.AdminUser.Ctx(ctx).
		Where(do.AdminUser{Id: id, TenantId: tenantId}).
		Data(do.AdminUser{
			Password:           hash,
			MustChangePassword: Config().RuntimeBool(ctx, "security.password.forceChangeOnReset", "", true),
			UpdatedBy:          userId,
		}).
		Update()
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

	var user struct {
		Id       int64  `json:"id"`
		Password string `json:"password"`
	}
	if err := dao.AdminUser.Ctx(ctx).
		Fields("id, password").
		Where(do.AdminUser{Id: userId, TenantId: tenantId}).
		Scan(&user); err != nil {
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
	_, err = dao.AdminUser.Ctx(ctx).
		Where(do.AdminUser{Id: userId, TenantId: tenantId}).
		Data(do.AdminUser{Password: hash, MustChangePassword: false, UpdatedBy: userId}).
		Update()
	if err == nil {
		if removeErr := Online().RemoveSession(ctx, tenantId, userId); removeErr != nil {
			g.Log().Warningf(ctx, "修改密码会话失效失败: %v", removeErr)
		}
	}
	return err
}
