package service

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/system"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	"vogo/utility"
)

type sUser struct{}

var userService = &sUser{}

func User() *sUser {
	return userService
}

func (s *sUser) GetCurrentProfile(ctx context.Context) (*model.CurrentUserProfile, error) {
	profile := &model.CurrentUserProfile{}
	if err := dao.AdminUser.Ctx(ctx).
		Fields("id AS user_id, username, real_name, avatar, email, phone, gender").
		Where(do.AdminUser{Id: userIdFromContext(ctx), TenantId: tenantIdFromContext(ctx)}).
		Scan(profile); err != nil {
		return nil, err
	}
	if profile.UserId == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}
	return profile, nil
}

func (s *sUser) UpdateCurrentProfile(ctx context.Context, input model.UpdateCurrentUserProfileInput) error {
	if err := validateOptionalPhone(input.Phone); err != nil {
		return err
	}
	_, err := dao.AdminUser.Ctx(ctx).
		Where(do.AdminUser{Id: userIdFromContext(ctx), TenantId: tenantIdFromContext(ctx)}).
		Data(do.AdminUser{
			RealName:  strings.TrimSpace(input.RealName),
			Avatar:    strings.TrimSpace(input.Avatar),
			Email:     strings.TrimSpace(input.Email),
			Phone:     strings.TrimSpace(input.Phone),
			Gender:    input.Gender,
			UpdatedBy: userIdFromContext(ctx),
		}).
		Update()
	return err
}

func (s *sUser) GetNotificationPreferences(ctx context.Context) (model.NotificationPreferences, error) {
	preferences := model.NotificationPreferences{
		AccountSecurity: true,
		SystemMessage:   true,
		TodoTask:        true,
	}
	var row struct {
		Preferences *gjson.Json `json:"notification_preferences"`
	}
	if err := dao.AdminUser.Ctx(ctx).
		Fields("notification_preferences").
		Where(do.AdminUser{Id: userIdFromContext(ctx), TenantId: tenantIdFromContext(ctx)}).
		Scan(&row); err != nil {
		return preferences, err
	}
	if row.Preferences != nil {
		if err := row.Preferences.Scan(&preferences); err != nil {
			return preferences, err
		}
	}
	return preferences, nil
}

func (s *sUser) UpdateNotificationPreferences(ctx context.Context, preferences model.NotificationPreferences) error {
	_, err := dao.AdminUser.Ctx(ctx).
		Where(do.AdminUser{Id: userIdFromContext(ctx), TenantId: tenantIdFromContext(ctx)}).
		Data(do.AdminUser{
			NotificationPreferences: gjson.New(preferences),
			UpdatedBy:               userIdFromContext(ctx),
		}).
		Update()
	return err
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

	roleIds, err := roleIdsForUser(ctx, tenantId, userId)
	if err != nil {
		return nil, err
	}
	roleCodes := make([]string, 0, len(roleIds))
	if len(roleIds) > 0 {
		roleCodeVals, roleErr := dao.AdminRole.Ctx(ctx).
			Fields("code").
			Where(do.AdminRole{TenantId: tenantId}).
			WhereIn("id", roleIds).
			Array()
		if roleErr != nil {
			return nil, roleErr
		}
		for _, value := range roleCodeVals {
			roleCodes = append(roleCodes, value.String())
		}
	}

	return &v1.GetUserInfoRes{
		UserId:             user.Id,
		TenantId:           tenantId,
		Username:           user.Username,
		RealName:           user.RealName,
		Avatar:             user.Avatar,
		Roles:              roleCodes,
		HomePath:           Config().RuntimeString(ctx, "tenant.defaultHomePath", "", "/analytics"),
		Desc:               "",
		MustChangePassword: user.MustChangePassword,
	}, nil
}

