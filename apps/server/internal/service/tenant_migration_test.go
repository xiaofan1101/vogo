package service

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestTenantInitialSchemaVersionUsesInitSnapshot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		t.Assert(tenantInitialSchemaVersion, "init")
	})
}

func TestJobCenterSchemaUpgradeResourceCoversCurrentTables(t *testing.T) {
	publicInit := readMigrationContractFile(t, "../../manifest/sql/public.sql")
	sharedInit := readMigrationContractFile(t, "../../manifest/sql/shared.sql")
	for _, table := range tenantJobCenterTables {
		createClause := fmt.Sprintf("CREATE TABLE IF NOT EXISTS {{SHARED_SCHEMA}}.%s", table)
		if !strings.Contains(jobCenterSchemaUpgradeSQL, createClause) {
			t.Fatalf("upgrade resource missing %s", createClause)
		}
		if !strings.Contains(jobCenterSchemaUpgradeSQL, "chk_"+table) {
			t.Fatalf("upgrade resource missing CHECK constraints for %s", table)
		}
		assertMigrationTableContractMatches(t, sharedInit, "shared", table, "{{SHARED_SCHEMA}}")
	}
	for _, table := range []string{"job_agent_identity_locator", "job_trigger_identity_locator"} {
		createClause := fmt.Sprintf("CREATE TABLE IF NOT EXISTS {{PUBLIC_SCHEMA}}.%s", table)
		if !strings.Contains(jobCenterSchemaUpgradeSQL, createClause) {
			t.Fatalf("upgrade resource missing %s", createClause)
		}
		if !strings.Contains(jobCenterSchemaUpgradeSQL, "chk_"+table+"_status") {
			t.Fatalf("upgrade resource missing status CHECK for %s", table)
		}
		assertMigrationTableContractMatches(t, publicInit, "public", table, "{{PUBLIC_SCHEMA}}")
	}
	for _, required := range []string{
		"trusted_execution boolean DEFAULT false NOT NULL",
		"capabilities jsonb DEFAULT '[]'::jsonb NOT NULL",
		"chk_job_agent_status CHECK (status IN ('pending', 'online', 'offline', 'draining', 'disabled', 'revoked'))",
		"uk_job_alert_event_dedupe",
	} {
		if !strings.Contains(jobCenterSchemaUpgradeSQL, required) {
			t.Fatalf("upgrade resource missing critical contract %q", required)
		}
	}
}

func TestAlertEventDedupeMigrationOnlyTouchesLegacyRows(t *testing.T) {
	for _, expected := range []string{
		"DROP INDEX IF EXISTS {{SHARED_SCHEMA}}.uk_job_alert_event_dedupe",
		"NOT (payload ? 'receiverFingerprint')",
		"uk_job_alert_event_dedupe_v2",
	} {
		if !strings.Contains(jobCenterSchemaUpgradeSQL, expected) {
			t.Fatalf("idempotent alert-event migration missing %q", expected)
		}
	}
}

