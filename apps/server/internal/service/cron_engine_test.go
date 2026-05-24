package service

import (
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestCronTaskKeyUsesTenantScope(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(cronTaskKey("tenant_a", 10), "tenant_a:10")
		t.Assert(cronTaskKey("", 10), "default:10")
	})
}

func TestIsGlobalCronFunc(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(isGlobalCronFunc("cleanExpiredLogs"), true)
		t.Assert(isGlobalCronFunc("tenant_expire_check"), true)
		t.Assert(isGlobalCronFunc("strategy_event_queue"), true)
		t.Assert(isGlobalCronFunc("data_integration_source_poll"), true)
		t.Assert(isGlobalCronFunc("customTenantJob"), false)
	})
}

func TestBuiltInCronFuncsIncludeStrategyEngineTasks(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		funcs := builtInCronFuncs()

		t.AssertNE(funcs["strategy_event_queue"], nil)
		t.AssertNE(funcs["data_integration_source_poll"], nil)
	})
}

func TestCronRuleStatusText(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(cronRuleStatusText(1), "success")
		t.Assert(cronRuleStatusText(2), "failed")
		t.Assert(cronRuleStatusText(0), "unknown")
	})
}

func TestCronLockKey(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(cronLockKey("tenant_a", "cleanExpiredLogs"), "tenant_a:cleanExpiredLogs")
		t.Assert(cronLockKey("", "cleanExpiredLogs"), "default:cleanExpiredLogs")
	})
}

func TestCronLockAcquireSQLUsesExecCompatibleUpsert(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		sql := cronLockAcquireSQL()

		t.Assert(strings.Contains(sql, "INSERT INTO public.cron_distributed_lock"), true)
		t.Assert(strings.Contains(sql, "ON CONFLICT (lock_key)"), true)
		t.Assert(strings.Contains(sql, "RETURNING"), false)
		t.Assert(strings.Contains(sql, "LIMIT"), false)
	})
}
