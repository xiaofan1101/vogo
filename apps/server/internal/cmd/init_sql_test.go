package cmd

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestInitSQLMatchesCurrentRuntimeSchema(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		raw, err := os.ReadFile("../../manifest/init/vogo.sql")
		t.AssertNil(err)

		sql := string(raw)
		required := []string{
			"CREATE TABLE public.tenant",
			"CREATE TABLE public.tenant_package",
			"CREATE TABLE public.tenant_schema_version",
			"CREATE TABLE public.tenant_subscription",
			"CREATE TABLE public.tenant_order",
			"CREATE TABLE public.tenant_payment",
			"CREATE TABLE public.tenant_refund",
			"CREATE TABLE public.tenant_payment_reconcile",
			"CREATE TABLE public.tenant_backup_record",
			"CREATE TABLE public.platform_audit_log",
			"CREATE TABLE public.cron_distributed_lock",
			"CREATE TABLE shared.admin_user",
			"CREATE TABLE shared.sys_log",
			"CREATE TABLE shared.sys_attachment_delete_queue",
			"CREATE TABLE shared.sys_cron_log",
			"CREATE TABLE shared.sys_app",
			"CREATE TABLE shared.tenant_member",
			"CREATE TABLE shared.tenant_member_level",
			"CREATE TABLE shared.cms_article",
			"CREATE TABLE shared.cms_block",
			"'admin'",
			"'tenant_expire_check'",
			"'attachment_delete_queue'",
			"'member:tenant-member:list'",
			"'cms:article:list'",
			"'ops:overview:list'",
		}
		for _, needle := range required {
			t.Assert(strings.Contains(sql, needle), true)
		}

		forbidden := []string{
			"'vben'",
			"CREATE TABLE shared.sys_oper_log",
			"API测试",
			"invoke_target', 'test'",
		}
		for _, needle := range forbidden {
			t.Assert(strings.Contains(sql, needle), false)
		}
	})
}