func applyAccountEffectiveStatusFilter(model *gdb.Model, status string) *gdb.Model {
	switch status {
	case AccountEffectiveStatusActive:
		return model.
			Where("u.status", consts.StatusEnabled).
			Where("(u.valid_from IS NULL OR u.valid_from <= NOW())").
			Where("(u.valid_until IS NULL OR u.valid_until >= NOW())")
	case AccountEffectiveStatusNotStarted:
		return model.
			Where("u.status", consts.StatusEnabled).
			Where("u.valid_from > NOW()")
	case AccountEffectiveStatusExpired:
		return model.
			Where("u.status", consts.StatusEnabled).
			Where("u.valid_until < NOW()")
	case AccountEffectiveStatusDisabled:
		return model.Where("u.status <> ?", consts.StatusEnabled)
	default:
		return model
	}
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
		model = applyAccountEffectiveStatusFilter(model, req.EffectiveStatus)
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
		Id         int64       `json:"id"`
		Username   string      `json:"username"`
		RealName   string      `json:"real_name"`
		Avatar     string      `json:"avatar"`
		Email      string      `json:"email"`
		Phone      string      `json:"phone"`
		Gender     int         `json:"gender"`
		DeptId     int64       `json:"dept_id"`
		DeptName   string      `json:"dept_name"`
		PostIds    string      `json:"post_ids"`
		ValidFrom  *gtime.Time `json:"valid_from"`
		ValidUntil *gtime.Time `json:"valid_until"`
		Status     int         `json:"status"`
		Sort       int         `json:"sort"`
		Remark     string      `json:"remark"`
		CreatedAt  string      `json:"created_at"`
	}
	var items []userRow
	if err := buildModel().
		Fields("u.id, u.username, u.real_name, u.avatar, u.email, u.phone, u.gender, u.dept_id, u.post_ids, u.valid_from, u.valid_until, u.status, u.sort, u.remark, u.created_at, COALESCE(d.name, '') as dept_name").
		Order("u.sort ASC, u.id ASC").
		Limit(offset, req.PageSize).
		Scan(&items); err != nil {
		return nil, err
	}
	fieldPermissions, err := Role().CurrentFieldPermissions(ctx)
	if err != nil {
		return nil, err
	}
	superRoleId, err := platformSuperAdminRoleId(ctx, tenantId, false)
	if err != nil {
		return nil, err
	}
	permanentSuperCount, err := countPermanentPlatformSuperAdmins(ctx, tenantId, superRoleId, 0)
	if err != nil {
		return nil, err
	}

	result := make([]v1.UserItem, 0, len(items))
	now := time.Now()
	for _, item := range items {
		if !fieldPermissions.Allows("system:user:email") {
			item.Email = ""
		}
		if !fieldPermissions.Allows("system:user:phone") {
			item.Phone = ""
		}
		roleIds, err := loadUserRoleIds(ctx, tenantId, item.Id)
		if err != nil {
			return nil, err
		}
		isPlatformSuperAdmin := containsInt64(roleIds, superRoleId)
		isPermanentPlatformSuperAdmin := isPlatformSuperAdmin &&
			isPermanentPlatformSuperAdminAccount(item.Status, item.ValidFrom, item.ValidUntil)
		deptScopeIds, err := loadUserDeptScopeIds(ctx, tenantId, item.Id)
		if err != nil {
			return nil, err
		}

		result = append(result, v1.UserItem{
			Id:                       item.Id,
			Username:                 item.Username,
			RealName:                 item.RealName,
			Avatar:                   item.Avatar,
			Email:                    item.Email,
			Phone:                    item.Phone,
			Gender:                   item.Gender,
			DeptId:                   item.DeptId,
			DeptName:                 item.DeptName,
			PostIds:                  item.PostIds,
			RoleIds:                  stringifyInt64Slice(roleIds),
			IsPlatformSuperAdmin:     isPlatformSuperAdmin,
			IsLastPlatformSuperAdmin: isPermanentPlatformSuperAdmin && permanentSuperCount == 1,
			DeptScopeIds:             stringifyInt64Slice(deptScopeIds),
			ValidFrom:                item.ValidFrom,
			ValidUntil:               item.ValidUntil,
			EffectiveStatus:          AccountEffectiveStatusAt(now, item.Status, item.ValidFrom, item.ValidUntil),
			Status:                   item.Status,
			Sort:                     item.Sort,
			Remark:                   item.Remark,
			CreatedAt:                item.CreatedAt,
		})
	}

	return &v1.UserListRes{Items: result, Total: total}, nil
}

func formatOptionalGTime(value *gtime.Time) string {
	if value == nil {
		return ""
	}
	return value.Time.Format("2006-01-02 15:04:05")
}

