package cmd

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/net/ghttp"

	"vogo/internal/library/diagnostics"
)

// StartForTest 给在测试进程里起服务的测试（接口巡检）按正式启动的顺序准备 HTTP 服务：领节点号、prepareServer、
// 启动 Server 性能剖析的采集循环；不启动其余后台任务和定时任务。返回的服务还没监听；release 停掉采集循环并让
// 节点租约立即过期，要在关库之前调用（续约失败会让进程退出）。数据目录要先用 datadir.UseRootForTest 指到临时目录。
// 只能在测试进程里调用。
func StartForTest(ctx context.Context) (s *ghttp.Server, release func(), err error) {
	if !testing.Testing() {
		panic("cmd.StartForTest is only for test binaries")
	}
	if _, err = initSnowflakeWithDBLease(ctx); err != nil {
		return nil, nil, err
	}
	releaseLease := func() { releaseSnowflakeNodeLease(context.WithoutCancel(ctx)) }
	if s, err = prepareServer(ctx); err != nil {
		releaseLease()
		return nil, nil, err
	}
	loopCtx, stopLoops := context.WithCancel(ctx)
	diagnostics.StartServer(loopCtx)
	return s, func() {
		stopLoops()
		releaseLease()
	}, nil
}

// StartBackgroundForTest 给测试按正式启动的方式启动后台任务（startBackgroundServices：通知投递、备份、定时任务引擎等），
// 停止靠取消 ctx。接口巡检在调完全部接口之后调用，让后台任务和定时任务处理函数里的数据库语句也执行到。
// 只能在测试进程里调用。
func StartBackgroundForTest(ctx context.Context) error {
	if !testing.Testing() {
		panic("cmd.StartBackgroundForTest is only for test binaries")
	}
	return startBackgroundServices(ctx)
}
