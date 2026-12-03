package integration

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"vogo/internal/dbmigrate"
	sqlfiles "vogo/manifest/sql"
)

func embeddedMigrationSource(t *testing.T) dbmigrate.Source {
	t.Helper()
	source, err := dbmigrate.Load(sqlfiles.Files)
	if err != nil {
		t.Fatalf("load embedded SQL failed: %v", err)
	}
	return source
}

// migrationSourceWith 用程序内置的初始化 SQL 加上测试用的迁移文件组成迁移来源。
func migrationSourceWith(t *testing.T, migrations map[string]string) dbmigrate.Source {
	t.Helper()
	fsys := fstest.MapFS{"migrations/README.md": {Data: []byte("test")}}
	for _, name := range []string{"public.sql", "shared.sql"} {
		content, err := fs.ReadFile(sqlfiles.Files, name)
		if err != nil {
			t.Fatal(err)
		}
		fsys[name] = &fstest.MapFile{Data: content}
	}
	for name, content := range migrations {
		fsys["migrations/"+name] = &fstest.MapFile{Data: []byte(content)}
	}
	source, err := dbmigrate.Load(fsys)
	if err != nil {
		t.Fatalf("load test migrations failed: %v", err)
	}
	return source
}

func appliedVersions(t *testing.T, db queryRower) string {
	t.Helper()
	var versions string
	if err := db.QueryRow(`SELECT string_agg(version::text, ',' ORDER BY version) FROM public.vogo_schema_migration`).Scan(&versions); err != nil {
		t.Fatalf("read applied versions failed: %v", err)
	}
	return versions
}

type queryRower interface {
	QueryRow(query string, args ...any) *sql.Row
}

func tableExists(t *testing.T, db queryRower, table string) bool {
	t.Helper()
	var exists bool
	if err := db.QueryRow(`SELECT to_regclass($1) IS NOT NULL`, table).Scan(&exists); err != nil {
		t.Fatalf("check table %s failed: %v", table, err)
	}
	return exists
}

func TestPostgresMigrateInitializesEmptyDatabase(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	ctx := context.Background()
	source := embeddedMigrationSource(t)

	if got := appliedVersions(t, db); got != "0" {
		t.Fatalf("applied versions = %q; want only the init version 0", got)
	}
	var canSelect, canInsert bool
	err := db.QueryRow(`SELECT has_table_privilege('vogo_app', 'public.vogo_schema_migration', 'SELECT'),
	                           has_table_privilege('vogo_app', 'public.vogo_schema_migration', 'INSERT')`).Scan(&canSelect, &canInsert)
	if err != nil || !canSelect || canInsert {
		t.Fatalf("vogo_app privileges select=%v insert=%v err=%v; want read-only access for the startup check", canSelect, canInsert, err)
	}
	if err = dbmigrate.Verify(ctx, db, source); err != nil {
		t.Fatalf("Verify() after initialization error = %v", err)
	}

	var out bytes.Buffer
	runner := dbmigrate.Runner{DB: db, Source: source, Out: &out}
	if err = runner.Up(ctx, nil); err != nil || !strings.Contains(out.String(), "没有要执行的迁移") {
		t.Fatalf("second Up() = %v, output %q; want a no-op", err, out.String())
	}
	if err = runner.Baseline(ctx); err == nil || !strings.Contains(err.Error(), "不需要 baseline") {
		t.Fatalf("Baseline() on a migrated database error = %v; want a refusal", err)
	}
}

func TestPostgresMigrateAppliesPendingMigrationsInOrder(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	ctx := context.Background()
	source := migrationSourceWith(t, map[string]string{
		"00002_seed_probe.sql":   "INSERT INTO public.it_migrate_probe (id, note) VALUES (1, 'seeded');",
		"00001_create_probe.sql": "CREATE TABLE public.it_migrate_probe (id int PRIMARY KEY, note text NOT NULL);",
	})
	var out bytes.Buffer
	runner := dbmigrate.Runner{DB: db, Source: source, Out: &out}

	if err := runner.Up(ctx, nil); err != nil {
		t.Fatalf("Up() error = %v", err)
	}

	if got := appliedVersions(t, db); got != "0,1,2" {
		t.Fatalf("applied versions = %q; want 0,1,2", got)
	}
	var note string
	if err := db.QueryRow(`SELECT note FROM public.it_migrate_probe WHERE id = 1`).Scan(&note); err != nil || note != "seeded" {
		t.Fatalf("probe row = %q, %v; want the seed migration to run after the create migration", note, err)
	}
	if err := dbmigrate.Verify(ctx, db, source); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if err := dbmigrate.Verify(ctx, db, embeddedMigrationSource(t)); err == nil || !strings.Contains(err.Error(), "高于程序版本") {
		t.Fatalf("Verify() with an older program error = %v; want a refusal", err)
	}
	out.Reset()
	if err := runner.Status(ctx); err != nil || !strings.Contains(out.String(), "数据库版本：2") || !strings.Contains(out.String(), "待执行：无") {
		t.Fatalf("Status() = %v, output %q; want version 2 with nothing pending", err, out.String())
	}
}

