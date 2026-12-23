package cmd

import (
	"context"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/library/antivirus"
	"vogo/internal/library/buildinfo"
	"vogo/internal/library/datadir"
	"vogo/internal/library/diagnostics"
	"vogo/internal/library/observability"
	"vogo/internal/library/resourceguard"
	"vogo/internal/library/safelog"
	"vogo/internal/middleware"
	"vogo/internal/router"
	agentmanagerService "vogo/internal/service/agentmanager"
	botservice "vogo/internal/service/bot"
	commerceservice "vogo/internal/service/commerce"
	encryptionservice "vogo/internal/service/encryption"
	flowService "vogo/internal/service/flowcenter"
	jobcenterService "vogo/internal/service/jobcenter"
	logforwardservice "vogo/internal/service/logforward"
	memberservice "vogo/internal/service/member"
	monitorservice "vogo/internal/service/monitor"
	cronservice "vogo/internal/service/monitor/cron"
	notificationservice "vogo/internal/service/notification"
	systemconfig "vogo/internal/service/system/config"
	systemidentity "vogo/internal/service/system/identity"
	systemopenapi "vogo/internal/service/system/openapi"
	tenantservice "vogo/internal/service/tenant"
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/utility/runmode"
)

// prepareServer 创建 HTTP 服务并做完处理请求前的准备，最后注册路由（服务还没开始监听）。正式启动和测试入口
// StartForTest 共用这一段。
func prepareServer(ctx context.Context) (*ghttp.Server, error) {
	// 可信代理、入口页 CSP、跨域白名单、外连内网地址和平台发件账户在后台「系统配置」里改（只有平台能改）。这里在处理请求前
	// 登记，先按默认值应用；下面 ApplyRuntime 读到库里的值后再按它应用（平台发件账户的密码这时才能解密），之后值变化时
	// （本机保存立即、其他服务器最迟一分钟）随之更新，不用重启。
	middleware.ConfigureClientIP(ctx)
	middleware.ConfigureSecurityHeaders(ctx)
	registerPlatformRuntimeSettings(ctx)

	s := router.NewServer()

	// 所有落盘内容都在数据目录下（生产 /data/vogo，开发是运行目录下的 vogo/），没有就创建。
	if err := datadir.Init(); err != nil {
		g.Log().Errorf(ctx, "创建数据目录失败 error=%s", safelog.DiagnosticError(err))
		return nil, err
	}
	// 加密主密钥在后台配置；先注册读取函数，后面的模块启动时就能加解密。没配置时只打警告，不阻止启动。
	encryptionservice.Start(ctx)
	if err := configSvc.ApplyRuntime(ctx); err != nil {
		g.Log().Warningf(ctx, "应用系统运行配置失败 error=%s", safelog.DiagnosticError(err))
	}
	// 上传病毒扫描只记录状态不阻止启动：clamd 不可用时上传会直接被拒绝。
	antivirusConfig, antivirusErr := configSvc.AntivirusConfig(ctx)
	antivirus.CheckAtStartup(ctx, antivirusConfig, antivirusErr, runmode.IsProduct(gmode.Mode()))

	router.Bind(s)
	return s, nil
}

