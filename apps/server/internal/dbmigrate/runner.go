package dbmigrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/lib/pq"
)

// VersionTable 记录数据库执行过的初始化和迁移。
const VersionTable = "public.vogo_schema_migration"

// LockKey 是迁移使用的 PostgreSQL advisory lock 编号（"vogomigr" 的 ASCII 码），同一实例同时只允许一个 migrate。
const LockKey int64 = 0x766f676f6d696772

// ErrLocked 表示另一个 migrate 持有迁移锁。
var ErrLocked = errors.New("另一个 vogo-server migrate 正在执行，等它结束后再试")

// ErrNotEmpty 表示库里已有表却没有版本表，执行器不能判断它是什么版本。
var ErrNotEmpty = errors.New("数据库里已有表，但没有迁移记录（public.vogo_schema_migration），不能判断它的版本。" +
	"只有确认这个库正是按当前程序的初始化 SQL 建成的，才执行 vogo-server migrate baseline 记录版本；否则不要继续")

const createVersionTableSQL = `
CREATE TABLE public.vogo_schema_migration (
    version bigint PRIMARY KEY CHECK (version >= 0),
    name varchar(128) NOT NULL,
    checksum char(64) NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now()
);
COMMENT ON TABLE public.vogo_schema_migration IS '数据库迁移记录，由 vogo-server migrate 写入；版本 0 是空库初始化，其余每行对应一个迁移文件';
COMMENT ON COLUMN public.vogo_schema_migration.checksum IS '执行时文件内容的 SHA-256；已执行的迁移文件被改过时 migrate 拒绝执行';
REVOKE ALL ON public.vogo_schema_migration FROM vogo_app;
GRANT SELECT ON public.vogo_schema_migration TO vogo_app;`

// RolePassword 是初始化时要设置密码的数据库角色。
type RolePassword struct {
	Role     string
	Password string
}

// Runner 用超级用户连接执行初始化和迁移，进度写到 Out。
type Runner struct {
	DB     *sql.DB
	Source Source
	Out    io.Writer
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type state struct {
	hasTable bool
	applied  []Applied
}

// Up 把数据库升级到程序需要的版本：空库执行初始化 SQL 并设置 roles 的密码；已初始化的库按编号执行未执行的迁移。
// roles 只在初始化时使用，之后改密码按部署文档在数据库里操作。
func (r Runner) Up(ctx context.Context, roles []RolePassword) error {
	return r.withLock(ctx, func(conn *sql.Conn) error {
		current, err := readState(ctx, conn)
		if err != nil {
			return err
		}
		if !current.hasTable {
			empty, err := isEmptyDatabase(ctx, conn)
			if err != nil {
				return err
			}
			if !empty {
				return ErrNotEmpty
			}
			return r.initialize(ctx, conn, roles)
		}
		pending, err := planUpgrade(r.Source, current.applied)
		if err != nil {
			return err
		}
		if len(pending) == 0 {
			r.printf("数据库已是程序需要的版本 %d，没有要执行的迁移\n", r.Source.Latest())
			return nil
		}
		for _, script := range pending {
			if err := r.apply(ctx, conn, script); err != nil {
				return err
			}
		}
		r.printf("已升级到版本 %d\n", r.Source.Latest())
		return nil
	})
}

// Baseline 给按当前初始化 SQL 建好、但没有版本表的库补上记录：初始化和全部内置迁移都记为已执行，不执行任何 SQL。
func (r Runner) Baseline(ctx context.Context) error {
	return r.withLock(ctx, func(conn *sql.Conn) error {
		current, err := readState(ctx, conn)
		if err != nil {
			return err
		}
		if current.hasTable {
			return errors.New("数据库已有迁移记录，不需要 baseline；用 vogo-server migrate status 查看版本")
		}
		empty, err := isEmptyDatabase(ctx, conn)
		if err != nil {
			return err
		}
		if empty {
			return errors.New("这是空库，不需要 baseline：执行 vogo-server migrate 初始化")
		}
		err = inTx(ctx, conn, func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, createVersionTableSQL); err != nil {
				return fmt.Errorf("创建迁移记录表失败: %w", err)
			}
			return r.recordAll(ctx, tx)
		})
		if err != nil {
			return err
		}
		r.printf("已记录版本 %d：按当前初始化 SQL 建成的库，%d 个内置迁移文件记为已执行\n",
			r.Source.Latest(), len(r.Source.Migrations))
		return nil
	})
}