func TestPostgresMigrateRollsBackAFailedMigration(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	ctx := context.Background()
	source := migrationSourceWith(t, map[string]string{
		"00001_create_ok.sql": "CREATE TABLE public.it_migrate_ok (id int);",
		"00002_broken.sql":    "CREATE TABLE public.it_migrate_broken (id int);\nSELECT missing_column FROM public.it_migrate_ok;",
	})
	runner := dbmigrate.Runner{DB: db, Source: source}

	err := runner.Up(ctx, nil)

	if err == nil || !strings.Contains(err.Error(), "00002_broken") || !strings.Contains(err.Error(), "第 2 行") {
		t.Fatalf("Up() error = %v; want the failing file and line", err)
	}
	if got := appliedVersions(t, db); got != "0,1" {
		t.Fatalf("applied versions = %q; want the failed migration unrecorded", got)
	}
	if !tableExists(t, db, "public.it_migrate_ok") || tableExists(t, db, "public.it_migrate_broken") {
		t.Fatal("the successful migration must stay and the failed one must be rolled back as a whole")
	}
	if err = dbmigrate.Verify(ctx, db, source); err == nil || !strings.Contains(err.Error(), "低于程序需要的") {
		t.Fatalf("Verify() error = %v; want the server to refuse a partially migrated database", err)
	}
}

func TestPostgresMigrateRefusesEditedMigration(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	ctx := context.Background()
	original := migrationSourceWith(t, map[string]string{"00001_create_edit.sql": "CREATE TABLE public.it_migrate_edit (id int);"})
	if err := (dbmigrate.Runner{DB: db, Source: original}).Up(ctx, nil); err != nil {
		t.Fatal(err)
	}
	edited := migrationSourceWith(t, map[string]string{"00001_create_edit.sql": "CREATE TABLE public.it_migrate_edit (id bigint);"})

	err := (dbmigrate.Runner{DB: db, Source: edited}).Up(ctx, nil)

	if err == nil || !strings.Contains(err.Error(), "内容被改过") {
		t.Fatalf("Up() error = %v; want an edited migration refused", err)
	}
}

func TestPostgresMigrateRequiresBaselineForUnrecordedDatabase(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	ctx := context.Background()
	execSQL(t, db, `DROP TABLE public.vogo_schema_migration`)
	source := migrationSourceWith(t, map[string]string{"00001_create_baseline.sql": "CREATE TABLE public.it_migrate_baseline (id int);"})
	runner := dbmigrate.Runner{DB: db, Source: source}

	if err := runner.Up(ctx, nil); !errors.Is(err, dbmigrate.ErrNotEmpty) {
		t.Fatalf("Up() error = %v; want ErrNotEmpty for tables without migration records", err)
	}
	if err := dbmigrate.Verify(ctx, db, source); !errors.Is(err, dbmigrate.ErrNoVersionTable) {
		t.Fatalf("Verify() error = %v; want ErrNoVersionTable", err)
	}
	if err := runner.Baseline(ctx); err != nil {
		t.Fatalf("Baseline() error = %v", err)
	}

	if got := appliedVersions(t, db); got != "0,1" {
		t.Fatalf("applied versions = %q; want init and every embedded migration recorded", got)
	}
	if tableExists(t, db, "public.it_migrate_baseline") {
		t.Fatal("Baseline() must record versions without executing migrations")
	}
}

func TestPostgresMigrateRefusesConcurrentRun(t *testing.T) {
	db := openIntegrationDB(t)
	resetAndMigrate(t, db)
	ctx := context.Background()
	holder, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if _, err = holder.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, dbmigrate.LockKey); err != nil {
		t.Fatal(err)
	}
	runner := dbmigrate.Runner{DB: db, Source: embeddedMigrationSource(t)}

	if err = runner.Up(ctx, nil); !errors.Is(err, dbmigrate.ErrLocked) {
		t.Fatalf("Up() while another migrate holds the lock error = %v; want ErrLocked", err)
	}
	if _, err = holder.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, dbmigrate.LockKey); err != nil {
		t.Fatal(err)
	}
	if err = runner.Up(ctx, nil); err != nil {
		t.Fatalf("Up() after the lock is released error = %v", err)
	}
	// advisory lock 在同一会话内可重入，必须换一个连接池（另一个会话）确认 Up 结束后锁已释放。
	other := openIntegrationDB(t)
	var acquired bool
	if err = other.QueryRow(`SELECT pg_try_advisory_lock($1)`, dbmigrate.LockKey).Scan(&acquired); err != nil || !acquired {
		t.Fatalf("another session acquired the migrate lock = %v, %v; want Up() to release it", acquired, err)
	}
	if _, err = other.Exec(`SELECT pg_advisory_unlock($1)`, dbmigrate.LockKey); err != nil {
		t.Fatal(err)
	}
}

