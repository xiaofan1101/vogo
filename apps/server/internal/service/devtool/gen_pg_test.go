package devtool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/service/devtool/generator"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

const (
	// fakeGfWaitTimeout 是等生成走到 gf gen dao 的最长时间。
	fakeGfWaitTimeout = 10 * time.Second
	// probeGenOptions 是能通过校验的生成选项，autoOps 里开着 runDao，生成前要执行 gf gen dao。
	probeGenOptions = `{"tree":{"titleColumn":"","pidColumn":""},"autoOps":["runDao"],` +
		`"menu":{"pid":"0","icon":"","name":""},"presetStep":{"formGridCols":2}}`
)

// fakeGfScript 是代替 gf 命令的脚本：启动后创建 $VOGO_FAKE_GF_STARTED，等 $VOGO_FAKE_GF_RELEASE 出现（最多约 20 秒）再退出。
const fakeGfScript = `#!/bin/sh
touch "$VOGO_FAKE_GF_STARTED"
i=0
while [ ! -f "$VOGO_FAKE_GF_RELEASE" ] && [ $i -lt 400 ]; do
	sleep 0.05
	i=$((i+1))
done
`

// genProbe 是一份已提交的生成配置：指向一张临时建的表，这张表没有 DAO 文件，所以执行生成会在 gf gen dao 之后、
// 写任何文件之前以「缺少 DAO」结束，不会往仓库里写生成的代码。
type genProbe struct {
	tenant string
	ctx    context.Context
	id     int64
	table  string
}