// run 按顺序启动 Server：启动检查、指标与链路追踪、Snowflake 节点号租约、登记跟随后台配置的组件（客户端 IP、安全响应头、
// 跨域白名单、外连内网地址、平台发件账户）、创建 HTTP 服务、数据目录与加密主密钥等运行初始化、注册路由、启动后台任务，
// 最后开始监听。顺序有依赖，改动时逐项核对。
func run(ctx context.Context) error {
	g.Log().Infof(ctx, "Vogo Server 启动 %s", buildinfo.Summary())
	if err := validateStartupSecurity(ctx); err != nil {
		g.Log().Errorf(ctx, "启动安全配置校验失败 error=%s", safelog.DiagnosticError(err))
		return err
	}
	// 指标端点和链路追踪按后台「系统配置 → 监控」开启：数据库可用后由 ApplyRuntime 应用，之后随定时刷新和保存生效。
	// Server 退出（含后续启动步骤失败）时关闭指标端点、发完剩余 span。
	defer observability.Start(ctx)()
	if nodeID, err := initSnowflakeWithDBLease(ctx); err != nil {
		g.Log().Errorf(ctx, "初始化 Snowflake 节点租约失败 error=%s", safelog.DiagnosticError(err))
		return err
	} else {
		g.Log().Infof(ctx, "Snowflake nodeId 租约已获取: %d", nodeID)
	}

	s, err := prepareServer(ctx)
	if err != nil {
		return err
	}

	// 按机器或容器的内存设 Go 的内存软上限，后台重任务开工前也按它看内存够不够（resourceguard）。
	resourceguard.Init(ctx)
	if err := startBackgroundServices(ctx); err != nil {
		return err
	}
	// 按需采集性能剖析：领取发给本实例的采集请求，定期清理过期的诊断文件。
	diagnostics.StartServer(ctx)

	s.Run()
	// 管理后台的 HTTP 服务已按停止信号关闭，不会再有新的开放接口调用：把缓冲里的调用日志写完。
	systemopenapi.CallLogs().Shutdown(ctx)
	// 进程退出前停止 Agent 网关：先停止接受新连接，再分批断开已有连接，
	// 这些 Agent 陆续重连到其他 Server 节点（见 docs/vogo/design/2026-12-12-agent-gateway-multi-node.md 第 5.7 节）。
	agentmanagerService.Default().Shutdown()
	// 最后让本节点的租约立即过期，「Server中心 → Server节点」页马上显示离线（见 docs/vogo/design/2026-12-12-server-center.md 第三节）。
	releaseSnowflakeNodeLease(context.WithoutCancel(ctx))
	return nil
}

// startBackgroundServices 启动后台任务：运行配置刷新、请求遥测和本机主机采样、身份源同步、通知投递、会员身份 worker、退款对账、备份、
// 建租户、流程、日志外发、定时任务引擎、任务中心和 Agent Manager。正式启动和测试入口 StartBackgroundForTest 共用。
func startBackgroundServices(ctx context.Context) error {
	configSvc.StartRuntimeRefresh(ctx)
	monitorservice.DefaultTelemetry().Start(ctx)
	// 每台 Server 各自每分钟采集自己的主机样本，不走集群定时任务（那样每分钟只有一台在采）。
	monitorservice.Default().StartHostSampling(ctx)
	identitySourceSvc.Start(ctx)
	notificationCenterSvc.Start(ctx)
	botservice.Default().Start(ctx)
	memberAuthSvc.StartWorker(ctx)
	commerceSvc.StartRefundReconciler(ctx)
	tenantbackup.Default().Start(ctx)
	tenantservice.Default().StartProvisioner(ctx)
	flowCenterSvc.Start(ctx)
	logforwardservice.Start(ctx)
	// 开放接口调用日志：门禁把每次调用放进进程内缓冲，这里批量写库、累加用量统计。
	systemopenapi.CallLogs().Start(ctx)

	// 启动定时任务引擎
	if err := cronservice.Default().Start(ctx); err != nil {
		g.Log().Warningf(ctx, "启动定时任务引擎失败 error=%s", safelog.DiagnosticError(err))
	}
	jobcenterService.Default().Start(ctx)
	if err := agentmanagerService.Default().RegisterProvider(agentmanagerService.NewTaskProvider(jobcenterService.Default())); err != nil {
		g.Log().Errorf(ctx, "注册 Task Agent Provider 失败 error=%s", safelog.DiagnosticError(err))
		return err
	}
	if err := agentmanagerService.Default().Start(ctx); err != nil {
		g.Log().Errorf(ctx, "启动 Agent Manager 失败 error=%s", safelog.DiagnosticError(err))
		return err
	}
	return nil
}

var configSvc = systemconfig.New()

var identitySourceSvc = systemidentity.New()

var notificationCenterSvc = notificationservice.NewNotificationCenterService()

var memberAuthSvc = memberservice.NewMemberAuthService()

var commerceSvc = commerceservice.New()

var flowCenterSvc = flowService.New()
