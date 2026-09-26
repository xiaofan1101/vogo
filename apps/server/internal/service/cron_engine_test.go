package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"vogo/internal/security/safelog"
)

func TestValidateCronTaskRejectsInvalidScheduleAndUnknownHandler(t *testing.T) {
	engine := &sCronEngine{registry: make(map[string]CronFunc)}
	engine.Register("known", func(context.Context) error { return nil })
	if err := engine.ValidateTask(context.Background(), "known", "not-a-cron"); err == nil {
		t.Fatal("invalid cron expression was accepted")
	}
	if err := engine.ValidateTask(context.Background(), "unknown", "0 * * * * *"); err == nil {
		t.Fatal("unregistered handler was accepted")
	}
	if err := engine.ValidateTask(context.Background(), "known", "0 * * * * *"); err != nil {
		t.Fatal(err)
	}
}

func TestValidateCronInvocationScopeBlocksTenantFromPlatformHandlers(t *testing.T) {
	if err := validateCronInvocationScope("default", "cleanExpiredLogs"); err != nil {
		t.Fatal(err)
	}
	if err := validateCronInvocationScope("tenant_a", "customTenantJob"); err != nil {
		t.Fatal(err)
	}
	for name := range builtInCronFuncs() {
		if !isGlobalCronFunc(name) {
			t.Fatalf("built-in scope missing: %s", name)
		}
		if err := validateCronInvocationScope("tenant_a", name); err == nil {
			t.Fatalf("tenant can execute platform handler: %s", name)
		}
	}
}

func TestCronHandlerPanicBecomesRedactableError(t *testing.T) {
	const secret = "cron-panic-secret"
	err := runCronHandlerWithLease(context.Background(), func(context.Context) error {
		panic(fmt.Sprintf("password=%s", secret))
	}, time.Hour, func(context.Context) error { return nil })
	if err == nil {
		t.Fatal("handler panic was discarded")
	}
	diagnostic := safelog.DiagnosticError(err)
	if strings.Contains(diagnostic, secret) || !strings.Contains(diagnostic, "[REDACTED]") {
		t.Fatalf("panic secret exposed: %s", diagnostic)
	}
}
