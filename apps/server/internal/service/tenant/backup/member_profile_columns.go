package backup

// 从备份恢复会员资料（2026-12-15 维护人定）：会员资料被批量改错时，从一份备份把会员的资料列改回备份里的值。恢复回原租户不回滚
// 会员数据，这是单独的补充。tenant_member 的每一列都要在下面两个清单之一（member_profile_columns_test.go 检查），以后加列
// 不归类就失败。

// memberProfileColumns 是会改回的资料列，按处理顺序：账号名、联系手机号、邮箱、昵称、姓名、性别、生日、等级、分组、头像、状态、备注。
var memberProfileColumns = []string{
	"username", "phone", "email", "nickname", "real_name", "gender", "birthday",
	"level_id", "group_id", "avatar_attachment_id", "status", "remark",
}

// memberKeptColumns 是不从备份改回的列和理由：编号、登录凭据和登录方式、两步验证、积分余额（和流水对应）、注册和同意记录、
// 创建删除和清除状态都不动。
var memberKeptColumns = map[string]string{
	"id":                         "编号",
	"tenant_id":                  "租户号",
	"user_id":                    "会员号，对外的稳定标识",
	"password":                   "登录凭据",
	"password_history":           "登录凭据",
	"local_login_enabled":        "登录方式",
	"login_failure_reset_at":     "登录安全",
	"last_login_at":              "登录记录",
	"mfa_secret":                 "两步验证",
	"mfa_required":               "账号安全状态",
	"locked_until":               "账号安全状态",
	"valid_from":                 "账号安全状态",
	"valid_until":                "账号安全状态",
	"must_change_password":       "账号安全状态",
	"password_change_request_id": "账号安全状态",
	"password_changed_at":        "账号安全状态",
	"mfa_enabled_at":             "两步验证",
	"mfa_last_used_step":         "两步验证",
	"mfa_recovery_codes":         "两步验证",
	"email_verified_at":          "邮箱验证：不从备份改回，邮箱改回成别的地址时清空，原来的验证不代表新地址",
	"points":                     "积分，和积分流水对应",
	"balance":                    "余额，和资金流水对应",
	"register_at":                "注册记录",
	"register_ip":                "注册记录",
	"terms_version":              "同意记录",
	"privacy_version":            "同意记录",
	"legal_accepted_at":          "同意记录",
	"created_by":                 "创建记录",
	"created_at":                 "创建记录",
	"updated_by":                 "改回资料时写成发起人",
	"updated_at":                 "改回资料时写成当前时间",
	"deleted_by":                 "删除状态",
	"deleted_at":                 "删除状态",
	"released_at":                "删除满 30 天释放账号名和登录方式的状态",
	"anonymized_at":              "清除个人数据的状态",
}

// memberProfileReferences 是资料里引用别的记录的列和被引用的表：改回前确认那条记录现在还在、没有删除。
var memberProfileReferences = map[string]string{
	"level_id":             "tenant_member_level",
	"group_id":             "tenant_member_group",
	"avatar_attachment_id": "sys_attachment",
}

// 从备份恢复会员资料时跳过的原因（编码，按查看人的语言显示）。整个会员跳过时列为空。
const (
	memberRestoreSkipNotInBackup = "backup.member_restore_not_in_backup"
	memberRestoreSkipMissing     = "backup.member_restore_member_missing"
	memberRestoreSkipAnonymized  = "backup.member_restore_member_anonymized"
	memberRestoreSkipDeleted     = "backup.member_restore_member_deleted"
	memberRestoreSkipValueTaken  = "backup.member_restore_value_taken"
	memberRestoreSkipPhoneLogin  = "backup.member_restore_phone_is_login"
	memberRestoreSkipReference   = "backup.member_restore_reference_missing"
)