// 空库初始化把配置的密码以 SCRAM 摘要写进角色，之后能用该密码登录。用临时角色验证，不改动实例共用的 vogo_app、vogo_ddl。
func TestPostgresMigrateSetsRolePasswordsAtInitialization(t *testing.T) {
	db := openIntegrationDB(t)
	dropSchemas(t, db)
	ctx := context.Background()
	probe := fmt.Sprintf("vogo_migrate_probe_%d", time.Now().UnixNano())
	execSQL(t, db, `CREATE ROLE `+probe+` LOGIN`)
	t.Cleanup(func() {
		_, _ = db.Exec(`DROP OWNED BY ` + probe)
		_, _ = db.Exec(`DROP ROLE IF EXISTS ` + probe)
	})
	password := fmt.Sprintf("probe-%x", time.Now().UnixNano())
	var out bytes.Buffer
	runner := dbmigrate.Runner{DB: db, Source: embeddedMigrationSource(t), Out: &out}

	if err := runner.Up(ctx, []dbmigrate.RolePassword{{Role: probe, Password: password}}); err != nil {
		t.Fatalf("Up() error = %v", err)
	}

	if !strings.Contains(out.String(), "注意：角色 "+probe+" 在初始化前已存在") {
		t.Fatalf("output %q; want a notice that an existing instance-wide role had its password changed", out.String())
	}
	var stored string
	if err := db.QueryRow(`SELECT rolpassword FROM pg_catalog.pg_authid WHERE rolname = $1`, probe).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored, "SCRAM-SHA-256$4096:") || strings.Contains(stored, password) {
		t.Fatal("the role password must be stored as the SCRAM verifier computed by the runner")
	}
	execSQL(t, db, `GRANT CONNECT ON DATABASE `+currentDatabase(t, db)+` TO `+probe)
	if err := loginAs(t, probe, password); err != nil {
		t.Fatalf("login with the configured password failed: %v", err)
	}
	if err := loginAs(t, probe, password+"-wrong"); err == nil {
		t.Fatal("login with a wrong password succeeded; the test database must use password authentication")
	}
}

// 初始化 SQL 中途失败时整体回滚，库保持为空，可以修正后重新执行。
func TestPostgresMigrateRollsBackAFailedInitialization(t *testing.T) {
	db := openIntegrationDB(t)
	dropSchemas(t, db)
	ctx := context.Background()
	public, err := fs.ReadFile(sqlfiles.Files, "public.sql")
	if err != nil {
		t.Fatal(err)
	}
	source, err := dbmigrate.Load(fstest.MapFS{
		"public.sql":           {Data: public},
		"shared.sql":           {Data: []byte("BEGIN;\nCREATE TABLE public.it_init_partial (id int);\nSELECT missing_column FROM public.it_init_partial;\nCOMMIT;\n")},
		"migrations/README.md": {Data: []byte("test")},
	})
	if err != nil {
		t.Fatal(err)
	}

	err = (dbmigrate.Runner{DB: db, Source: source}).Up(ctx, nil)

	if err == nil || !strings.Contains(err.Error(), "shared.sql") || !strings.Contains(err.Error(), "第 3 行") {
		t.Fatalf("Up() error = %v; want the failing init file and its line", err)
	}
	for _, table := range []string{"public.tenant", "public.it_init_partial", "public.vogo_schema_migration"} {
		if tableExists(t, db, table) {
			t.Fatalf("%s exists after a failed initialization; want the whole initialization rolled back", table)
		}
	}
}

func currentDatabase(t *testing.T, db queryRower) string {
	t.Helper()
	var name string
	if err := db.QueryRow(`SELECT quote_ident(current_database())`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

// loginAs 用测试 DSN 的地址以指定角色和密码新建连接；报错不包含 DSN。
func loginAs(t *testing.T, role, password string) error {
	t.Helper()
	parsed, err := url.Parse(strings.TrimSpace(os.Getenv(integrationDsnEnv)))
	if err != nil {
		t.Fatal("parse integration DSN failed")
	}
	parsed.User = url.UserPassword(role, password)
	conn, err := sql.Open("postgres", parsed.String())
	if err != nil {
		return err
	}
	defer conn.Close()
	var user string
	if err = conn.QueryRow(`SELECT current_user`).Scan(&user); err != nil {
		return err
	}
	if user != role {
		return fmt.Errorf("logged in as %s", user)
	}
	return nil
}
