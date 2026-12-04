package backup

// clearRestoredAccountMfa 恢复成另一个租户时清空后台账号和会员的二次验证：密钥密文和恢复码哈希绑定原租户和原账号 ID，
// 换了租户和 ID 后无法再解密或核对。账号恢复后按普通账号登录，后台租户要求二次验证时会被要求重新绑定，会员可以自己重新开启。
// 同租户恢复不改 ID，不经过这里，二次验证照常可用。
func clearRestoredAccountMfa(row map[string]interface{}) {
	row["mfa_secret"] = nil
	row["mfa_enabled_at"] = nil
	row["mfa_last_used_step"] = 0
	row["mfa_recovery_codes"] = []interface{}{}
}