func TestJobCenterMenuDefinitionsAreUniqueAndComplete(t *testing.T) {
	sharedInit := readMigrationContractFile(t, "../../manifest/sql/shared.sql")
	if len(jobCenterMenus) != 28 {
		t.Fatalf("job center and agent manager menu count = %d, want 28", len(jobCenterMenus))
	}
	ids := make(map[int64]struct{}, len(jobCenterMenus))
	names := make(map[string]struct{}, len(jobCenterMenus))
	permissions := make(map[string]struct{}, len(jobCenterMenus))
	for _, menu := range jobCenterMenus {
		if _, exists := ids[menu.Id]; exists {
			t.Fatalf("duplicate menu id %d", menu.Id)
		}
		ids[menu.Id] = struct{}{}
		if _, exists := names[menu.Name]; exists {
			t.Fatalf("duplicate menu name %s", menu.Name)
		}
		names[menu.Name] = struct{}{}
		if menu.AuthCode != "" {
			if _, exists := permissions[menu.AuthCode]; exists {
				t.Fatalf("duplicate permission %s", menu.AuthCode)
			}
			permissions[menu.AuthCode] = struct{}{}
		}
		seedPattern := regexp.MustCompile(fmt.Sprintf(
			`\(%d,\s*'default',\s*%d,\s*%d,\s*'%s',\s*'%s',\s*'[^']*',\s*'%s',\s*'%s'.*?'%s'`,
			menu.Id, menu.Pid, menu.Level, regexp.QuoteMeta(menu.TreePath), regexp.QuoteMeta(menu.Name),
			regexp.QuoteMeta(menu.Path), regexp.QuoteMeta(menu.Component), regexp.QuoteMeta(menu.AuthCode),
		))
		if !seedPattern.MatchString(sharedInit) {
			t.Fatalf("menu %s (%d) differs from shared init seed", menu.Name, menu.Id)
		}
	}
	for _, required := range []string{
		"agent-manager:connection:list",
		"job-center:job:script",
		"job-center:agent:delete",
		"job-center:execution:cancel",
		"job-center:alert:manage",
	} {
		if _, exists := permissions[required]; !exists {
			t.Fatalf("missing required permission %s", required)
		}
	}
}

func assertMigrationTableContractMatches(
	t *testing.T,
	initSQL, initSchema, table, migrationSchema string,
) {
	t.Helper()
	initBlock := extractCreateTableContract(t, initSQL, initSchema, table)
	migrationBlock := extractCreateTableContract(t, jobCenterSchemaUpgradeSQL, migrationSchema, table)
	initBlock = strings.Replace(initBlock, initSchema+".", "schema.", 1)
	migrationBlock = strings.Replace(migrationBlock, migrationSchema+".", "schema.", 1)
	migrationBlock = strings.Replace(migrationBlock, "CREATE TABLE IF NOT EXISTS ", "CREATE TABLE ", 1)
	if normalizeSQLContract(initBlock) != normalizeSQLContract(migrationBlock) {
		t.Fatalf("migration contract for %s differs from current init SQL", table)
	}

	initIndexes := extractIndexContracts(initSQL, initSchema, table)
	migrationIndexes := extractIndexContracts(jobCenterSchemaUpgradeSQL, migrationSchema, table)
	if strings.Join(initIndexes, "\n") != strings.Join(migrationIndexes, "\n") {
		t.Fatalf("migration indexes for %s differ from current init SQL\ninit=%v\nmigration=%v", table, initIndexes, migrationIndexes)
	}
}

func extractCreateTableContract(t *testing.T, source, schema, table string) string {
	t.Helper()
	prefixes := []string{
		"CREATE TABLE " + schema + "." + table + " (",
		"CREATE TABLE IF NOT EXISTS " + schema + "." + table + " (",
	}
	start := -1
	for _, prefix := range prefixes {
		if start = strings.Index(source, prefix); start >= 0 {
			break
		}
	}
	if start < 0 {
		t.Fatalf("missing CREATE TABLE contract for %s.%s", schema, table)
	}
	end := strings.Index(source[start:], "\n);")
	if end < 0 {
		t.Fatalf("unterminated CREATE TABLE contract for %s.%s", schema, table)
	}
	return source[start : start+end+3]
}

func extractIndexContracts(source, schema, table string) []string {
	lines := strings.Split(source, "\n")
	contracts := make([]string, 0)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if (!strings.HasPrefix(line, "CREATE INDEX ") && !strings.HasPrefix(line, "CREATE UNIQUE INDEX ")) ||
			!strings.Contains(line, " ON "+schema+"."+table+" ") {
			continue
		}
		line = strings.Replace(line, "CREATE UNIQUE INDEX IF NOT EXISTS ", "CREATE UNIQUE INDEX ", 1)
		line = strings.Replace(line, "CREATE INDEX IF NOT EXISTS ", "CREATE INDEX ", 1)
		line = strings.Replace(line, " ON "+schema+".", " ON schema.", 1)
		contracts = append(contracts, normalizeSQLContract(line))
	}
	return contracts
}

func normalizeSQLContract(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func readMigrationContractFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
