// Package dbmigrate 初始化和升级 Vogo 的 PostgreSQL 数据库，并在 Server 启动时核对数据库版本。
//
// 空库执行内置的初始化 SQL（public.sql、shared.sql），它们始终是当前完整结构；已有数据的库按编号执行
// migrations 目录里尚未执行的文件。执行记录写在 public.vogo_schema_migration：初始化记为版本 0，
// 每个迁移文件一行，带文件内容的 SHA-256。
package dbmigrate

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// InitVersion 是空库执行初始化 SQL 后记录的版本号；迁移文件从 1 开始编号。
const InitVersion int64 = 0

// initFiles 是初始化 SQL，按顺序在同一个事务里执行。
var initFiles = []string{"public.sql", "shared.sql"}

const migrationsDir = "migrations"

var migrationFileName = regexp.MustCompile(`^(\d{5})_([a-z0-9_]+)\.sql$`)

// Script 是一段要执行的 SQL：初始化文件或一个迁移文件。
type Script struct {
	Version  int64
	Name     string
	SQL      string
	Checksum string
}

// Label 是迁移在日志和报错里的名字，例如 00003_add_member_nickname。
func (s Script) Label() string {
	return fmt.Sprintf("%05d_%s", s.Version, s.Name)
}

// Source 是程序内置的初始化 SQL 和按版本升序排列的迁移文件。
type Source struct {
	Init       []Script
	Migrations []Script
}

// Latest 返回程序需要的数据库版本，即最大的迁移编号；没有迁移文件时是 InitVersion。
func (s Source) Latest() int64 {
	if len(s.Migrations) == 0 {
		return InitVersion
	}
	return s.Migrations[len(s.Migrations)-1].Version
}

// initChecksum 是两个初始化文件合起来的 SHA-256，只作记录，不参与比对：初始化 SQL 随版本更新是正常的。
func (s Source) initChecksum() string {
	hash := sha256.New()
	for _, script := range s.Init {
		hash.Write([]byte(script.SQL))
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// Load 从 fsys 读取初始化 SQL 和迁移文件并校验命名、编号和事务语句。
func Load(fsys fs.FS) (Source, error) {
	var source Source
	for _, name := range initFiles {
		script, err := loadInitFile(fsys, name)
		if err != nil {
			return Source{}, err
		}
		source.Init = append(source.Init, script)
	}
	migrations, err := loadMigrations(fsys)
	if err != nil {
		return Source{}, err
	}
	source.Migrations = migrations
	return source, nil
}

// loadInitFile 把初始化文件顶层的 BEGIN; / COMMIT; 换成空行：这两个文件也要能直接用 psql 执行，
// 执行器则把两个文件放进同一个事务，任何一句失败都不留下半个库。保留空行使报错行号与文件一致。
func loadInitFile(fsys fs.FS, name string) (Script, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return Script{}, fmt.Errorf("读取初始化 SQL %s 失败: %w", name, err)
	}
	var kept []string
	counts := map[string]int{}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if statement := transactionStatement(line); statement != "" {
			counts[statement]++
			line = ""
		}
		kept = append(kept, line)
	}
	if counts["BEGIN;"] != 1 || counts["COMMIT;"] != 1 || counts["ROLLBACK;"] != 0 {
		return Script{}, fmt.Errorf("初始化 SQL %s 顶层必须恰好有一行 BEGIN; 和一行 COMMIT;，实际为 %v", name, counts)
	}
	sql := strings.Join(kept, "\n")
	return Script{Version: InitVersion, Name: name, SQL: sql, Checksum: checksum(sql)}, nil
}

func loadMigrations(fsys fs.FS) ([]Script, error) {
	entries, err := fs.ReadDir(fsys, migrationsDir)
	if err != nil {
		return nil, fmt.Errorf("读取迁移目录失败: %w", err)
	}
	var scripts []Script
	seen := map[int64]string{}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		script, err := loadMigration(fsys, entry.Name())
		if err != nil {
			return nil, err
		}
		if other, ok := seen[script.Version]; ok {
			return nil, fmt.Errorf("迁移文件 %s 与 %s 编号重复", entry.Name(), other)
		}
		seen[script.Version] = entry.Name()
		scripts = append(scripts, script)
	}
	sort.Slice(scripts, func(i, j int) bool { return scripts[i].Version < scripts[j].Version })
	return scripts, nil
}

func loadMigration(fsys fs.FS, fileName string) (Script, error) {
	match := migrationFileName.FindStringSubmatch(fileName)
	if match == nil {
		return Script{}, fmt.Errorf("迁移文件名 %s 不符合 NNNNN_说明.sql（五位编号，说明只用小写字母、数字和下划线）", fileName)
	}
	version, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil || version <= InitVersion {
		return Script{}, fmt.Errorf("迁移文件 %s 的编号必须从 00001 开始", fileName)
	}
	raw, err := fs.ReadFile(fsys, path.Join(migrationsDir, fileName))
	if err != nil {
		return Script{}, fmt.Errorf("读取迁移文件 %s 失败: %w", fileName, err)
	}
	sql := string(raw)
	if strings.TrimSpace(sql) == "" {
		return Script{}, fmt.Errorf("迁移文件 %s 是空的", fileName)
	}
	for number, line := range strings.Split(sql, "\n") {
		if statement := transactionStatement(line); statement != "" {
			return Script{}, fmt.Errorf("迁移文件 %s 第 %d 行是 %s：执行器会为每个文件开启事务，文件里不要写", fileName, number+1, statement)
		}
	}
	return Script{Version: version, Name: match[2], SQL: sql, Checksum: checksum(sql)}, nil
}

// transactionStatement 识别单独成行的顶层事务语句。DO 块和函数体里的 BEGIN 不带分号，不会被认出。
func transactionStatement(line string) string {
	switch statement := strings.ToUpper(strings.TrimSpace(line)); statement {
	case "BEGIN;", "COMMIT;", "ROLLBACK;":
		return statement
	default:
		return ""
	}
}

func checksum(sql string) string {
	sum := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(sum[:])
}
