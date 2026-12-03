package dbmigrate

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Applied 是版本表里的一行执行记录。
type Applied struct {
	Version   int64
	Name      string
	Checksum  string
	AppliedAt time.Time
}

// ErrNoVersionTable 表示数据库里没有版本表：空库还没初始化，或者库是用其他方式建的。
var ErrNoVersionTable = errors.New("数据库没有迁移记录（public.vogo_schema_migration）：空库执行 vogo-server migrate；" +
	"已按当前程序的初始化 SQL 建好的库执行 vogo-server migrate baseline")

// planUpgrade 核对已执行的记录与程序内置的迁移文件，返回待执行的迁移（按版本升序）。
// 记录与文件对不上时拒绝执行，不尝试猜测或修补。
func planUpgrade(source Source, applied []Applied) ([]Script, error) {
	byVersion := map[int64]Applied{}
	var highest int64 = -1
	for _, record := range applied {
		byVersion[record.Version] = record
		highest = max(highest, record.Version)
	}
	if _, ok := byVersion[InitVersion]; !ok {
		return nil, fmt.Errorf("迁移记录缺少初始化版本 %d，记录不完整，不能自动升级", InitVersion)
	}
	files := map[int64]Script{}
	for _, script := range source.Migrations {
		files[script.Version] = script
	}
	for _, record := range applied {
		if record.Version == InitVersion {
			continue
		}
		script, ok := files[record.Version]
		if !ok {
			return nil, fmt.Errorf("数据库已执行迁移 %05d_%s，程序里没有这个文件：数据库比程序新，换用不低于数据库版本的程序",
				record.Version, record.Name)
		}
		if script.Checksum != record.Checksum {
			return nil, fmt.Errorf("迁移 %s 执行后文件内容被改过（SHA-256 不同）：已发布的迁移文件不能修改，改动要写成新编号的文件",
				script.Label())
		}
	}
	var pending []Script
	for _, script := range source.Migrations {
		if _, ok := byVersion[script.Version]; ok {
			continue
		}
		if script.Version < highest {
			return nil, fmt.Errorf("迁移 %s 的编号低于已执行的最高版本 %05d 却没有执行过：新迁移的编号必须大于已发布的最高编号",
				script.Label(), highest)
		}
		pending = append(pending, script)
	}
	return pending, nil
}

// checkVersions 是 Server 启动时的核对：数据库执行过的版本必须正好是程序内置的全部版本。
func checkVersions(source Source, applied []int64) error {
	expected := map[int64]bool{InitVersion: true}
	for _, script := range source.Migrations {
		expected[script.Version] = true
	}
	done := map[int64]bool{}
	var current int64 = -1
	var unknown []string
	for _, version := range applied {
		done[version] = true
		current = max(current, version)
		if !expected[version] {
			unknown = append(unknown, fmt.Sprintf("%05d", version))
		}
	}
	if len(unknown) > 0 {
		return fmt.Errorf("数据库版本 %d 高于程序版本 %d（程序里没有迁移 %s）：程序比数据库旧，换用对应版本的程序",
			current, source.Latest(), strings.Join(unknown, "、"))
	}
	var missing []string
	if !done[InitVersion] {
		missing = append(missing, fmt.Sprintf("%05d", InitVersion))
	}
	for _, script := range source.Migrations {
		if !done[script.Version] {
			missing = append(missing, script.Label())
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("数据库版本 %d 低于程序需要的 %d（未执行 %s）：先执行 vogo-server migrate",
			current, source.Latest(), strings.Join(missing, "、"))
	}
	return nil
}
