package backup

import (
	"context"
	"errors"
	"io"
	"sync/atomic"
	"time"
)

// 备份和数据导出不设总时长上限（2026-12-16 维护人定：只要任务在正常跑、没有卡死，多长时间都可以）。卡死按进展判断：
// 写文件每写出一批行、复制附件和上传每读写一段数据都记一次进展，tenantBackupStallTimeout 内一次进展都没有才算卡死，
// 取消这次尝试（照常重试）。进程中断由 30 秒的租约接手，不靠这里。

// tenantBackupStallTimeout 是多久没有任何进展算卡死。正常的备份每秒写出几万行；最慢的一步是游标开始前数据库排序一张大表或
// 慢链路上传一片（64 MB），都在几分钟内。30 分钟一点进展都没有只能是卡住了（数据库锁等待、对象存储连接挂住）。测试里改小。
var tenantBackupStallTimeout = 30 * time.Minute

var errTenantBackupStalled = errors.New("备份任务长时间没有进展")

// backupHeartbeatMarkRows 是写表文件时每写出多少行记一次进展。
const backupHeartbeatMarkRows = 1024

// backupHeartbeat 记最近一次进展的时间；nil 时什么都不记（测试和不需要卡死检测的调用）。
type backupHeartbeat struct{ at atomic.Int64 }

func newBackupHeartbeat() *backupHeartbeat {
	p := &backupHeartbeat{}
	p.mark()
	return p
}

func (p *backupHeartbeat) mark() {
	if p != nil {
		p.at.Store(time.Now().UnixNano())
	}
}

// stalled 判断是否超过 tenantBackupStallTimeout 没有进展。
func (p *backupHeartbeat) stalled() bool {
	return p != nil && time.Since(time.Unix(0, p.at.Load())) > tenantBackupStallTimeout
}

type backupHeartbeatKey struct{}

func withBackupHeartbeat(ctx context.Context, p *backupHeartbeat) context.Context {
	return context.WithValue(ctx, backupHeartbeatKey{}, p)
}

func backupHeartbeatFrom(ctx context.Context) *backupHeartbeat {
	p, _ := ctx.Value(backupHeartbeatKey{}).(*backupHeartbeat)
	return p
}

// heartbeatReadSeeker 是一次上传的请求体：每读一段记一次进展。
type heartbeatReadSeeker struct {
	io.ReadSeeker
	heartbeat *backupHeartbeat
}

func (r heartbeatReadSeeker) Read(p []byte) (int, error) {
	n, err := r.ReadSeeker.Read(p)
	r.heartbeat.mark()
	return n, err
}

// heartbeatReaderAt 是分片上传的文件：每读一段记一次进展。
type heartbeatReaderAt struct {
	io.ReaderAt
	heartbeat *backupHeartbeat
}

func (r heartbeatReaderAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.ReaderAt.ReadAt(p, off)
	r.heartbeat.mark()
	return n, err
}