func (s *sUser) ExportCSV(ctx context.Context, input model.UserCSVExportInput) ([]byte, error) {
	rows := [][]string{{
		"username", "password", "real_name", "email", "phone", "gender", "dept_id",
		"post_ids", "role_ids", "valid_from", "valid_until", "effective_status", "status", "sort", "remark", "created_at",
	}}
	for page := 1; ; page++ {
		result, err := s.List(ctx, &v1.UserListReq{
			Page: page, PageSize: 100, Username: input.Username, RealName: input.RealName,
			DeptId: input.DeptId, Status: input.Status, EffectiveStatus: input.EffectiveStatus,
		})
		if err != nil {
			return nil, err
		}
		for _, item := range result.Items {
			rows = append(rows, []string{
				item.Username, "", item.RealName, item.Email, item.Phone,
				strconv.Itoa(item.Gender), strconv.FormatInt(item.DeptId, 10), item.PostIds,
				strings.Join(item.RoleIds, ","), formatOptionalGTime(item.ValidFrom), formatOptionalGTime(item.ValidUntil),
				item.EffectiveStatus, strconv.Itoa(item.Status), strconv.Itoa(item.Sort),
				item.Remark, item.CreatedAt,
			})
		}
		if page*100 >= result.Total {
			break
		}
	}
	return encodeCSVForDownload(rows)
}

func (s *sUser) ImportCSV(ctx context.Context, reader io.Reader) (model.CSVImportResult, error) {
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
		normalizedUsername := strings.ToLower(username)
		if _, exists := seen[normalizedUsername]; exists {
			appendCSVImportFailure(&result, line, fmt.Errorf("username 在文件中重复"))
			continue
		}
		seen[normalizedUsername] = struct{}{}

		gender, parseErr := parseCSVInt(record["gender"], 0)
		if parseErr == nil && (gender < 0 || gender > 2) {
			parseErr = fmt.Errorf("gender 只能是 0、1 或 2")
		}
		deptId, deptErr := parseCSVInt64(record["dept_id"], 0)
		roleIds, roleErr := parseCSVInt64List(record["role_ids"])
		validFrom, validFromErr := parseCSVOptionalTime(record["valid_from"])
		validUntil, validUntilErr := parseCSVOptionalTime(record["valid_until"])
		status, statusErr := parseCSVStatus(record["status"], consts.StatusEnabled)
		sort, sortErr := parseCSVInt(record["sort"], 0)
		validityErr := validateAccountValidityWindow(validFrom, validUntil)
		if parseErr != nil || deptErr != nil || roleErr != nil || validFromErr != nil || validUntilErr != nil || validityErr != nil || statusErr != nil || sortErr != nil {
			appendCSVImportFailure(&result, line, firstCSVImportError(parseErr, deptErr, roleErr, validFromErr, validUntilErr, validityErr, statusErr, sortErr))
			continue
		}

		err = s.Edit(ctx, &v1.UserEditReq{
			Username: username, Password: password, RealName: record["real_name"],
			Email: record["email"], Phone: record["phone"], Gender: gender, DeptId: deptId,
			PostIds: record["post_ids"], RoleIds: roleIds, ValidFrom: validFrom, ValidUntil: validUntil,
			Status: status, Sort: sort,
			Remark: record["remark"],
		})
		if err != nil {
			appendCSVImportFailure(&result, line, safeCSVWriteError(err))
			continue
		}
		result.Imported++
	}
	return result, nil
}

