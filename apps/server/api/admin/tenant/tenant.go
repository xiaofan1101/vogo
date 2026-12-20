package tenant

// TenantQuotaParam 配额参数
type TenantQuotaParam struct {
	Key   string `json:"key" v:"max-length:50#tenant.quota_key_too_long"`
	Value *int64 `json:"value"` // nil 表示删除覆盖，使用套餐默认值
}