// Status 把数据库版本、程序版本和待执行的迁移写到 Out，只读不加锁。
func (r Runner) Status(ctx context.Context) error {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("连接数据库失败: %w", err)
	}
	defer conn.Close()
	current, err := readState(ctx, conn)
	if err != nil {
		return err
	}
	r.printf("程序版本：%d\n", r.Source.Latest())
	if !current.hasTable {
		empty, err := isEmptyDatabase(ctx, conn)
		if err != nil {
			return err
		}
		if empty {
			r.printf("数据库版本：无（空库，执行 vogo-server migrate 初始化）\n")
			return nil
		}
		r.printf("数据库版本：无\n%s\n", ErrNotEmpty)
		return nil
	}
	latest := current.applied[len(current.applied)-1]
	r.printf("数据库版本：%d（%s 执行）\n", latest.Version, latest.AppliedAt.Format("2006-01-02 15:04:05 -07:00"))
	pending, err := planUpgrade(r.Source, current.applied)
	switch {
	case err != nil:
		r.printf("不能升级：%s\n", err)
	case len(pending) == 0:
		r.printf("待执行：无\n")
	default:
		labels := make([]string, 0, len(pending))
		for _, script := range pending {
			labels = append(labels, script.Label())
		}
		r.printf("待执行：%s\n", strings.Join(labels, "、"))
	}
	return nil
}

// Verify 是 Server 启动时的版本核对，db 只需要版本表的 SELECT 权限。
func Verify(ctx context.Context, db queryer, source Source) error {
	current, err := readState(ctx, db)
	if err != nil {
		return err
	}
	if !current.hasTable {
		return ErrNoVersionTable
	}
	versions := make([]int64, 0, len(current.applied))
	for _, record := range current.applied {
		versions = append(versions, record.Version)
	}
	return checkVersions(source, versions)
}

func (r Runner) initialize(ctx context.Context, conn *sql.Conn, roles []RolePassword) error {
	verifiers, err := roleVerifiers(roles)
	if err != nil {
		return err
	}
	existing, err := existingRoles(ctx, conn, roles)
	if err != nil {
		return err
	}
	err = inTx(ctx, conn, func(tx *sql.Tx) error {
		for _, script := range r.Source.Init {
			if _, err := tx.ExecContext(ctx, script.SQL); err != nil {
				return describeSQLError("执行初始化 SQL "+script.Name, script.SQL, err)
			}
		}
		for i, role := range roles {
			statement := "ALTER ROLE " + pq.QuoteIdentifier(role.Role) + " PASSWORD " + pq.QuoteLiteral(verifiers[i])
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("设置角色 %s 的密码失败: %w", role.Role, err)
			}
		}
		if _, err := tx.ExecContext(ctx, createVersionTableSQL); err != nil {
			return fmt.Errorf("创建迁移记录表失败: %w", err)
		}
		return r.recordAll(ctx, tx)
	})
	if err != nil {
		return err
	}
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, role.Role)
	}
	r.printf("已初始化空库并记录版本 %d；已设置密码的角色：%s\n", r.Source.Latest(), strings.Join(names, "、"))
	if len(existing) > 0 {
		r.printf("注意：角色 %s 在初始化前已存在。角色属于整个 PostgreSQL 实例，密码已改为配置里的值，"+
			"同一实例上其他库用这些角色登录的程序也要换成新密码\n", strings.Join(existing, "、"))
	}
	return nil
}

// existingRoles 返回 roles 中已存在于实例上的角色名。角色不属于某个库，在同一实例上初始化第二个库会改掉它们的密码。
func existingRoles(ctx context.Context, db queryer, roles []RolePassword) ([]string, error) {
	if len(roles) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(roles))
	for _, role := range roles {
		names = append(names, role.Role)
	}
	rows, err := db.QueryContext(ctx,
		"SELECT rolname FROM pg_catalog.pg_roles WHERE rolname = ANY($1) ORDER BY rolname", pq.Array(names))
	if err != nil {
		return nil, fmt.Errorf("检查数据库角色失败: %w", err)
	}
	defer rows.Close()
	var existing []string
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("检查数据库角色失败: %w", err)
		}
		existing = append(existing, name)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("检查数据库角色失败: %w", err)
	}
	return existing, nil
}

func (r Runner) apply(ctx context.Context, conn *sql.Conn, script Script) error {
	err := inTx(ctx, conn, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, script.SQL); err != nil {
			return describeSQLError("执行迁移 "+script.Label(), script.SQL, err)
		}
		return record(ctx, tx, script.Version, script.Name, script.Checksum)
	})
	if err != nil {
		return err
	}
	r.printf("已执行迁移 %s\n", script.Label())
	return nil
}

// recordAll 记录初始化和全部内置迁移：初始化 SQL 已包含这些迁移带来的结构。
func (r Runner) recordAll(ctx context.Context, tx *sql.Tx) error {
	if err := record(ctx, tx, InitVersion, "init", r.Source.initChecksum()); err != nil {
		return err
	}
	for _, script := range r.Source.Migrations {
		if err := record(ctx, tx, script.Version, script.Name, script.Checksum); err != nil {
			return err
		}
	}
	return nil
}