func newGenProbe(t *testing.T) genProbe {
	t.Helper()
	probe := genProbe{tenant: pgtest.NewTenant(t), table: fmt.Sprintf("genprobe_item_%d", snowflake.GenID())}
	probe.ctx = bizctx.WithValues(context.Background(), bizctx.Values{TenantID: probe.tenant, UserID: snowflake.GenID()})
	t.Cleanup(func() {
		for _, query := range []string{
			"DELETE FROM shared.admin_menu WHERE tenant_id='" + probe.tenant + "'",
			"DELETE FROM shared.gen_codes WHERE tenant_id='" + probe.tenant + "'",
		} {
			if _, err := g.DB().Exec(context.Background(), query); err != nil {
				t.Errorf("cleanup generator probe: %v", err)
			}
		}
	})
	createStandardTenantTable(t, probe.table)
	err := tenancy.Service().WithTenantContext(probe.ctx, probe.tenant, func(ctx context.Context, _ gdb.TX) error {
		output, err := New().Create(ctx, model.GenCodesCreateInput{GenType: consts.GenTypeCrud, TableName: probe.table, TableComment: "生成探针",
			ModuleName: "genprobe", BusinessName: "genprobe", SchemaName: "shared", Options: probeGenOptions})
		if err == nil {
			probe.id = output.Id
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return probe
}

func TestSaveChecksActualColumnsBeforePersistingPostgres(t *testing.T) {
	probe := newGenProbe(t)
	err := tenancy.Service().WithTenantContext(probe.ctx, probe.tenant, func(ctx context.Context, _ gdb.TX) error {
		in := model.GenCodesUpdateInput{Id: probe.id, GenCodesCreateInput: model.GenCodesCreateInput{GenType: consts.GenTypeCrud, TableName: probe.table, SchemaName: "shared", ModuleName: "genprobe", BusinessName: "genprobe", Options: probeGenOptions}}
		before, err := New().Detail(ctx, probe.id)
		if err != nil {
			return err
		}
		for raw, key := range map[string]string{
			`[{"name":"name","formMode":"UploadImage","sqlType":"bigint"}]`:                       "devtool.control_invalid",
			`[{"name":"name","formMode":"Select"}]`:                                               "devtool.control_invalid",
			`[{"name":"name","formMode":"Input","props":{"count":5}}]`:                            "devtool.control_invalid",
			`[{"name":"missing_preset"}]`:                                                         "devtool.column_not_in_table",
			`[{"name":"name"},{"name":"name"}]`:                                                   "devtool.column_name_duplicate",
			`[{"name":"name","formMode":"Input","goType":"int","isQuery":true,"queryWhere":">"}]`: "devtool.query_mode_unsupported",
		} {
			in.MasterColumns = raw
			_, err = New().Update(ctx, in)
			if msg, ok := inputerror.Message(err); !ok || msg.Key != key {
				t.Errorf("save %s: want %s, got %v", raw, key, err)
			}
		}
		after, err := New().Detail(ctx, probe.id)
		if err != nil {
			return err
		}
		if before.MasterColumns.String() != after.MasterColumns.String() {
			t.Error("invalid save replaced original fields")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSaveChecksActualPrimaryKeyOrderAndTemplateNamesPostgres(t *testing.T) {
	probe := newGenProbe(t)
	in := model.GenCodesUpdateInput{Id: probe.id, GenCodesCreateInput: model.GenCodesCreateInput{GenType: consts.GenTypeCrud, TableName: probe.table, SchemaName: "shared", ModuleName: "genprobe", BusinessName: "genprobe", Options: probeGenOptions, MasterColumns: `[{"name":"page_size","formMode":"Input","isQuery":true}]`}}
	check := func(ddl, want string) {
		t.Helper()
		if _, err := g.DB().Exec(probe.ctx, "ALTER TABLE shared."+probe.table+" "+ddl); err != nil {
			t.Fatal(err)
		}
		err := tenancy.Service().WithTenantContext(probe.ctx, probe.tenant, func(ctx context.Context, _ gdb.TX) error {
			_, err := New().Update(ctx, in)
			return err
		})
		if got := genParamErrorKey(err); got != want {
			t.Fatalf("save after %s: %v, want %s", ddl, err, want)
		}
	}
	check("ADD COLUMN page_size text", "devtool.identifier_conflict")
	check("ADD COLUMN internal_key bigint GENERATED BY DEFAULT AS IDENTITY", "devtool.column_type_unsupported")
	check("DROP CONSTRAINT "+probe.table+"_pkey, ADD PRIMARY KEY (id,tenant_id)", "devtool.primary_key_not_tenant_and_id")
}

func TestSyncAndResetVisualFieldsPostgres(t *testing.T) {
	probe := newGenProbe(t)
	in := model.GenCodesUpdateInput{Id: probe.id, GenCodesCreateInput: model.GenCodesCreateInput{GenType: consts.GenTypeCrud, TableName: probe.table, SchemaName: "shared", ModuleName: "genprobe", BusinessName: "genprobe", TableComment: "生成探针", Options: strings.TrimSuffix(probeGenOptions, "}") + `,"visualFields":["removed","name"]}`}}
	err := tenancy.Service().WithTenantContext(probe.ctx, probe.tenant, func(ctx context.Context, _ gdb.TX) error {
		detail, err := New().Detail(ctx, probe.id)
		if err != nil {
			return err
		}
		if err := detail.MasterColumns.Set("2.props.fixed", "right"); err != nil {
			return err
		}
		in.MasterColumns = detail.MasterColumns.String()
		if _, err = New().Update(ctx, in); err != nil {
			return err
		}
		for _, reset := range []bool{false, true} {
			if err = New().SyncColumns(ctx, model.GenSyncColumnsInput{Id: probe.id, Reset: reset}); err != nil {
				return err
			}
			detail, err = New().Detail(ctx, probe.id)
			if err != nil {
				return err
			}
			opts := detail.Options
			if opts.Get("autoOps.0").String() != "runDao" {
				t.Error("sync discarded unrelated generation options")
			}
			if reset {
				if opts.Contains("visualFields") {
					t.Error("reset kept visual field overrides")
				}
			} else if len(opts.Get("visualFields").Array()) != len(detail.MasterColumns.Array()) || opts.Get("visualFields.0").String() != detail.MasterColumns.Get("0.name").String() || detail.MasterColumns.Get("2.props.fixed").String() != "right" {
				t.Error("sync must keep only overrides for surviving columns")
			}
		}
		if err = New().Delete(ctx, []int64{probe.id}); err != nil {
			return err
		}
		if _, err = New().Update(ctx, in); err == nil {
			t.Error("edit reported success for a deleted configuration")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// standardTenantTableSQL 按数据库规范的标准建表模板建一张租户业务表（标准列、tenant_id 索引、启用并强制 RLS、
// 租户隔离策略），语句的写法与初始化 SQL 一致，生成前的表检查（validateGenTableSetup）在库里和初始化 SQL 里都能认出来。
func standardTenantTableSQL(table string) []string {
	return []string{
		"CREATE TABLE shared." + table + " (\n    id bigint NOT NULL,\n    tenant_id character varying(32) DEFAULT 'default' NOT NULL,\n" +
			"    name character varying(64) DEFAULT '' NOT NULL,\n    created_by bigint,\n    updated_by bigint,\n    deleted_by bigint,\n" +
			"    created_at timestamp with time zone DEFAULT now() NOT NULL,\n    updated_at timestamp with time zone DEFAULT now(),\n" +
			"    deleted_at timestamp with time zone,\n    CONSTRAINT " + table + "_pkey PRIMARY KEY (tenant_id, id)\n);",
		"ALTER TABLE shared." + table + " ENABLE ROW LEVEL SECURITY;",
		"CREATE POLICY tenant_isolation_" + table + " ON shared." + table +
			" USING (tenant_id = current_setting('app.tenant_id', true)) WITH CHECK (tenant_id = current_setting('app.tenant_id', true));",
		"ALTER TABLE shared." + table + " FORCE ROW LEVEL SECURITY;",
	}
}

// createStandardTenantTable 在测试库里建一张标准租户表，并让生成器读的初始化 SQL 换成只含这张表的临时文件；测试结束删表。
func createStandardTenantTable(t *testing.T, table string) {
	t.Helper()
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DROP TABLE IF EXISTS shared."+table); err != nil {
			t.Errorf("drop %s: %v", table, err)
		}
	})
	statements := standardTenantTableSQL(table)
	for _, statement := range statements {
		if _, err := g.DB().Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	useInitSQL(t, strings.Join(statements, "\n")+"\n")
}

// useInitSQL 让生成器读的初始化 SQL 换成内容为 sql 的临时文件，测试结束还原。
func useInitSQL(t *testing.T, sql string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shared.sql")
	if err := os.WriteFile(path, []byte(sql), 0o600); err != nil {
		t.Fatal(err)
	}
	previous := genInitSQLPath
	genInitSQLPath = func() string { return path }
	t.Cleanup(func() { genInitSQLPath = previous })
}

// useFakeGf 让 gf 命令换成 fakeGfScript，返回它启动时创建的文件和放行它退出要创建的文件。
func useFakeGf(t *testing.T) (started, release string) {
	t.Helper()
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "gf"), []byte(fakeGfScript), 0o755); err != nil {
		t.Fatal(err)
	}
	started, release = filepath.Join(directory, "started"), filepath.Join(directory, "release")
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("VOGO_FAKE_GF_STARTED", started)
	t.Setenv("VOGO_FAKE_GF_RELEASE", release)
	return started, release
}

// waitForFakeGf 等假 gf 启动（started 文件出现）；生成先结束或等待超时都返回错误。
func waitForFakeGf(started string, done <-chan error) error {
	for deadline := time.Now().Add(fakeGfWaitTimeout); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			return nil
		}
		select {
		case err := <-done:
			return fmt.Errorf("generation finished first: %w", err)
		default:
		}
	}
	return errors.New("timed out")
}

// 执行生成时 gf gen dao 子进程在数据库事务之外运行：读生成配置的租户事务已经提交，子进程还没结束时本库没有停在事务中的会话。
// 防的是把外部进程（以及随后的写文件）放进数据库事务，生成慢的时候一直占着数据库连接和事务。
func TestGeneratorRunsGfGenDaoOutsideDatabaseTransactionsPostgres(t *testing.T) {
	probe := newGenProbe(t)
	started, release := useFakeGf(t)

	done := make(chan error, 1)
	go func() {
		_, err := New().Execute(probe.ctx, probe.id)
		done <- err
	}()
	if err := waitForFakeGf(started, done); err != nil {
		t.Fatalf("the generator never ran gf gen dao: %v", err)
	}
	sessions, err := g.DB().GetAll(context.Background(), `SELECT pid, left(query, 160) AS query FROM pg_stat_activity
		WHERE datname = current_database() AND pid <> pg_backend_pid() AND state LIKE 'idle in transaction%'`)
	if writeErr := os.WriteFile(release, nil, 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 0 {
		t.Errorf("no session may wait inside a transaction while gf gen dao runs, got %v", sessions.List())
	}
	if message, ok := inputerror.Message(<-done); !ok || message.Key != "devtool.dao_missing" {
		t.Errorf("the probe table has no DAO, so generation must stop before writing files; got %+v", message)
	}
}

// 生成文件写到磁盘之后，登记菜单和改生成状态在一个独立的短事务里提交：即使调用方带着事务、随后回滚，菜单和「已生成」状态也都在。
// 防的是收尾跟着调用方的事务回滚，留下已经生成的文件却没有菜单、状态还是未生成。
func TestGenerationFinalizationCommitsIndependentlyOfTheCallerPostgres(t *testing.T) {
	probe := newGenProbe(t)
	data := generator.TplData{EntityName: "GenProbe", ModulePath: "genprobe", ShortTable: probe.table, Resource: generator.ResourceCode("genprobe", probe.table), Options: map[string]interface{}{}}
	rollback := errors.New("roll back the caller's transaction")

	err := g.DB().Transaction(probe.ctx, func(ctx context.Context, _ gdb.TX) error {
		if err := New().finalizeGenerationInNewTenantTransaction(ctx, probe.id, 0, data); err != nil {
			return err
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("finalize generation: %v", err)
	}
	row, err := g.DB().GetOne(context.Background(), `SELECT c.gen_status, c.menu_id, count(m.id) AS menus FROM shared.gen_codes c
		LEFT JOIN shared.admin_menu m ON m.tenant_id = c.tenant_id AND m.id = c.menu_id WHERE c.id = $1 GROUP BY c.gen_status, c.menu_id`, probe.id)
	if err != nil {
		t.Fatal(err)
	}
	if row["gen_status"].Int() != 1 || row["menu_id"].Int64() == 0 || row["menus"].Int() != 1 {
		t.Errorf("the generated menu and status must stay committed after the caller rolls back, got %v", row.Map())
	}
}
