package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/lib/pq"
	"gopkg.in/yaml.v3"
)

const (
	bigDB        = "vogo_deleted_test_sqlperf"
	tenantsDB    = "vogo_deleted_test_sqlperf_tenants"
	bigTenant    = "perf_big"
	sampleTenant = "vogo_test" // test-data.sql 装入的测试租户，数据像真的，当样本和「小租户」用
	smallTenants = 10
	appRole      = "vogo_app"
)

func smallTenantID(i int) string { return fmt.Sprintf("perf_small_%d", i) }

// tenantSchema 与 tenancy.TenantSchema 相同：tenant_ 加租户号。
func tenantSchema(tenantID string) string {
	return "tenant_" + tenantID
}

var disposableName = regexp.MustCompile(`^vogo_deleted_test_[a-z0-9_]+$`)

// checkDisposable 只校验测试库命名。常驻样本库也用此前缀，不能据此判断是否应清理。
func checkDisposable(name string) error {
	if !disposableName.MatchString(name) {
		return fmt.Errorf("只允许操作测试库 vogo_deleted_test_*，拒绝 %q", name)
	}
	return nil
}

func openDB(opt options, name string, maxConns int) (*sql.DB, error) {
	if name != "postgres" {
		if err := checkDisposable(name); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("postgres", opt.dsnBase+"/"+name+"?sslmode=disable")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(maxConns)
	db.SetConnMaxIdleTime(time.Minute)
	return db, db.Ping()
}

// recreateDB 删掉并重建指定测试库。
func recreateDB(ctx context.Context, opt options, name string) error {
	if err := dropDatabase(ctx, opt, name); err != nil {
		return err
	}
	return adminExec(ctx, opt, "CREATE DATABASE "+pq.QuoteIdentifier(name))
}

// dropDatabase 删掉指定测试库（只认 vogo_deleted_test_*）。
func dropDatabase(ctx context.Context, opt options, name string) error {
	if err := checkDisposable(name); err != nil {
		return err
	}
	return adminExec(ctx, opt, fmt.Sprintf("DROP DATABASE IF EXISTS %s WITH (FORCE)", pq.QuoteIdentifier(name)))
}

func adminExec(ctx context.Context, opt options, statement string) error {
	admin, err := openDB(opt, "postgres", 1)
	if err != nil {
		return err
	}
	defer admin.Close()
	_, err = admin.ExecContext(ctx, statement)
	return err
}

// checkTarget 只允许纯文件分析跳过容器检查。访问数据库前确认本机、postgres 账号和容器发布的端口。
func checkTarget(ctx context.Context, opt options, command string) error {
	if command == "callsites" || command == "report" {
		return nil
	}
	u, err := url.Parse(opt.dsnBase)
	// 必须写端口：不写时驱动默认连 5432，那是开发用的数据库。
	if err != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User.Username() != "postgres" || (u.Path != "" && u.Path != "/") {
		return fmt.Errorf("-dsn-base 必须是 postgres://postgres@127.0.0.1:<端口>，不带库名")
	}
	out, err := exec.CommandContext(ctx, "docker", "port", opt.container, "5432/tcp").Output()
	if err != nil {
		return fmt.Errorf("查容器 %s 的端口：%w", opt.container, err)
	}
	if !publishesPort(string(out), "127.0.0.1:"+u.Port()) {
		return fmt.Errorf("容器 %s 没有在 127.0.0.1:%s 上发布 PostgreSQL，拒绝连接", opt.container, u.Port())
	}
	return nil
}

// publishesPort 按行精确比对 docker port 的输出：子串匹配时 1543 也会被 15433 匹配上。
func publishesPort(output, address string) bool {
	for _, line := range strings.Split(output, "\n") {
		if strings.TrimSpace(line) == address {
			return true
		}
	}
	return false
}

// initDatabase 按初始化顺序执行 SQL 文件，再装入手工测试数据（样本租户 vogo_test）。
func initDatabase(ctx context.Context, opt options, db *sql.DB) error {
	for _, file := range []string{"public.sql", "tenant_partitions.sql", "shared.sql", "roles.sql", "devtool.sql", "test-data.sql"} {
		body, err := os.ReadFile(opt.sqlDir + "/" + file)
		if err != nil {
			return err
		}
		if _, err = db.ExecContext(ctx, string(body)); err != nil {
			return fmt.Errorf("执行 %s：%w", file, err)
		}
	}
	return nil
}

// createTenant 在一个事务里建一个租户和它的全部分区（一次建很多个会用光锁表，所以一个租户一个事务）：
// 中断时不会留下有租户行、没有分区的半成品，-resume 接着建时也就不会把它算作已建好。
func createTenant(ctx context.Context, db *sql.DB, id string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // 提交后再回滚是空操作
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.tenant (id, name, status, archive_status) VALUES ($1, $1, 1, 'active')`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `SELECT public.vogo_create_tenant_partitions($1)`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// beginTenantTx 开一个和业务代码一样的租户事务：业务账号（受行级安全约束）、租户号、search_path 落到本租户分区。
func beginTenantTx(ctx context.Context, db *sql.DB, tenantID string, timeout time.Duration) (*sql.Tx, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	setup := fmt.Sprintf(`SET LOCAL ROLE %s; SET LOCAL statement_timeout = %d;
		SELECT set_config('app.tenant_id', '%s', true), set_config('search_path', '"%s", shared, public, pg_temp', true)`,
		appRole, timeout.Milliseconds(), tenantID, tenantSchema(tenantID))
	if _, err = tx.ExecContext(ctx, setup); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}

type profileTable struct {
	Class   string            `yaml:"class"`
	Factor  float64           `yaml:"factor"`
	Rows    int64             `yaml:"rows"`
	Columns map[string]string `yaml:"columns"`
}

type profile struct {
	Tables map[string]profileTable `yaml:"tables"`
}

func loadProfile(path string) (profile, error) {
	var p profile
	body, err := os.ReadFile(path)
	if err != nil {
		return p, err
	}
	if err = yaml.Unmarshal(body, &p); err != nil {
		return p, err
	}
	for name, t := range p.Tables {
		if _, ok := classFactor[t.Class]; !ok {
			return p, fmt.Errorf("profile.yaml：表 %s 的类 %q 不认识", name, t.Class)
		}
	}
	return p, nil
}

// classFactor 是每类的系数；org 另有上限，conf 是固定行数（见 rowsFor）。
var classFactor = map[string]float64{"hot": 1, "log": 0.1, "entity": 0.2, "org": 0.01, "conf": 0}

var classLabel = map[string]string{"hot": "甲·最热", "log": "乙·流水", "entity": "丙·业务主体", "org": "丁·员工组织", "conf": "戊·配置字典"}

const (
	orgRowCap = 1_000_000
	confRows  = 10_000
)

// rowsFor 是表在大租户里的目标行数。
func rowsFor(t profileTable, n int64) int64 {
	switch {
	case t.Rows > 0:
		return t.Rows
	case t.Factor > 0:
		return int64(float64(n) * t.Factor)
	case t.Class == "conf":
		return confRows
	case t.Class == "org":
		return min(int64(float64(n)*classFactor["org"]), orgRowCap)
	default:
		return int64(float64(n) * classFactor[t.Class])
	}
}

func writeJSON(path string, v any) error {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o644)
}

func readJSON(path string, v any) error {
	body, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// restartColdCache 重启数据库容器并清掉 Docker 虚拟机的页缓存，让下一次查询从磁盘读。
func restartColdCache(ctx context.Context, opt options) error {
	if out, err := exec.CommandContext(ctx, "docker", "restart", opt.container).CombinedOutput(); err != nil {
		return fmt.Errorf("docker restart：%v %s", err, out)
	}
	drop := exec.CommandContext(ctx, "docker", "run", "--rm", "--privileged", "--entrypoint", "sh", opt.image,
		"-c", "sync; echo 3 > /proc/sys/vm/drop_caches")
	if out, err := drop.CombinedOutput(); err != nil {
		return fmt.Errorf("清页缓存：%v %s", err, out)
	}
	for range 60 {
		if exec.CommandContext(ctx, "docker", "exec", opt.container, "pg_isready", "-U", "postgres", "-q").Run() == nil {
			return nil
		}
		time.Sleep(time.Second)
	}
	return fmt.Errorf("%s 重启后没有就绪", opt.container)
}

// dockerCPU 取一次容器的 CPU 占用（百分比，10 核满载是 1000%）。
func dockerCPU(ctx context.Context, container string) string {
	out, err := exec.CommandContext(ctx, "docker", "stats", "--no-stream", "--format", "{{.CPUPerc}}", container).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
