package service

import (
	"os"
	"strings"
	"testing"
)

// TestTenantServiceSwitchedCrudUsesGoFrameOrm 锁定将 tenant.go 中标准 CRUD
// 从 Raw SQL 切换到 GoFrame dao/do 的成果，防止后续被改回手写 SQL。
//
// 说明：tenant.go 仅保留动态 schema/白名单列统计、公开配置 jsonb 查询和建表 DDL。
// 精确的 Raw SQL 函数边界由 tenant_raw_sql_contract_test.go 锁定；本测试保留
// 已迁移 CRUD 的关键 dao/do 结构断言。
func TestTenantServiceSwitchedCrudUsesGoFrameOrm(t *testing.T) {
	content, err := os.ReadFile("tenant.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(content)

	// 切换后应出现的 dao/do 用法。
	required := []string{
		"dbmodel.Public(ctx, dao.TenantPackage)",       // getQuotas 套餐默认值
		"dbmodel.Public(ctx, dao.TenantQuota)",         // getQuotas 覆盖值 / getEffectiveQuotaLimit / QuotaEdit
		"dao.AdminNotice.Ctx(ctx)",                     // NotifyQuotaThreshold 去重计数 + 通知写入
		"dbmodel.Public(ctx, dao.Tenant)",              // Edit 存在性计数 / SetStatus
		"dbmodel.Public(ctx, dao.TenantRenewalRecord)", // RenewRecords 计数
		"do.TenantPackage{",
		"do.TenantQuota{",
		"do.AdminNotice{",
		"do.Tenant{",
		"do.TenantRenewalRecord{",
	}
	for _, want := range required {
		if !strings.Contains(source, want) {
			t.Errorf("tenant.go 缺少 %q：对应标准 CRUD 应已切换到 GoFrame dao/do", want)
		}
	}

	// 切换后应消失的旧 Raw SQL 片段，每条对应一处已切换的操作。
	// 这些片段为被切换操作独有，不会与仍保留的合理 Raw SQL 冲突。
	removed := []string{
		"SELECT max_users, max_storage FROM public.tenant_package", // getQuotas 套餐默认值
		"SELECT quota_key, quota_value FROM public.tenant_quota",   // getQuotas 覆盖值
		"SELECT quota_value FROM public.tenant_quota WHERE",        // getEffectiveQuotaLimit 覆盖值
		"SELECT COUNT(*) FROM admin_notice",                        // NotifyQuotaThreshold 去重计数
		"INSERT INTO admin_notice",                                 // NotifyQuotaThreshold 通知写入
		"SELECT COUNT(*) FROM public.tenant WHERE id",              // Edit 存在性判断
		"UPDATE public.tenant SET status=",                         // SetStatus
		"SELECT COUNT(*) FROM public.tenant_renewal_record",        // RenewRecords 计数
		"UPDATE public.tenant_quota SET quota_value",               // QuotaEdit 更新覆盖
		"INSERT INTO public.tenant_quota",                          // QuotaEdit 新增覆盖
	}
	for _, bad := range removed {
		if strings.Contains(source, bad) {
			t.Errorf("tenant.go 仍包含旧 Raw SQL %q：该操作应已切换到 GoFrame dao/do", bad)
		}
	}
}