// Edit 创建或更新用户
func (s *sUser) Edit(ctx context.Context, req *v1.UserEditReq) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	if err := validateOptionalPhone(req.Phone); err != nil {
		return err
	}
	if err := validateAccountValidityWindow(req.ValidFrom, req.ValidUntil); err != nil {
		return err
	}
	if req.RoleIds != nil {
		if err := ensureTenantRoleIdsAssignable(ctx, tenantId, req.RoleIds); err != nil {
			return err
		}
	}
	if req.DeptScopeIds != nil {
		if err := ensureTenantDeptIdsAssignable(ctx, tenantId, req.DeptScopeIds); err != nil {
			return err
		}
		if err := ensureDeptScopeGrantAssignable(ctx, req.DeptScopeIds); err != nil {
			return err
		}
	}
	superRoleId, err := lockPlatformSuperAdminRole(ctx, tenantId)
	if err != nil {
		return err
	}

	var (
		targetUserId         int64
		createdUser          bool
		accountAccessChanged bool
	)

	if req.Id > 0 {
		if err := checkUserDataScopeAccess(ctx, req.Id); err != nil {
			return err
		}
		var currentAccess struct {
			Id         int64       `json:"id"`
			Status     int         `json:"status"`
			ValidFrom  *gtime.Time `json:"valid_from"`
			ValidUntil *gtime.Time `json:"valid_until"`
		}
		if err := dao.AdminUser.Ctx(ctx).
			Fields("id, status, valid_from, valid_until").
			Where(do.AdminUser{Id: req.Id, TenantId: tenantId}).
			Scan(&currentAccess); err != nil {
			return err
		}
		if currentAccess.Id == 0 {
			return gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
		}
		currentRoleIds, err := loadUserRoleIds(ctx, tenantId, req.Id)
		if err != nil {
			return err
		}
		nextRoleIds := currentRoleIds
		if req.RoleIds != nil {
			nextRoleIds = req.RoleIds
			accountAccessChanged = !sameInt64Set(currentRoleIds, nextRoleIds)
		}
		currentHasSuperRole := containsInt64(currentRoleIds, superRoleId)
		nextHasSuperRole := containsInt64(nextRoleIds, superRoleId)
		if err = validatePlatformSuperAdminMutationActor(
			ctx, tenantId, userId, superRoleId, currentHasSuperRole || nextHasSuperRole,
		); err != nil {
			return err
		}
		currentPermanentSuper := currentHasSuperRole &&
			isPermanentPlatformSuperAdminAccount(currentAccess.Status, currentAccess.ValidFrom, currentAccess.ValidUntil)
		nextPermanentSuper := nextHasSuperRole &&
			isPermanentPlatformSuperAdminAccount(req.Status, req.ValidFrom, req.ValidUntil)
		otherPermanentSuperCount, err := countPermanentPlatformSuperAdmins(ctx, tenantId, superRoleId, req.Id)
		if err != nil {
			return err
		}
		if err = validateLastPlatformSuperAdmin(currentPermanentSuper, nextPermanentSuper, otherPermanentSuperCount); err != nil {
			return err
		}
		accountAccessChanged = currentAccess.Status != req.Status ||
			!sameOptionalGTime(currentAccess.ValidFrom, req.ValidFrom) ||
			!sameOptionalGTime(currentAccess.ValidUntil, req.ValidUntil) ||
			accountAccessChanged
		targetUserId = req.Id
		_, err = dao.AdminUser.Ctx(ctx).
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
		if _, err := dao.AdminUser.Ctx(ctx).
			Where(do.AdminUser{Id: req.Id, TenantId: tenantId}).
			Data(struct {
				ValidFrom  any `orm:"valid_from"`
				ValidUntil any `orm:"valid_until"`
			}{ValidFrom: req.ValidFrom, ValidUntil: req.ValidUntil}).
			Update(); err != nil {
			return err
		}

		// 如果密码不为空则更新密码
		if req.Password != "" {
			if err := Auth().ValidatePassword(ctx, req.Password); err != nil {
				return err
			}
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
		if err := Auth().ValidatePassword(ctx, req.Password); err != nil {
			return err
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
		if err = validatePlatformSuperAdminMutationActor(
			ctx, tenantId, userId, superRoleId, containsInt64(req.RoleIds, superRoleId),
		); err != nil {
			return err
		}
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
			ValidFrom:          req.ValidFrom,
			ValidUntil:         req.ValidUntil,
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
	if accountAccessChanged {
		if err := Online().RemoveSession(ctx, tenantId, targetUserId); err != nil {
			g.Log().Warningf(ctx, "更新账号访问权限后清理会话失败: %v", err)
		}
	}

	return nil
}

func sameOptionalGTime(left, right *gtime.Time) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Time.Equal(right.Time)
}

func containsInt64(values []int64, target int64) bool {
	if target == 0 {
		return false
	}
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func sameInt64Set(left, right []int64) bool {
	if len(left) != len(right) {
		return false
	}
	seen := make(map[int64]int, len(left))
	for _, value := range left {
		seen[value]++
	}
	for _, value := range right {
		if seen[value] == 0 {
			return false
		}
		seen[value]--
	}
	return true
}

func loadUserRoleIds(ctx context.Context, tenantId string, userId int64) ([]int64, error) {
	values, err := dao.AdminUserRole.Ctx(ctx).
		Fields("role_id").
		Where(do.AdminUserRole{TenantId: tenantId, UserId: userId}).
		Array()
	if err != nil {
		return nil, err
	}
	roleIds := make([]int64, 0, len(values))
	for _, value := range values {
		roleIds = append(roleIds, value.Int64())
	}
	return roleIds, nil
}

func platformSuperAdminRoleId(ctx context.Context, tenantId string, lock bool) (int64, error) {
	if tenantId != consts.DefaultTenantId {
		return 0, nil
	}
	var row struct {
		Id int64 `json:"id"`
	}
	model := dao.AdminRole.Ctx(ctx).
		Fields("id").
		Where(do.AdminRole{TenantId: tenantId, Code: consts.RoleCodePlatformSuperAdmin}).
		Where("is_builtin", true)
	if lock {
		model = model.LockUpdate()
	}
	if err := model.Scan(&row); err != nil {
		return 0, err
	}
	if row.Id == 0 {
		return 0, gerror.NewCode(gcode.New(consts.CodeError, "", nil), "平台超级管理员角色不存在")
	}
	return row.Id, nil
}

func lockPlatformSuperAdminRole(ctx context.Context, tenantId string) (int64, error) {
	return platformSuperAdminRoleId(ctx, tenantId, true)
}

func userHasPlatformSuperAdminRole(ctx context.Context, tenantId string, userId, superRoleId int64) (bool, error) {
	if superRoleId == 0 {
		return false, nil
	}
	count, err := dao.AdminUserRole.Ctx(ctx).
		Where(do.AdminUserRole{TenantId: tenantId, UserId: userId, RoleId: superRoleId}).
		Count()
	return count > 0, err
}

func platformSuperAdminUserModel(ctx context.Context, tenantId string, superRoleId int64) *gdb.Model {
	return dao.AdminUser.Ctx(ctx).
		As("u").
		InnerJoin("admin_user_role ur", "ur.user_id = u.id AND ur.tenant_id = u.tenant_id").
		Where("u.tenant_id", tenantId).
		Where("ur.role_id", superRoleId)
}

func effectivePlatformSuperAdminModel(ctx context.Context, tenantId string, superRoleId int64) *gdb.Model {
	return platformSuperAdminUserModel(ctx, tenantId, superRoleId).
		Where("u.status", consts.StatusEnabled).
		Where("(u.valid_from IS NULL OR u.valid_from <= NOW())").
		Where("(u.valid_until IS NULL OR u.valid_until >= NOW())")
}

func countEffectivePlatformSuperAdmins(ctx context.Context, tenantId string, superRoleId, excludeUserId int64) (int, error) {
	if superRoleId == 0 {
		return 0, nil
	}
	model := effectivePlatformSuperAdminModel(ctx, tenantId, superRoleId)
	if excludeUserId > 0 {
		model = model.Where("u.id <> ?", excludeUserId)
	}
	return model.Count()
}

func isPermanentPlatformSuperAdminAccount(status int, validFrom, validUntil *gtime.Time) bool {
	return status == consts.StatusEnabled && validFrom == nil && validUntil == nil
}

func countPermanentPlatformSuperAdmins(ctx context.Context, tenantId string, superRoleId, excludeUserId int64) (int, error) {
	if superRoleId == 0 {
		return 0, nil
	}
	model := platformSuperAdminUserModel(ctx, tenantId, superRoleId).
		Where("u.status", consts.StatusEnabled).
		WhereNull("u.valid_from").
		WhereNull("u.valid_until")
	if excludeUserId > 0 {
		model = model.Where("u.id <> ?", excludeUserId)
	}
	return model.Count()
}

func userIsEffectivePlatformSuperAdmin(ctx context.Context, tenantId string, userId, superRoleId int64) (bool, error) {
	if superRoleId == 0 {
		return false, nil
	}
	count, err := effectivePlatformSuperAdminModel(ctx, tenantId, superRoleId).
		Where("u.id", userId).
		Count()
	return count > 0, err
}

func validatePlatformSuperAdminMutationActor(ctx context.Context, tenantId string, actorUserId, superRoleId int64, protected bool) error {
	if !protected {
		return nil
	}
	allowed, err := userIsEffectivePlatformSuperAdmin(ctx, tenantId, actorUserId, superRoleId)
	if err != nil {
		return err
	}
	if !allowed {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "只有平台超级管理员可以管理超级管理员账号")
	}
	return nil
}

func validateLastPlatformSuperAdmin(currentPermanent, nextPermanent bool, otherPermanentCount int) error {
	if currentPermanent && !nextPermanent && otherPermanentCount == 0 {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "必须至少保留一个永久有效的平台超级管理员账号")
	}
	return nil
}

