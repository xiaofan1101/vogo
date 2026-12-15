package pgmodel

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/library/sqlobserve"
)

// DoCommit 把每条语句先交给 sqlobserve（只有测试会设置观察者），再照常执行。
func (d *postgresMetadataDriver) DoCommit(ctx context.Context, in gdb.DoCommitInput) (gdb.DoCommitOutput, error) {
	sqlobserve.Notify(ctx, in.Sql, in.Args)
	return d.Driver.DoCommit(ctx, in)
}
