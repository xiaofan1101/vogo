package service

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/security/safelog"
)

func TestCronMutationsDoNotDiscardSchedulerErrors(t *testing.T) {
	source, err := os.ReadFile("cron.go")
	if err != nil {
		t.Fatalf("read cron.go: %v", err)
	}
	content := string(source)
	if strings.Contains(content, "_ = CronEngine().AddTask") {
		t.Fatal("cron mutations must propagate scheduler registration errors")
	}
	if !strings.Contains(content, "CronEngine().ValidateTask") {
		t.Fatal("enabled cron tasks must be validated before database mutation")
	}
}

func TestCronManualRunClosesLookupTransactionBeforeTaskExecution(t *testing.T) {
	cronSource, err := os.ReadFile("cron.go")
	if err != nil {
		t.Fatalf("read cron.go: %v", err)
	}
	runNow := serviceMethodBody(t, string(cronSource), "RunNow")
	if !strings.Contains(runNow, "loadCronTaskForRun") || strings.Contains(runNow, "dao.SysCron.Ctx") {
		t.Fatal("Cron.RunNow must load task metadata in a bounded helper before executing the task")
	}
	loader := serviceMethodBody(t, string(cronSource), "loadCronTaskForRun")
	for _, expected := range []string{"WithTenantContext", ".TX(tx)"} {
		if !strings.Contains(loader, expected) {
			t.Fatalf("cron task loader is missing %s", expected)
		}
	}

	statusSource, err := os.ReadFile("system_status.go")
	if err != nil {
		t.Fatalf("read system_status.go: %v", err)
	}
	retry := serviceMethodBody(t, string(statusSource), "RetryCronLog")
	if !strings.Contains(retry, "loadCronLogForRetry") || strings.Contains(retry, "CronLogDetail") {
		t.Fatal("cron retry must close its lookup transaction before executing the task")
	}
	loader = serviceMethodBody(t, string(statusSource), "loadCronLogForRetry")
	for _, expected := range []string{"WithTenantContext", ".TX(tx)"} {
		if !strings.Contains(loader, expected) {
			t.Fatalf("cron retry loader is missing %s", expected)
		}
	}
}

func TestValidateCronTaskRejectsInvalidScheduleAndUnknownHandler(t *testing.T) {
	engine := &sCronEngine{registry: make(map[string]CronFunc), running: make(map[string]string)}
	engine.Register("known", func(context.Context, gdb.TX) error { return nil })
	if err := engine.ValidateTask(context.Background(), "known", "not-a-cron"); err == nil {
		t.Fatal("invalid cron expression was accepted")
	}
	if err := engine.ValidateTask(context.Background(), "unknown", "0 * * * * *"); err == nil {
		t.Fatal("unregistered handler was accepted")
	}
}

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
		t.Assert(isGlobalCronFunc("customTenantJob"), false)
	})
}

func TestValidateCronInvocationScopeBlocksTenantFromPlatformHandlers(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.AssertNil(validateCronInvocationScope("default", "cleanExpiredLogs"))
		t.AssertNil(validateCronInvocationScope("tenant_a", "customTenantJob"))
		t.AssertNE(validateCronInvocationScope("tenant_a", "cleanExpiredLogs"), nil)
		t.AssertNE(validateCronInvocationScope("tenant_a", "tenant_expire_check"), nil)
	})
}

func TestCronScopeValidationCoversRegistrationAndExecutionBoundaries(t *testing.T) {
	source, err := os.ReadFile("cron_engine.go")
	if err != nil {
		t.Fatal(err)
	}
	content := string(source)
	for _, method := range []string{"addTaskInternal", "RunInvokeTarget", "RunTaskNow"} {
		body := serviceMethodBody(t, content, method)
		if !strings.Contains(body, "validateCronInvocationScope") {
			t.Fatalf("%s must enforce the platform-handler tenant boundary", method)
		}
	}
}

func TestCronFailurePersistenceUsesRedactedDiagnostic(t *testing.T) {
	source, err := os.ReadFile("cron_engine.go")
	if err != nil {
		t.Fatal(err)
	}
	body := serviceMethodBody(t, string(source), "executeRegisteredTask")
	if !strings.Contains(body, "errText = safelog.DiagnosticError(runErr)") {
		t.Fatal("cron logs exposed to the UI must persist a redacted diagnostic")
	}
	if strings.Contains(body, "errText = runErr.Error()") {
		t.Fatal("cron logs must not persist the raw error text")
	}
}

func TestCronPanicDiagnosticsAreRedactedBeforeLogging(t *testing.T) {
	source, err := os.ReadFile("cron_engine.go")
	if err != nil {
		t.Fatal(err)
	}
	body := serviceMethodBody(t, string(source), "executeRegisteredTask")
	if !strings.Contains(body, `panic error=%s", name, safelog.DiagnosticError(runErr)`) {
		t.Fatal("cron panic logs must use the same redacted diagnostic as persisted failures")
	}
	if strings.Contains(body, `panic: %v", name, r`) {
		t.Fatal("cron panic logs must not interpolate the raw recovered value")
	}

	const secret = "cron-panic-secret"
	diagnostic := safelog.DiagnosticError(fmt.Errorf("panic: password=%s", secret))
	if strings.Contains(diagnostic, secret) || !strings.Contains(diagnostic, "[REDACTED]") {
		t.Fatalf("cron panic diagnostic was not redacted: %s", diagnostic)
	}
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