type userProtectionState struct {
	Id         int64       `json:"id"`
	Status     int         `json:"status"`
	ValidFrom  *gtime.Time `json:"valid_from"`
	ValidUntil *gtime.Time `json:"valid_until"`
}

func loadUserProtectionState(ctx context.Context, tenantId string, userId int64, lock bool) (userProtectionState, error) {
	var state userProtectionState
	model := dao.AdminUser.Ctx(ctx).
		Fields("id, status, valid_from, valid_until").
		Where(do.AdminUser{Id: userId, TenantId: tenantId})
	if lock {
		model = model.LockUpdate()
	}
	if err := model.Scan(&state); err != nil {
		return userProtectionState{}, err
	}
	if state.Id == 0 {
		return userProtectionState{}, gerror.NewCode(gcode.New(consts.CodeUserNotFound, "", nil), "用户不存在")
	}
	return state, nil
}

func ensureTenantRoleIdsAssignable(ctx context.Context, tenantId string, roleIds []int64) error {
	if len(roleIds) == 0 {
		return nil
	}
	values, err := dao.AdminRole.Ctx(ctx).
		Fields("id").
		Where(do.AdminRole{TenantId: tenantId}).
		WhereIn("id", roleIds).
		Array()
	if err != nil {
		return err
	}
	allowed := make([]int64, 0, len(values))
	for _, value := range values {
		allowed = append(allowed, value.Int64())
	}
	if !requestedIDsAllowed(roleIds, allowed) {
		return gerror.NewCode(gcode.New(consts.CodeNoPermission, "", nil), "存在不可分配的角色")
	}
	return nil
}

