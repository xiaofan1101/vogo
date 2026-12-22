// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// AdminUserDao is the data access object for the table admin_user.
type AdminUserDao struct {
	table    string             // table is the underlying table name of the DAO.
	group    string             // group is the database configuration group name of the current DAO.
	columns  AdminUserColumns   // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler // handlers for customized model modification.
}

// AdminUserColumns defines and stores column names for the table admin_user.
type AdminUserColumns struct {
	Id                      string //
	TenantId                string //
	Username                string // 用户名
	Password                string // 密码
	LocalLoginEnabled       string // 本地密码登录开关；目录账号默认关闭，不允许普通资料编辑修改
	IdentitySourceId        string // 后台账号身份源；0 为本地账号；会员账号不使用该字段
	RealName                string // 真实姓名
	AvatarAttachmentId      string // 头像附件ID；NULL 表示没有设置头像，接口按附件签名下发访问地址
	Email                   string // 邮箱
	Phone                   string // 手机号
	NotificationPreferences string // 站外通知开关：accountSecurity 账户安全、systemMessage 系统消息、todoTask 待办任务；只管邮件、短信和机器人私信，站内信始终保留
	Gender                  string // 性别(0未知 1男 2女)
	DeptId                  string // 账号所属部门，数据权限依据，0 表示未分配；本地账号与人员主部门一致
	PostIds                 string // 岗位ID列表(逗号分隔)
	ValidFrom               string // 账号生效时间
	ValidUntil              string // 账号失效时间
	Status                  string //
	Remark                  string //
	CreatedBy               string //
	UpdatedBy               string //
	DeletedBy               string //
	CreatedAt               string //
	UpdatedAt               string //
	DeletedAt               string //
	MustChangePassword      string // 是否要求用户下次登录后先修改密码
	LockedUntil             string // 管理员手动锁定截止时间；为空或早于当前时间表示未锁定，不作为失败计数重置点
	LastLoginAt             string // 最近一次登录成功的时间；登录不计为修改账号
	DeleteBatchId           string // 当前软删除所属批次；仅恢复同一主记录删除带走的关联，NULL 表示活动记录或独立解绑
	LoginFailureResetAt     string // 登录失败计数重置点，由解除锁定、找回密码和平台重置租户管理员密码写入；之前各 IP 的登录失败不再计入，为空表示从未解除
	LockScreenPreferences   string // 个人锁屏背景设置，NULL 表示沿用租户设置
	Preferences             string // 个人偏好设置（外观、布局、语言等），只记与默认值不同的项；NULL 表示全部使用默认值
	MfaSecret               string // 二次验证（TOTP）密钥密文，用平台加密主密钥信封加密并绑定租户和账号；NULL 表示没有密钥
	MfaEnabledAt            string // 二次验证开启时间；NULL 表示未开启（有密钥时为待确认的绑定）
	MfaLastUsedStep         string // 最近一次被接受的 TOTP 时间步，同一时间步及更早的动态码不能再用（防重放）
	MfaRecoveryCodes        string // 尚未使用的二次验证恢复码的带密钥哈希（JSON 数组），用过即删除，不保存明文
	PasswordChangedAt       string // 本地密码最近一次设置的时间（建号、改密、重置、找回时写入），密码有效天数从这里起算
	PasswordHistory         string // 之前用过的密码的 bcrypt 哈希（JSON 数组，新的在前），只保留历史密码检查需要的个数
	InboxClearedAt          string // 最近一次清空收件箱的时间：收件箱只显示消息时间（COALESCE(published_at, created_at)）晚于它的消息，清空不逐条改收件记录；只往后挪，NULL 表示没清空过；清空不计为修改账号
	RestoreRenamedFrom      string // 恢复租户备份时账号名和别的管理员撞上、被自动改名前的账号名；NULL 表示没有待处理的自动改名。管理员改了这个账号的账号名或在用户列表点「已处理」时清空
	RestoreRenamedAt        string // 恢复租户备份时自动改名的时间，和 restore_renamed_from 同时有值、同时清空
	PasswordChangeRequestId string // 管理员发起的下次登录改密要求编号，0 表示无要求
	MfaRequired             string // 此账号需要绑定二次验证，独立于租户策略
	EmailVerifiedAt         string // 本人验证当前邮箱的时间
	PhoneVerifiedAt         string // 本人验证当前手机的时间
}

// adminUserColumns holds the columns for the table admin_user.
var adminUserColumns = AdminUserColumns{
	Id:                      "id",
	TenantId:                "tenant_id",
	Username:                "username",
	Password:                "password",
	LocalLoginEnabled:       "local_login_enabled",
	IdentitySourceId:        "identity_source_id",
	RealName:                "real_name",
	AvatarAttachmentId:      "avatar_attachment_id",
	Email:                   "email",
	Phone:                   "phone",
	NotificationPreferences: "notification_preferences",
	Gender:                  "gender",
	DeptId:                  "dept_id",
	PostIds:                 "post_ids",
	ValidFrom:               "valid_from",
	ValidUntil:              "valid_until",
	Status:                  "status",
	Remark:                  "remark",
	CreatedBy:               "created_by",
	UpdatedBy:               "updated_by",
	DeletedBy:               "deleted_by",
	CreatedAt:               "created_at",
	UpdatedAt:               "updated_at",
	DeletedAt:               "deleted_at",
	MustChangePassword:      "must_change_password",
	LockedUntil:             "locked_until",
	LastLoginAt:             "last_login_at",
	DeleteBatchId:           "delete_batch_id",
	LoginFailureResetAt:     "login_failure_reset_at",
	LockScreenPreferences:   "lock_screen_preferences",
	Preferences:             "preferences",
	MfaSecret:               "mfa_secret",
	MfaEnabledAt:            "mfa_enabled_at",
	MfaLastUsedStep:         "mfa_last_used_step",
	MfaRecoveryCodes:        "mfa_recovery_codes",
	PasswordChangedAt:       "password_changed_at",
	PasswordHistory:         "password_history",
	InboxClearedAt:          "inbox_cleared_at",
	RestoreRenamedFrom:      "restore_renamed_from",
	RestoreRenamedAt:        "restore_renamed_at",
	PasswordChangeRequestId: "password_change_request_id",
	MfaRequired:             "mfa_required",
	EmailVerifiedAt:         "email_verified_at",
	PhoneVerifiedAt:         "phone_verified_at",
}

// NewAdminUserDao creates and returns a new DAO object for table data access.
func NewAdminUserDao(handlers ...gdb.ModelHandler) *AdminUserDao {
	return &AdminUserDao{
		group:    "default",
		table:    "admin_user",
		columns:  adminUserColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *AdminUserDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *AdminUserDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *AdminUserDao) Columns() AdminUserColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *AdminUserDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *AdminUserDao) Ctx(ctx context.Context) *gdb.Model {
	model := dao.DB().Model(dao.table)
	for _, handler := range dao.handlers {
		model = handler(model)
	}
	return model.Safe().Ctx(ctx)
}

// Transaction wraps the transaction logic using function f.
// It rolls back the transaction and returns the error if function f returns a non-nil error.
// It commits the transaction and returns nil if function f returns nil.
//
// Note: Do not commit or roll back the transaction in function f,
// as it is automatically handled by this function.
func (dao *AdminUserDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