func record(ctx context.Context, tx execer, version int64, name, checksum string) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO public.vogo_schema_migration (version, name, checksum) VALUES ($1, $2, $3)", version, name, checksum)
	if err != nil {
		return fmt.Errorf("记录版本 %d 失败: %w", version, err)
	}
	return nil
}

func (r Runner) withLock(ctx context.Context, fn func(*sql.Conn) error) (err error) {
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("连接数据库失败: %w", err)
	}
	defer conn.Close()
	var locked bool
	if err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", LockKey).Scan(&locked); err != nil {
		return fmt.Errorf("获取迁移锁失败: %w", err)
	}
	if !locked {
		return ErrLocked
	}
	err = fn(conn)
	if _, unlockErr := conn.ExecContext(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock($1)", LockKey); unlockErr != nil {
		err = errors.Join(err, fmt.Errorf("释放迁移锁失败: %w", unlockErr))
	}
	return err
}

func inTx(ctx context.Context, conn *sql.Conn, fn func(*sql.Tx) error) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("开启事务失败: %w", err)
	}
	if err = fn(tx); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("回滚失败: %w", rollbackErr))
		}
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("提交事务失败: %w", err)
	}
	return nil
}

func readState(ctx context.Context, db queryer) (state, error) {
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.vogo_schema_migration') IS NOT NULL").Scan(&exists); err != nil {
		return state{}, fmt.Errorf("读取数据库版本失败: %w", err)
	}
	if !exists {
		return state{}, nil
	}
	rows, err := db.QueryContext(ctx, "SELECT version, name, checksum, applied_at FROM public.vogo_schema_migration ORDER BY version")
	if err != nil {
		return state{}, fmt.Errorf("读取数据库版本失败: %w", err)
	}
	defer rows.Close()
	result := state{hasTable: true}
	for rows.Next() {
		var item Applied
		if err = rows.Scan(&item.Version, &item.Name, &item.Checksum, &item.AppliedAt); err != nil {
			return state{}, fmt.Errorf("读取数据库版本失败: %w", err)
		}
		result.applied = append(result.applied, item)
	}
	if err = rows.Err(); err != nil {
		return state{}, fmt.Errorf("读取数据库版本失败: %w", err)
	}
	if len(result.applied) == 0 {
		return state{}, errors.New("迁移记录表是空的，记录不完整，不能判断数据库版本")
	}
	return result, nil
}

// isEmptyDatabase 判断 public 和 shared 下是否还没有任何表。
func isEmptyDatabase(ctx context.Context, db queryer) (bool, error) {
	var empty bool
	err := db.QueryRowContext(ctx,
		"SELECT NOT EXISTS (SELECT 1 FROM pg_catalog.pg_tables WHERE schemaname IN ('public', 'shared'))").Scan(&empty)
	if err != nil {
		return false, fmt.Errorf("检查数据库是否为空失败: %w", err)
	}
	return empty, nil
}

func roleVerifiers(roles []RolePassword) ([]string, error) {
	verifiers := make([]string, 0, len(roles))
	for _, role := range roles {
		if role.Password == "" {
			return nil, fmt.Errorf("角色 %s 的密码为空", role.Role)
		}
		for _, char := range role.Password {
			if char < 0x20 || char > 0x7e {
				return nil, fmt.Errorf("角色 %s 的密码只能包含可打印 ASCII 字符", role.Role)
			}
		}
		verifier, err := newScramVerifier(role.Password)
		if err != nil {
			return nil, err
		}
		verifiers = append(verifiers, verifier)
	}
	return verifiers, nil
}

// describeSQLError 把 PostgreSQL 报错位置换算成文件里的行号，便于定位出错的语句。
func describeSQLError(action, script string, err error) error {
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Position != "" {
		if position, convErr := strconv.Atoi(pqErr.Position); convErr == nil && position > 0 {
			return fmt.Errorf("%s 失败（第 %d 行）: %w", action, lineAt(script, position), err)
		}
	}
	return fmt.Errorf("%s 失败: %w", action, err)
}

// lineAt 返回第 position 个字符（从 1 开始，PostgreSQL 按字符计数）所在的行号。
func lineAt(script string, position int) int {
	line := 1
	count := 0
	for _, char := range script {
		count++
		if count >= position {
			break
		}
		if char == '\n' {
			line++
		}
	}
	return line
}

func (r Runner) printf(format string, args ...any) {
	if r.Out == nil {
		return
	}
	_, _ = fmt.Fprintf(r.Out, format, args...)
}