// Delete 删除用户
func (s *sUser) Delete(ctx context.Context, ids []int64) error {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	superRoleId, err := lockPlatformSuperAdminRole(ctx, tenantId)
	if err != nil {
		return err
	}

	for _, id := range ids {
		if err := checkUserDataScopeAccess(ctx, id); err != nil {
			return err
		}
		state, err := loadUserProtectionState(ctx, tenantId, id, true)
		if err != nil {
			return err
		}
		hasSuperRole, err := userHasPlatformSuperAdminRole(ctx, tenantId, id, superRoleId)
		if err != nil {
			return err
		}
		if err = validatePlatformSuperAdminMutationActor(ctx, tenantId, userId, superRoleId, hasSuperRole); err != nil {
			return err
		}
		currentPermanentSuper := hasSuperRole &&
			isPermanentPlatformSuperAdminAccount(state.Status, state.ValidFrom, state.ValidUntil)
		otherPermanentSuperCount, err := countPermanentPlatformSuperAdmins(ctx, tenantId, superRoleId, id)
		if err != nil {
			return err
		}
		if err = validateLastPlatformSuperAdmin(currentPermanentSuper, false, otherPermanentSuperCount); err != nil {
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
	superRoleId, err := lockPlatformSuperAdminRole(ctx, tenantId)
	if err != nil {
		return err
	}
	state, err := loadUserProtectionState(ctx, tenantId, id, true)
	if err != nil {
		return err
	}
	hasSuperRole, err := userHasPlatformSuperAdminRole(ctx, tenantId, id, superRoleId)
	if err != nil {
		return err
	}
	if err = validatePlatformSuperAdminMutationActor(ctx, tenantId, userId, superRoleId, hasSuperRole); err != nil {
		return err
	}
	currentPermanentSuper := hasSuperRole &&
		isPermanentPlatformSuperAdminAccount(state.Status, state.ValidFrom, state.ValidUntil)
	nextPermanentSuper := hasSuperRole &&
		isPermanentPlatformSuperAdminAccount(status, state.ValidFrom, state.ValidUntil)
	otherPermanentSuperCount, err := countPermanentPlatformSuperAdmins(ctx, tenantId, superRoleId, id)
	if err != nil {
		return err
	}
	if err = validateLastPlatformSuperAdmin(currentPermanentSuper, nextPermanentSuper, otherPermanentSuperCount); err != nil {
		return err
	}

	_, err = dao.AdminUser.Ctx(ctx).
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
	superRoleId, err := lockPlatformSuperAdminRole(ctx, tenantId)
	if err != nil {
		return err
	}
	hasSuperRole, err := userHasPlatformSuperAdminRole(ctx, tenantId, id, superRoleId)
	if err != nil {
		return err
	}
	if err = validatePlatformSuperAdminMutationActor(ctx, tenantId, userId, superRoleId, hasSuperRole); err != nil {
		return err
	}
	if err := Auth().ValidatePassword(ctx, password); err != nil {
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
	if oldPassword == newPassword {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "新密码不能与旧密码相同")
	}
	if err := Auth().ValidatePassword(ctx, newPassword); err != nil {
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
