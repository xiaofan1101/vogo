// ==========================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// ==========================================================================

package internal

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
)

// TenantMemberDao is the data access object for the table tenant_member.
type TenantMemberDao struct {
	table    string              // table is the underlying table name of the DAO.
	group    string              // group is the database configuration group name of the current DAO.
	columns  TenantMemberColumns // columns contains all the column names of Table for convenient usage.
	handlers []gdb.ModelHandler  // handlers for customized model modification.
}

// TenantMemberColumns defines and stores column names for the table tenant_member.
type TenantMemberColumns struct {
	Id                      string //
	TenantId                string //
	UserId                  string // 租户内唯一且不可复用的业务用户ID
	Username                string //
	Phone                   string //
	Email                   string //
	Password                string //
	Nickname                string //
	RealName                string // 会员真实姓名
	Gender                  string //
	Birthday                string // 会员出生日期
	LevelId                 string //
	GroupId                 string //
	Points                  string //
	Balance                 string //
	Status                  string //
	RegisterAt              string //
	RegisterIp              string //
	LastLoginAt             string //
	Remark                  string //
	CreatedBy               string //
	UpdatedBy               string //
	DeletedBy               string //
	CreatedAt               string //
	UpdatedAt               string //
	DeletedAt               string //
	AvatarAttachmentId      string // 会员头像附件ID
	LocalLoginEnabled       string // 仅允许已设置本地密码的会员通过密码登录；第三方与短信新会员默认关闭
	TermsVersion            string // 注册时同意的用户协议版本（协议内容的最后修改时间）；后台创建的会员为空
	PrivacyVersion          string // 注册时同意的隐私政策版本（政策内容的最后修改时间）；后台创建的会员为空
	LegalAcceptedAt         string // 注册时同意用户协议和隐私政策的时间；后台创建的会员为空
	EmailVerifiedAt         string // 会员在会员中心用邮箱验证码验证当前邮箱的时间；为空表示未验证，后台或导入修改邮箱时清空
	AnonymizedAt            string // 删除满保留年数后清除个人数据的时间；为空表示资料完整，本人注销的会员可以用原登录方式恢复
	LoginFailureResetAt     string // 登录失败计数重置点，由找回密码和管理员重置密码写入；之前各 IP 的密码登录失败不再计入，为空表示从未重置
	PasswordHistory         string // 之前用过的密码的 bcrypt 哈希（JSON 数组，新的在前），只保留历史密码检查需要的个数
	MfaSecret               string // 二次验证（TOTP）密钥密文，用平台加密主密钥信封加密并绑定租户和会员；NULL 表示没有密钥
	MfaEnabledAt            string // 二次验证开启时间；NULL 表示未开启（有密钥时为待确认的绑定）
	MfaLastUsedStep         string // 最近一次被接受的 TOTP 时间步，同一时间步及更早的动态码不能再用（防重放）
	MfaRecoveryCodes        string // 尚未使用的二次验证恢复码的带密钥哈希（JSON 数组），用过即删除，不保存明文
	MfaRequired             string // 此账号需要绑定二次验证，独立于租户策略
	LockedUntil             string // 手动锁定截止时间
	ValidFrom               string // 账号生效时间
	ValidUntil              string // 账号失效时间
	MustChangePassword      string // 管理员设置的密码需要本人修改
	PasswordChangeRequestId string // 下次登录改密要求编号，0 表示无要求
	PasswordChangedAt       string // 本地密码最后设置时间
	ReleasedAt              string // 删除满 30 天后释放账号名、联系电话和登录方式的时间（每日任务写入）；释放后这几项不再占用，可以给新会员用，记录里仍保留原值，本人登录不能再恢复，回收站恢复时原值没被别人占用才能恢复。为空表示未删除或还在 30 天冷静期内
}

// tenantMemberColumns holds the columns for the table tenant_member.
var tenantMemberColumns = TenantMemberColumns{
	Id:                      "id",
	TenantId:                "tenant_id",
	UserId:                  "user_id",
	Username:                "username",
	Phone:                   "phone",
	Email:                   "email",
	Password:                "password",
	Nickname:                "nickname",
	RealName:                "real_name",
	Gender:                  "gender",
	Birthday:                "birthday",
	LevelId:                 "level_id",
	GroupId:                 "group_id",
	Points:                  "points",
	Balance:                 "balance",
	Status:                  "status",
	RegisterAt:              "register_at",
	RegisterIp:              "register_ip",
	LastLoginAt:             "last_login_at",
	Remark:                  "remark",
	CreatedBy:               "created_by",
	UpdatedBy:               "updated_by",
	DeletedBy:               "deleted_by",
	CreatedAt:               "created_at",
	UpdatedAt:               "updated_at",
	DeletedAt:               "deleted_at",
	AvatarAttachmentId:      "avatar_attachment_id",
	LocalLoginEnabled:       "local_login_enabled",
	TermsVersion:            "terms_version",
	PrivacyVersion:          "privacy_version",
	LegalAcceptedAt:         "legal_accepted_at",
	EmailVerifiedAt:         "email_verified_at",
	AnonymizedAt:            "anonymized_at",
	LoginFailureResetAt:     "login_failure_reset_at",
	PasswordHistory:         "password_history",
	MfaSecret:               "mfa_secret",
	MfaEnabledAt:            "mfa_enabled_at",
	MfaLastUsedStep:         "mfa_last_used_step",
	MfaRecoveryCodes:        "mfa_recovery_codes",
	MfaRequired:             "mfa_required",
	LockedUntil:             "locked_until",
	ValidFrom:               "valid_from",
	ValidUntil:              "valid_until",
	MustChangePassword:      "must_change_password",
	PasswordChangeRequestId: "password_change_request_id",
	PasswordChangedAt:       "password_changed_at",
	ReleasedAt:              "released_at",
}

// NewTenantMemberDao creates and returns a new DAO object for table data access.
func NewTenantMemberDao(handlers ...gdb.ModelHandler) *TenantMemberDao {
	return &TenantMemberDao{
		group:    "default",
		table:    "tenant_member",
		columns:  tenantMemberColumns,
		handlers: handlers,
	}
}

// DB retrieves and returns the underlying raw database management object of the current DAO.
func (dao *TenantMemberDao) DB() gdb.DB {
	return g.DB(dao.group)
}

// Table returns the table name of the current DAO.
func (dao *TenantMemberDao) Table() string {
	return dao.table
}

// Columns returns all column names of the current DAO.
func (dao *TenantMemberDao) Columns() TenantMemberColumns {
	return dao.columns
}

// Group returns the database configuration group name of the current DAO.
func (dao *TenantMemberDao) Group() string {
	return dao.group
}

// Ctx creates and returns a Model for the current DAO. It automatically sets the context for the current operation.
func (dao *TenantMemberDao) Ctx(ctx context.Context) *gdb.Model {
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
func (dao *TenantMemberDao) Transaction(ctx context.Context, f func(ctx context.Context, tx gdb.TX) error) (err error) {
	return dao.Ctx(ctx).Transaction(ctx, f)
}
