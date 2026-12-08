package cmd

import (
	"context"
	"net/http"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gres"
	"github.com/gogf/gf/v2/util/gmode"

	"vogo/internal/controller/admin"
	clientApi "vogo/internal/controller/api"
	"vogo/internal/env/buildinfo"
	"vogo/internal/env/datadir"
	"vogo/internal/env/runmode"
	"vogo/internal/infra/diagnostics"
	"vogo/internal/infra/observability"
	"vogo/internal/middleware"
	"vogo/internal/security/antivirus"
	"vogo/internal/security/safelog"
	agentmanagerService "vogo/internal/service/agentmanager"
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
	tenantbackup "vogo/internal/service/tenant/backup"
	"vogo/utility"
)

var (
	Main = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "Vogo 后台管理系统",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			g.Log().Infof(ctx, "Vogo Server 启动 %s", buildinfo.Summary())
			if err := utility.ValidateStartupSecurity(ctx); err != nil {
				g.Log().Errorf(ctx, "启动安全配置校验失败 error=%s", safelog.DiagnosticError(err))
				return err
			}
			if err := validateServiceStartupConfig(ctx, gmode.Mode()); err != nil {
				g.Log().Errorf(ctx, "启动配置校验失败 error=%s", safelog.DiagnosticError(err))
				return err
			}
			// 指标端点和链路追踪按后台「系统配置 → 监控」开启：数据库可用后由 ApplyRuntime 应用，之后随定时刷新和保存生效。
			// Server 退出（含后续启动步骤失败）时关闭指标端点、发完剩余 span。
			defer observability.Start(ctx)()
			if err := verifyDatabaseVersion(ctx, gmode.Mode()); err != nil {
				g.Log().Errorf(ctx, "数据库版本核对失败 error=%s", safelog.DiagnosticError(err))
				return err
			}
			if nodeID, err := utility.InitSnowflakeWithDBLease(ctx); err != nil {
				g.Log().Errorf(ctx, "初始化 Snowflake 节点租约失败 error=%s", safelog.DiagnosticError(err))
				return err
			} else {
				g.Log().Infof(ctx, "Snowflake nodeId 租约已获取: %d", nodeID)
			}

			if err := middleware.ConfigureClientIP(ctx); err != nil {
				return err
			}
			if err := middleware.ConfigureSecurityHeaders(ctx); err != nil {
				g.Log().Errorf(ctx, "安全响应头配置无效 error=%s", safelog.DiagnosticError(err))
				return err
			}

			s := g.Server()
			s.SetDumpRouterMap(false)
			// 请求体上限由系统配置决定（RequestBodyLimit 中间件），关闭框架固定的 8 MB 上限。
			s.SetClientMaxBodySize(0)
			bindSecurityHeaders(s)
			bindFrontendRoutes(s, "resource/public/portal", "resource/public/admin")
			bindSiteFileRoutes(s, clientApi.Portal.Robots, clientApi.Portal.Sitemap)

			// 所有落盘内容都在数据目录下（生产 /data/vogo，开发是运行目录下的 vogo/），没有就创建。
			if err := datadir.Init(); err != nil {
				g.Log().Errorf(ctx, "创建数据目录失败 error=%s", safelog.DiagnosticError(err))
				return err
			}
			// 加密主密钥在后台配置；先注册读取函数，后面的模块启动时就能加解密。没配置时只打警告，不阻止启动。
			encryptionservice.Start(ctx)
			if err := systemconfig.Config().ApplyRuntime(ctx); err != nil {
				g.Log().Warningf(ctx, "应用系统运行配置失败 error=%s", safelog.DiagnosticError(err))
			}
			// 上传病毒扫描只记录状态不阻止启动：clamd 不可用时上传会直接被拒绝。
			antivirusConfig, antivirusErr := systemconfig.Config().AntivirusConfig(ctx)
			antivirus.CheckAtStartup(ctx, antivirusConfig, antivirusErr, runmode.IsProduct(gmode.Mode()))

			// 全局中间件
			s.Use(middleware.TraceID)
			s.Use(middleware.BusinessContext)
			s.Use(middleware.CORS)
			// 不规范的路径（连续斜杠、. 段、编码斜杠）在 CORS 之后、其他按路径判断的中间件之前拒绝：CORS 只决定响应头且
			// 预检在那里结束，放在它之后，跨域调用方才能读到 400 的原因。
			s.Use(middleware.RejectNonCanonicalPath)
			s.Use(middleware.Telemetry)
			s.Use(middleware.ResponseHandler)
			// 全局 IP 黑名单：接口在统一响应之后（拒绝时按统一格式返回 403）、限流和认证之前拦截；
			// 页面和静态文件不经过中间件，在服务器最外层拦截。
			s.Use(middleware.IPBlocklist(systemconfig.Config().IPBlocklist))
			s.SetHandler(middleware.BlockListedPages(s.ServeHTTP, systemconfig.Config().IPBlocklist))
			s.Use(middleware.RejectRoutingOverride)
			s.Use(middleware.RequestBodyLimit(systemconfig.Config().RequestBodyLimits))
			s.Use(middleware.RequestStatementTimeout)
			s.Use(middleware.PublicRateLimit)
			s.Use(middleware.OpenAPIGuard)
			bindAPIReference(s)

			// API v1 路由。官网公开接口直接挂在 /api/v1，后台接口挂在 /api/v1/admin。
			s.Group("/api/v1", func(group *ghttp.RouterGroup) {
				group.Bind(clientApi.Health.Check)
				group.Bind(clientApi.Health.Live)
				group.Bind(clientApi.Captcha.Issue)
				group.Bind(clientApi.Attachment.Download)
				group.Group("/tenant", func(group *ghttp.RouterGroup) {
					group.Bind(admin.TenantPublic.Config)
				})
				group.Group("/payment", func(group *ghttp.RouterGroup) {
					group.Bind(admin.Commerce.PaymentCallback)
					group.Bind(admin.Commerce.AlipayCallback)
					group.Bind(admin.Commerce.WechatPayCallback)
				})
				group.Bind(clientApi.Portal.SiteConfig)
				group.Bind(clientApi.Portal.Legal)
				group.Bind(clientApi.Portal.LegalVersions)
				group.Bind(clientApi.Portal.Home)
				group.Bind(clientApi.Portal.ArticleList)
				group.Bind(clientApi.Portal.ArticleDetail)
				group.Bind(clientApi.Member.MemberRegister)
				group.Bind(clientApi.Member.MemberLogin)
				group.Bind(clientApi.Member.MemberProfile)
				group.Bind(clientApi.Member.UpdateProfile)
				group.Bind(clientApi.Member.ChangePassword)
				group.Bind(clientApi.Member.PasswordForgotOptions)
				group.Bind(clientApi.Member.PasswordForgotSend)
				group.Bind(clientApi.Member.PasswordForgotReset)
				group.Bind(clientApi.Member.Checkin)
				group.Bind(clientApi.Member.CheckinStatus)
				group.Bind(clientApi.Member.PointsLogs)
				group.Bind(clientApi.Member.BalanceLogs)
				group.Bind(clientApi.Member.Notices)
				group.Bind(clientApi.Member.NoticeRead)
				group.Bind(clientApi.Member.Menus)
				group.Bind(clientApi.Member.AppleNotification)
				group.Bind(clientApi.Member.AlipayNotification)
				group.Bind(clientApi.Member.AuthOptions)
				group.Bind(clientApi.Member.AuthStart)
				group.Bind(clientApi.Member.AuthComplete)
				group.Bind(clientApi.Member.AuthRegister)
				group.Bind(clientApi.Member.AuthSecurity)
				group.Bind(clientApi.Member.AuthLogout)
				group.Bind(clientApi.Member.AuthBind)
				group.Bind(clientApi.Member.AuthUnbind)
				group.Bind(clientApi.Member.AuthSetPassword)
				group.Bind(clientApi.Member.SMSSend)
				group.Bind(clientApi.Member.SMSVerify)
				group.Bind(clientApi.Member.MfaStatus)
				group.Bind(clientApi.Member.MfaSetup)
				group.Bind(clientApi.Member.MfaEnable)
				group.Bind(clientApi.Member.MfaDisable)
				group.Bind(clientApi.Member.MfaRecoveryCodes)
				group.Bind(clientApi.Member.MfaVerify)
				group.Bind(clientApi.Member.SMSRegister)
				group.Bind(clientApi.Member.PhoneBind)
				group.Bind(clientApi.Member.PhoneChange)
				group.Bind(clientApi.Member.PhoneUnbind)
				group.Bind(clientApi.Member.EmailCode)
				group.Bind(clientApi.Member.EmailChange)
				group.Bind(clientApi.Member.EmailUnbind)
				group.Bind(clientApi.Member.AccountDelete)
				group.Bind(clientApi.Member.QRStart)
				group.Bind(clientApi.Member.QRMobileStart)
				group.Bind(clientApi.Member.QRStatus)
				group.Bind(clientApi.Member.QRCancel)
				group.Bind(clientApi.Member.QRComplete)
				group.Bind(clientApi.Member.QRRegister)
				group.Bind(clientApi.Member.AuthReauth)
				group.Bind(clientApi.Member.AuthJSAPI)
				group.Bind(clientApi.Member.AuthEntry)
				group.Bind(clientApi.Member.AuthCallback)
				group.Bind(clientApi.Member.AuthAppleCallback)
				group.Bind(clientApi.Member.AuthResume)
				group.Bind(clientApi.Member.QRScan)
				group.Bind(clientApi.Member.QRConfirm)
				group.Bind(clientApi.Member.QRApprove)

				group.Bind(clientApi.Docs.Tree)
				group.Bind(clientApi.Docs.Search)
				group.Bind(clientApi.Docs.Detail)
				group.Bind(clientApi.Config.Get)
				group.Bind(clientApi.Config.Raw)
				group.Bind(clientApi.Config.Notifications)
				group.Bind(clientApi.Job.Trigger)
				// 后台管理路由
				group.Group("/admin", func(group *ghttp.RouterGroup) {
					// 认证路由（无需登录）
					group.Group("/auth", func(group *ghttp.RouterGroup) {
						// 未登录的认证接口不经过字段权限守卫，同样拒绝重复参数和别名写法，参数解析与绑定结果一致。
						group.Middleware(middleware.RejectAmbiguousParams)
						group.Bind(admin.Auth.Login)
						group.Bind(admin.Auth.VerifyMfa)
						group.Bind(admin.Auth.IdentityProviders)
						group.Bind(admin.Auth.IdentityAuthorize)
						group.Bind(admin.Auth.IdentityCallback)
						group.Bind(admin.Auth.IdentitySAMLACS)
						group.Bind(admin.Auth.IdentityPassword)
						group.Bind(admin.Auth.Logout)
						group.Bind(admin.Auth.PasswordResetOptions)
						group.Bind(admin.Auth.PasswordResetSendCode)
						group.Bind(admin.Auth.PasswordReset)
					})

					// 需要登录的路由
					group.Group("/", func(group *ghttp.RouterGroup) {
						group.Middleware(middleware.AdminAuth)
						group.Middleware(middleware.AdminRateLimit)
						group.Middleware(middleware.OperLog)
						group.Middleware(middleware.TenantResolver)
						group.Middleware(middleware.MaintenanceGuard)
						group.Middleware(middleware.AccountGuard)
						group.Middleware(middleware.Permission)
						group.Middleware(middleware.FieldPermission)

						group.Group("/flow-center", func(group *ghttp.RouterGroup) {
							group.Bind(admin.FlowCenter.Definitions)
							group.Bind(admin.FlowCenter.Definition)
							group.Bind(admin.FlowCenter.SaveDefinition)
							group.Bind(admin.FlowCenter.Publish)
							group.Bind(admin.FlowCenter.Options)
							group.Bind(admin.FlowCenter.Instances)
							group.Bind(admin.FlowCenter.Detail)
							group.Bind(admin.FlowCenter.Start)
							group.Bind(admin.FlowCenter.Action)
							group.Bind(admin.FlowCenter.Delegation)
							group.Bind(admin.FlowCenter.SaveDelegation)
							group.Bind(admin.FlowCenter.Health)
						})
						group.Group("/notification-center", func(group *ghttp.RouterGroup) {
							group.Bind(admin.NotificationCenter.Channels)
							group.Bind(admin.NotificationCenter.SaveChannel)
							group.Bind(admin.NotificationCenter.Deliveries)
							group.Bind(admin.NotificationCenter.Retry)
							group.Bind(admin.NotificationCenter.Templates)
							group.Bind(admin.NotificationCenter.MessageTemplates)
							group.Bind(admin.NotificationCenter.SaveMessageTemplate)
							group.Bind(admin.NotificationCenter.PreviewTemplate)
							group.Bind(admin.NotificationCenter.Simulate)
							group.Bind(admin.NotificationCenter.ChannelOptions)
						})
						group.Group("/open-api", func(group *ghttp.RouterGroup) {
							group.Bind(admin.OpenAPI.List)
							group.Bind(admin.OpenAPI.Options)
							group.Bind(admin.OpenAPI.Save)
							group.Bind(admin.OpenAPI.Delete)
							group.Bind(admin.OpenAPI.Tokens)
							group.Bind(admin.OpenAPI.SaveToken)
							group.Bind(admin.OpenAPI.RotateToken)
							group.Bind(admin.OpenAPI.DeleteToken)
						})
						group.Group("/auth", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Auth.GetAccessCodes)
							group.Bind(admin.Auth.UnlockScreen)
							group.Bind(admin.Role.FieldAccess)
						})
						group.Group("/agent-manager", func(group *ghttp.RouterGroup) {
							group.Bind(admin.AgentManager.RuntimeEnvironmentList)
							group.Bind(admin.AgentManager.RuntimeEnvironmentOptions)
							group.Bind(admin.AgentManager.RuntimeEnvironmentSave)
							group.Bind(admin.AgentManager.RuntimeEnvironmentStatus)
							group.Bind(admin.AgentManager.RuntimeEnvironmentDelete)
							group.Bind(admin.AgentManager.NodeList)
							group.Bind(admin.AgentManager.NodeApprove)
							group.Bind(admin.AgentManager.NodeStatus)
							group.Bind(admin.AgentManager.NodeDrain)
							group.Bind(admin.AgentManager.NodeDelete)
							group.Bind(admin.AgentManager.ConfigurationList)
							group.Bind(admin.AgentManager.ConfigurationSave)
							group.Bind(admin.AgentManager.ConfigurationStatus)
							group.Bind(admin.AgentManager.ConfigurationPackage)
							group.Bind(admin.AgentManager.ConfigurationPackageReadiness)
							group.Bind(admin.AgentManager.ConfigurationSecretTest)
							group.Bind(admin.AgentManager.CertificateAuthorityList)
							group.Bind(admin.AgentManager.CertificateAuthoritySave)
							group.Bind(admin.AgentManager.CertificateAuthorityStatus)
							group.Bind(admin.AgentManager.CertificateAuthorityDelete)
							group.Bind(admin.AgentManager.DiagnosticList)
							group.Bind(admin.AgentManager.ProfilingTargets)
							group.Bind(admin.AgentManager.ProfilingList)
							group.Bind(admin.AgentManager.ProfilingCollect)
							group.Bind(admin.AgentManager.ProfilingAnalysis)
							group.Bind(admin.AgentManager.ProfilingDownload)
							group.Bind(admin.AgentManager.ProfilingDelete)
							group.Bind(admin.AgentManager.ConnectionList)
						})

						group.Group("/deleted-data", func(group *ghttp.RouterGroup) {
							group.Bind(admin.DeletedData.List)
							group.Bind(admin.DeletedData.Preview)
							group.Bind(admin.DeletedData.Restore)
							group.Bind(admin.DeletedData.Purge)
						})

						group.Group("/user", func(group *ghttp.RouterGroup) {
							group.Bind(admin.User.GetUserInfo)
							group.Bind(admin.User.List)
							group.Bind(admin.User.Edit)
							group.Bind(admin.User.Delete)
							group.Bind(admin.User.SetStatus)
							group.Bind(admin.User.ResetPassword)
							group.Bind(admin.User.SetDept)
							group.Bind(admin.User.Lock)
							group.Bind(admin.User.Unlock)
							group.Bind(admin.User.ImportCSV)
							group.Bind(admin.User.ChangePassword)
							group.Bind(admin.User.MfaStatus)
							group.Bind(admin.User.MfaSetup)
							group.Bind(admin.User.MfaEnable)
							group.Bind(admin.User.MfaDisable)
							group.Bind(admin.User.MfaRecoveryCodes)
							group.Bind(admin.User.MfaReset)
							group.Bind(admin.User.GetProfile)
							group.Bind(admin.User.UpdateProfile)
							group.Bind(admin.User.GetNotificationPreferences)
							group.Bind(admin.User.UpdateNotificationPreferences)
							group.Bind(admin.User.GetPreferences)
							group.Bind(admin.User.UploadAvatar)
							group.Bind(admin.User.SetProfileAvatar)
							group.Bind(admin.User.SavePreferences)
						})

						group.Group("/menu", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Menu.GetAllMenus)
						})
						// 菜单结构只由平台维护，租户菜单来自套餐同步
						group.Group("/menu", func(group *ghttp.RouterGroup) {
							group.Middleware(middleware.PlatformOnly)
							group.Bind(admin.Menu.List)
							group.Bind(admin.Menu.Edit)
							group.Bind(admin.Menu.Delete)
							group.Bind(admin.Menu.SetStatus)
							group.Bind(admin.Menu.Sort)
						})

						group.Bind(admin.IdentitySource.List)
						group.Bind(admin.IdentitySource.Detail)
						group.Bind(admin.IdentitySource.Metadata)
						group.Bind(admin.IdentitySource.Save)
						group.Bind(admin.IdentitySource.Delete)
						group.Bind(admin.IdentitySource.Status)
						group.Bind(admin.IdentitySource.Test)
						group.Bind(admin.IdentitySource.Preview)
						group.Bind(admin.IdentitySource.Apply)
						group.Bind(admin.Dept.Members)
						group.Bind(admin.Dept.MemberPrimary)
						group.Bind(admin.Dept.MemberAssociate)
						group.Bind(admin.IdentitySource.OrganizationUnits)
						group.Bind(admin.IdentitySource.Accounts)
						group.Bind(admin.IdentitySource.Bind)
						group.Bind(admin.IdentitySource.Revoke)
						group.Bind(admin.IdentitySource.Runs)
						group.Bind(admin.IdentitySource.Items)
						group.Group("/dept", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Dept.List)

							group.Bind(admin.Dept.Edit)
							group.Bind(admin.Dept.Delete)
							group.Bind(admin.Dept.SetStatus)
						})

						group.Group("/post", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Post.List)
							group.Bind(admin.Post.Edit)
							group.Bind(admin.Post.Delete)
							group.Bind(admin.Post.SetStatus)
						})

						group.Group("/role", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Role.List)
							group.Bind(admin.Role.Delete)
							group.Bind(admin.Role.SetStatus)
							group.Bind(admin.Role.AddMembers)
							group.Bind(admin.Role.RemoveMembers)
							group.Bind(admin.Role.Workspace)
							group.Bind(admin.Role.ScopePreview)
							group.Bind(admin.Role.SavePermissions)
						})
						// 字典管理
						group.Group("/dict-type", func(group *ghttp.RouterGroup) {
							group.Bind(admin.DictType.List)
							group.Bind(admin.DictType.Edit)
							group.Bind(admin.DictType.Delete)
							group.Bind(admin.DictType.SetStatus)
							group.Bind(admin.DictType.Export)
							group.Bind(admin.DictType.Import)
						})
						group.Group("/dict-data", func(group *ghttp.RouterGroup) {
							group.Bind(admin.DictData.List)
							group.Bind(admin.DictData.Edit)
							group.Bind(admin.DictData.Delete)
							group.Bind(admin.DictData.SetStatus)
							group.Bind(admin.DictData.Options)
						})
						// 系统配置
						group.Group("/config", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Config.Settings)
							group.Bind(admin.Config.Save)
							group.Bind(admin.Config.Changes)
						})

						group.Group("/config-center", func(group *ghttp.RouterGroup) {
							group.Bind(admin.ConfigCenter.AppList)
							group.Bind(admin.ConfigCenter.AppSave)
							group.Bind(admin.ConfigCenter.AppDelete)
							group.Bind(admin.ConfigCenter.AppStatus)
							group.Bind(admin.ConfigCenter.EnvironmentList)
							group.Bind(admin.ConfigCenter.EnvironmentSave)
							group.Bind(admin.ConfigCenter.EnvironmentDelete)
							group.Bind(admin.ConfigCenter.ClusterList)
							group.Bind(admin.ConfigCenter.ClusterSave)
							group.Bind(admin.ConfigCenter.ClusterDelete)
							group.Bind(admin.ConfigCenter.NamespaceList)
							group.Bind(admin.ConfigCenter.NamespaceSave)
							group.Bind(admin.ConfigCenter.NamespaceDelete)
							group.Bind(admin.ConfigCenter.NamespaceLinkList)
							group.Bind(admin.ConfigCenter.PublicNamespaceList)
							group.Bind(admin.ConfigCenter.NamespaceLinkSave)
							group.Bind(admin.ConfigCenter.NamespaceLinkDelete)
							group.Bind(admin.ConfigCenter.ItemList)
							group.Bind(admin.ConfigCenter.ItemSave)
							group.Bind(admin.ConfigCenter.ItemDelete)
							group.Bind(admin.ConfigCenter.ItemStatus)
							group.Bind(admin.ConfigCenter.ItemSyncTargetList)
							group.Bind(admin.ConfigCenter.ItemSync)
							group.Bind(admin.ConfigCenter.ItemImport)
							group.Bind(admin.ConfigCenter.ItemExport)
							group.Bind(admin.ConfigCenter.Search)
							group.Bind(admin.ConfigCenter.ReleaseList)
							group.Bind(admin.ConfigCenter.ReleaseDetail)
							group.Bind(admin.ConfigCenter.Publish)
							group.Bind(admin.ConfigCenter.Review)
							group.Bind(admin.ConfigCenter.Rollback)
							group.Bind(admin.ConfigCenter.StopGray)
							group.Bind(admin.ConfigCenter.InstanceList)
						})
						// 导出任务
						group.Group("/export-task", func(group *ghttp.RouterGroup) {
							group.Bind(admin.ExportTask.Create)
							group.Bind(admin.ExportTask.List)
							group.Bind(admin.ExportTask.Detail)
							group.Bind(admin.ExportTask.Cancel)
							group.Bind(admin.ExportTask.Retry)
							group.Bind(admin.ExportTask.Download)
						})
						// 业务队列统一运维
						group.Group("/queue", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Queue.Overview)
							group.Bind(admin.Queue.List)
							group.Bind(admin.Queue.Retry)
							group.Bind(admin.Queue.Cancel)
						})
						// 日志外发
						group.Group("/log-forward", func(group *ghttp.RouterGroup) {
							group.Bind(admin.LogForward.List)
							group.Bind(admin.LogForward.Save)
							group.Bind(admin.LogForward.Status)
							group.Bind(admin.LogForward.Delete)
							group.Bind(admin.LogForward.Test)
							group.Bind(admin.LogForward.Resend)
							group.Bind(admin.LogForward.Backlog)
							group.Bind(admin.LogForward.Notices)
						})
						// 列表导出：把当前页或勾选的行生成 CSV、XLSX 文件，所有登录用户都能用
						group.Group("/table-export", func(group *ghttp.RouterGroup) {
							group.Bind(admin.TableExport.File)
						})
						// 系统监控 → 性能诊断：按需采集 Server 实例的性能剖析，只有平台能用
						group.Group("/profiling", func(group *ghttp.RouterGroup) {
							group.Middleware(middleware.PlatformOnly)
							group.Bind(admin.ServerProfiling.Targets)
							group.Bind(admin.ServerProfiling.List)
							group.Bind(admin.ServerProfiling.Collect)
							group.Bind(admin.ServerProfiling.Analysis)
							group.Bind(admin.ServerProfiling.Download)
							group.Bind(admin.ServerProfiling.Delete)
						})
						// 操作日志
						group.Group("/oper-log", func(group *ghttp.RouterGroup) {
							group.Bind(admin.OperLog.List)
							group.Bind(admin.OperLog.Modules)
							group.Bind(admin.OperLog.TenantActivities)
							group.Bind(admin.OperLog.Delete)
							group.Bind(admin.OperLog.Clean)
						})
						// 登录日志
						group.Group("/login-log", func(group *ghttp.RouterGroup) {
							group.Bind(admin.LoginLog.List)
							group.Bind(admin.LoginLog.Delete)
							group.Bind(admin.LoginLog.Clean)
						})
						// 文件管理
						group.Group("/attachment", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Attachment.List)
							group.Bind(admin.Attachment.Usage)
							group.Bind(admin.Attachment.SignUrl)
							group.Bind(admin.Attachment.References)
							group.Bind(admin.Attachment.Delete)
							group.Bind(admin.Attachment.Upload)
							group.Bind(admin.Attachment.ChunkBegin)
							group.Bind(admin.Attachment.ChunkUpload)
							group.Bind(admin.Attachment.ChunkMerge)
							group.Bind(admin.Attachment.ChunkProgress)
							group.Bind(admin.Attachment.ChunkCancel)
							group.Bind(admin.Attachment.Rename)
							group.Bind(admin.Attachment.DownloadArchive)
						})
						// 图库：平台租户的图片作为平台内置图片供所有租户只读使用。
						group.Group("/gallery", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Gallery.List)
							group.Bind(admin.Gallery.Create)
							group.Bind(admin.Gallery.Update)
							group.Bind(admin.Gallery.Delete)
						})
						// 锁屏背景：所有登录用户都能读取，锁屏期间也要用。
						group.Group("/lock-screen", func(group *ghttp.RouterGroup) {
							group.Bind(admin.LockScreen.Background)
							group.Bind(admin.LockScreen.Images)
							group.Bind(admin.LockScreen.Preferences)
							group.Bind(admin.LockScreen.SavePreferences)
						})
						// 定时任务
						// 加密主密钥只属于平台。
						group.Group("/encryption", func(group *ghttp.RouterGroup) {
							group.Middleware(middleware.PlatformOnly)
							group.Bind(admin.Encryption.Status)
							group.Bind(admin.Encryption.Save)
							group.Bind(admin.Encryption.GenerateLocalKey)
							group.Bind(admin.Encryption.Rewrap)
							group.Bind(admin.Encryption.HistoryRemove)
						})
						// 存储配置只属于平台。
						group.Group("/storage-config", func(group *ghttp.RouterGroup) {
							group.Middleware(middleware.PlatformOnly)
							group.Bind(admin.StorageConfig.List)
							group.Bind(admin.StorageConfig.Edit)
							group.Bind(admin.StorageConfig.SetDefault)
							group.Bind(admin.StorageConfig.Delete)
							group.Bind(admin.StorageConfig.Test)
							group.Bind(admin.StorageConfig.Usage)
							group.Bind(admin.StorageConfig.Migrate)
							group.Bind(admin.StorageConfig.Migrations)
							group.Bind(admin.StorageConfig.StopMigration)
						})
						group.Group("/cron", func(group *ghttp.RouterGroup) {
							group.Middleware(middleware.PlatformOnly)
							group.Bind(admin.Cron.List)
							group.Bind(admin.Cron.Edit)
							group.Bind(admin.Cron.Delete)
							group.Bind(admin.Cron.SetStatus)
							group.Bind(admin.Cron.RunNow)
							group.Bind(admin.Cron.LogList)
							group.Bind(admin.Cron.LogDetail)
							group.Bind(admin.Cron.LogRetry)
							group.Bind(admin.Cron.LogConfirm)
							group.Bind(admin.Cron.Handlers)
							group.Bind(admin.Cron.Preview)
							group.Bind(admin.Cron.LogClear)
						})
						// 分布式任务中心
						group.Group("/job-center", func(group *ghttp.RouterGroup) {
							group.Bind(admin.JobCenter.Overview)
							group.Bind(admin.JobCenter.TaskEnvironmentOptions)
							group.Bind(admin.JobCenter.TaskAgentConfigurationList)
							group.Bind(admin.JobCenter.TaskAgentConfigurationSave)
							group.Bind(admin.JobCenter.TaskAgentConfigurationStatus)
							group.Bind(admin.JobCenter.JobList)
							group.Bind(admin.JobCenter.JobOptions)
							group.Bind(admin.JobCenter.JobDetail)
							group.Bind(admin.JobCenter.JobSave)
							group.Bind(admin.JobCenter.JobDelete)
							group.Bind(admin.JobCenter.JobStatus)
							group.Bind(admin.JobCenter.JobTrigger)
							group.Bind(admin.JobCenter.ExecutionList)
							group.Bind(admin.JobCenter.ExecutionDetail)
							group.Bind(admin.JobCenter.ExecutionShardAttempts)
							group.Bind(admin.JobCenter.ExecutionShardResult)
							group.Bind(admin.JobCenter.ExecutionCancel)
							group.Bind(admin.JobCenter.ExecutionRetry)
							group.Bind(admin.JobCenter.ExecutionLogs)
							group.Bind(admin.JobCenter.ExecutionLogStream)
							group.Bind(admin.JobCenter.AlertRuleList)
							group.Bind(admin.JobCenter.AlertRuleSave)
							group.Bind(admin.JobCenter.AlertRuleDelete)
							group.Bind(admin.JobCenter.AlertRuleStatus)
							group.Bind(admin.JobCenter.AlertEventList)
							group.Bind(admin.JobCenter.AlertEventRetry)
							group.Bind(admin.JobCenter.AlertEventCancel)
						})
						// 通知公告
						group.Group("/notice", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Notice.List)
							group.Bind(admin.Notice.Edit)
							group.Bind(admin.Notice.Delete)
							group.Bind(admin.Notice.SetStatus)
							group.Bind(admin.Notice.InboxList)
							group.Bind(admin.Notice.InboxDetail)
							group.Bind(admin.Notice.MarkReadBatch)
							group.Bind(admin.Notice.MarkRead)
							group.Bind(admin.Notice.MarkAllRead)
							group.Bind(admin.Notice.Dismiss)
							group.Bind(admin.Notice.Clear)
							group.Bind(admin.Notice.Stream)
						})
						// 会员管理
						group.Group("/member", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Member.List)
							group.Bind(admin.Member.OAuthHealth)
							group.Bind(admin.Member.OAuthRetryRevoke)
							group.Bind(admin.Member.OAuthList)
							group.Bind(admin.Member.OAuthSave)
							group.Bind(admin.Member.OAuthPlatformList)
							group.Bind(admin.Member.OAuthPlatformSave)
							group.Bind(admin.Member.OAuthAvailable)
							group.Bind(admin.Member.OAuthGrant)
							group.Bind(admin.Member.OAuthSMSConfig)
							group.Bind(admin.Member.OAuthSMSSave)

							group.Bind(admin.Member.Edit)
							group.Bind(admin.Member.UploadAvatar)
							group.Bind(admin.Member.Delete)
							group.Bind(admin.Member.SetStatus)
							group.Bind(admin.Member.ResetPassword)
							group.Bind(admin.Member.ResetMfa)
							group.Bind(admin.Member.ImportCSV)
							group.Bind(admin.Member.LevelList)
							group.Bind(admin.Member.LevelEdit)
							group.Bind(admin.Member.LevelDelete)
							group.Bind(admin.Member.LevelStatus)
							group.Bind(admin.Member.AdjustPoints)
							group.Bind(admin.Member.PointsLogList)
							group.Bind(admin.Member.LoginLogList)
							group.Bind(admin.Member.SetGroup)
							group.Bind(admin.Member.GroupList)
							group.Bind(admin.Member.GroupSave)
							group.Bind(admin.Member.GroupDelete)
							group.Bind(admin.Member.GroupStatus)
							group.Bind(admin.Member.MenuList)
							group.Bind(admin.Member.MenuSave)
							group.Bind(admin.Member.MenuDelete)
							group.Bind(admin.Member.MenuStatus)
							group.Bind(admin.Member.BalanceAdjust)
							group.Bind(admin.Member.BalanceLogList)
							group.Bind(admin.Member.CheckinList)
							group.Bind(admin.Member.NoticeList)
							group.Bind(admin.Member.NoticeSave)
							group.Bind(admin.Member.NoticeDelete)
							group.Bind(admin.Member.NoticeStatus)
							group.Bind(admin.Member.NoticeRecipientList)
						})
						// 内容管理
						group.Group("/cms", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Cms.ArticleList)
							group.Bind(admin.Cms.ArticleEdit)
							group.Bind(admin.Cms.ArticleDelete)
							group.Bind(admin.Cms.ArticleStatus)
							group.Bind(admin.Cms.SiteGet)
							group.Bind(admin.Cms.SiteAppearance)
							group.Bind(admin.Cms.SiteSeo)
							group.Bind(admin.Cms.SiteSection)
							group.Bind(admin.Cms.DocumentCategoryList)
							group.Bind(admin.Cms.DocumentCategorySave)
							group.Bind(admin.Cms.DocumentCategoryDelete)
							group.Bind(admin.Cms.DocumentCategoryStatus)
							group.Bind(admin.Cms.DocumentList)
							group.Bind(admin.Cms.DocumentSave)
							group.Bind(admin.Cms.DocumentDelete)
							group.Bind(admin.Cms.DocumentStatus)
						})
						// 短信中心
						group.Group("/sms", func(group *ghttp.RouterGroup) {
							group.Bind(admin.SMS.TemplateList)
							group.Bind(admin.SMS.TemplateSave)
							group.Bind(admin.SMS.TemplateDelete)
							group.Bind(admin.SMS.TemplateStatus)
							group.Bind(admin.SMS.Preview)
							group.Bind(admin.SMS.Send)
							group.Bind(admin.SMS.LogList)
						})
						// 系统监控
						group.Group("/monitor", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Monitor.GetServerInfo)
							group.Bind(admin.Monitor.Overview)
							group.Bind(admin.Monitor.RequestTrend)
							group.Bind(admin.Monitor.RequestModules)
							group.Bind(admin.Monitor.SlowRoutes)
							group.Bind(admin.Monitor.HostTrend)
							group.Bind(admin.Monitor.AlertRuleList)
							group.Bind(admin.Monitor.AlertRuleSave)
							group.Bind(admin.Monitor.AlertRuleDelete)
							group.Bind(admin.Monitor.AlertRuleStatus)
							group.Bind(admin.Monitor.AlertRuleSilence)
							group.Bind(admin.Monitor.AlertChannelTest)
							group.Bind(admin.Monitor.AlertIncidentList)
							group.Bind(admin.Monitor.AlertIncidentDetail)
							group.Bind(admin.Monitor.AlertIncidentAcknowledge)
							group.Bind(admin.Monitor.AlertIncidentResolve)
						})
						// 我的套餐：普通租户查看本租户套餐、订单并申请续费（平台租户调用时服务端拒绝）
						group.Group("/subscription", func(group *ghttp.RouterGroup) {
							group.Bind(admin.TenantSubscription.Overview)
							group.Bind(admin.TenantSubscription.OrderList)
							group.Bind(admin.TenantSubscription.Renew)
							group.Bind(admin.TenantSubscription.OrderCancel)
						})
						// 数据导出：普通租户导出本租户的全部数据和附件（平台租户调用时服务端拒绝）
						group.Group("/data-export", func(group *ghttp.RouterGroup) {
							group.Bind(admin.TenantDataExport.List)
							group.Bind(admin.TenantDataExport.Create)
							group.Bind(admin.TenantDataExport.Download)
						})
						// 系统管理扩展状态页
						group.Group("/system", func(group *ghttp.RouterGroup) {
						})
						for _, route := range admin.GeneratedRoutes() {
							route := route
							group.Group(route.Prefix, func(group *ghttp.RouterGroup) {
								for _, handler := range route.Handlers {
									group.Bind(handler)
								}
							})
						}
						// 平台控制面
						group.Group("/platform", func(group *ghttp.RouterGroup) {
							group.Middleware(middleware.PlatformOnly)
							group.Group("/agent-manager", func(group *ghttp.RouterGroup) {
								group.Bind(admin.AgentManager.PlatformTenantOptions)
								group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentList)
								group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentSave)
								group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentStatus)
								group.Bind(admin.AgentManager.PlatformRuntimeEnvironmentDelete)
								group.Bind(admin.AgentManager.PlatformGatewayCertificateStatus)
								group.Bind(admin.AgentManager.PlatformGatewayCertificateSave)
							})
							group.Group("/gen", func(group *ghttp.RouterGroup) {
								group.Middleware(middleware.DevToolsOutsideProduction)
								group.Bind(admin.Gen.TableList)
								group.Bind(admin.Gen.ColumnList)
								group.Bind(admin.Gen.CreateTable)
								group.Bind(admin.Gen.List)
								group.Bind(admin.Gen.Detail)
								group.Bind(admin.Gen.Edit)
								group.Bind(admin.Gen.Delete)
								group.Bind(admin.Gen.SyncColumns)
								group.Bind(admin.Gen.Preview)
								group.Bind(admin.Gen.Execute)
								group.Bind(admin.Gen.Selects)
							})
							group.Group("/package", func(group *ghttp.RouterGroup) {
								group.Bind(admin.TenantPackage.List)
								group.Bind(admin.TenantPackage.Detail)
								group.Bind(admin.TenantPackage.Edit)
								group.Bind(admin.TenantPackage.Delete)
								group.Bind(admin.TenantPackage.SetStatus)
								group.Bind(admin.TenantPackage.SyncPreview)
								group.Bind(admin.TenantPackage.Sync)
							})
							group.Group("/tenant", func(group *ghttp.RouterGroup) {
								group.Bind(admin.Tenant.List)
								group.Bind(admin.Tenant.Detail)
								group.Bind(admin.Tenant.Edit)
								group.Bind(admin.Tenant.Delete)
								group.Bind(admin.Tenant.SetStatus)
								group.Bind(admin.Tenant.QuotaEdit)
								group.Bind(admin.Tenant.Stats)
								group.Bind(admin.Tenant.Renew)
								group.Bind(admin.Tenant.RenewRecords)
								group.Bind(admin.Tenant.Admins)
								group.Bind(admin.Tenant.ResetAdminPassword)
							})
							group.Group("/commerce", func(group *ghttp.RouterGroup) {
								group.Bind(admin.Commerce.OrderList)
								group.Bind(admin.Commerce.OrderCreate)
								group.Bind(admin.Commerce.OrderPay)
								group.Bind(admin.Commerce.OrderClose)
								group.Bind(admin.Commerce.PaymentList)
								group.Bind(admin.Commerce.PaymentChannelList)
								group.Bind(admin.Commerce.PaymentConfig)
								group.Bind(admin.Commerce.PaymentConfigSave)
								group.Bind(admin.Commerce.RefundList)
								group.Bind(admin.Commerce.RefundCreate)
								group.Bind(admin.Commerce.InvoiceList)
								group.Bind(admin.Commerce.InvoiceApply)
								group.Bind(admin.Commerce.InvoiceStatus)
								group.Bind(admin.Commerce.ContractList)
								group.Bind(admin.Commerce.ContractSave)
								group.Bind(admin.Commerce.ContractStatus)
							})
							group.Group("/backup", func(group *ghttp.RouterGroup) {
								group.Bind(admin.TenantBackup.List)
								group.Bind(admin.TenantBackup.Export)
								group.Bind(admin.TenantBackup.Restore)
								group.Bind(admin.TenantBackup.Download)
							})
						})
						// Dashboard
						group.Group("/dashboard", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Dashboard.GetStats)
						})
						// 在线用户
						group.Group("/online", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Online.List)
							group.Bind(admin.Online.Kick)
						})
					})
				})
			})

			systemconfig.Config().StartRuntimeRefresh(ctx)
			monitorservice.MonitorTelemetry().Start(ctx)
			systemidentity.IdentitySource().Start(ctx)
			notificationservice.NotificationCenter().Start(ctx)
			memberservice.MemberAuth().StartWorker(ctx)
			commerceservice.Commerce().StartRefundReconciler(ctx)
			tenantbackup.TenantBackup().Start(ctx)
			flowService.FlowCenter().Start(ctx)
			logforwardservice.Start(ctx)
			// 按需采集性能剖析：领取发给本实例的采集请求，定期清理过期的诊断文件。
			diagnostics.StartServer(ctx)

			// 启动定时任务引擎
			if err := cronservice.CronEngine().Start(ctx); err != nil {
				g.Log().Warningf(ctx, "启动定时任务引擎失败 error=%s", safelog.DiagnosticError(err))
			}
			if err := jobcenterService.JobCenter().Start(ctx); err != nil {
				g.Log().Errorf(ctx, "启动任务中心失败 error=%s", safelog.DiagnosticError(err))
				return err
			}
			if err := agentmanagerService.AgentManager().RegisterProvider(agentmanagerService.NewTaskProvider(jobcenterService.JobCenter())); err != nil {
				g.Log().Errorf(ctx, "注册 Task Agent Provider 失败 error=%s", safelog.DiagnosticError(err))
				return err
			}
			if err := agentmanagerService.AgentManager().Start(ctx); err != nil {
				g.Log().Errorf(ctx, "启动 Agent Manager 失败 error=%s", safelog.DiagnosticError(err))
				return err
			}

			s.Run()
			return nil
		},
	}
)

// bindSecurityHeaders 用 HookBeforeServe 钩子给所有响应加安全头：静态文件（前端资源、/admin/ 入口页）
// 不经过 s.Use 注册的中间件，钩子对静态文件和接口同样生效。
func bindSecurityHeaders(s *ghttp.Server) {
	s.BindHookHandler("/*", ghttp.HookBeforeServe, middleware.SecurityHeaders)
}

func bindFrontendRoutes(s *ghttp.Server, portalRoot, adminRoot string) {
	s.SetServerRoot(portalRoot)
	s.AddStaticPath("/admin", adminRoot)
	s.SetIndexFolder(false)
	// Portal and admin are separate product entrypoints. A missing portal is a
	// deployment error and must not silently redirect members into admin login.
	serveRoot := func(r *ghttp.Request) {
		if !serveFrontendIndex(r, portalRoot) {
			r.Response.WriteStatus(http.StatusNotFound)
		}
	}
	s.BindHandler("GET:/", serveRoot)
	s.BindHandler("HEAD:/", serveRoot)
	s.BindStatusHandler(http.StatusNotFound, func(r *ghttp.Request) {
		serveFrontendFallback(r, portalRoot, adminRoot)
	})
}

// frontendAssetExtensions 是构建产物里静态资源的扩展名。缺失的资源返回 404，不回退成入口页：
// 部署后旧页面请求已删除的分包时，浏览器才能按加载失败处理，而不是把 HTML 当脚本执行出错。
var frontendAssetExtensions = map[string]bool{
	".js": true, ".mjs": true, ".css": true, ".map": true, ".json": true, ".wasm": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".ico": true,
	".woff": true, ".woff2": true, ".ttf": true,
}

// serveFrontendFallback 处理没有匹配到路由和静态文件的请求（404 状态处理，在全局中间件之后执行）。
// 接口路径保留 ResponseHandler 写好的 JSON 404，站点文件保留处理器写好的 404；缺失的静态资源返回 404；
// 其余是前端路由，返回对应入口页。
func serveFrontendFallback(r *ghttp.Request, portalRoot, adminRoot string) {
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/") || isSiteFilePath(path) {
		return
	}
	if frontendAssetExtensions[strings.ToLower(gfile.Ext(path))] {
		r.Response.ClearBuffer()
		r.Response.Header().Set("Content-Type", "text/plain; charset=utf-8")
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	root := portalRoot
	if path == "/admin" || strings.HasPrefix(path, "/admin/") {
		root = adminRoot
	}
	if !serveFrontendIndex(r, root) {
		r.Response.WriteStatus(http.StatusNotFound)
	}
}

// serveFrontendIndex 按 HTML 返回入口页。先清掉中间件已经写入的内容和响应类型（404 时 ResponseHandler 写的 JSON 信封），
// 入口页不缓存，部署后浏览器总能拿到引用新资源的入口；入口页带 CSP（含页面内联脚本的哈希）。
func serveFrontendIndex(r *ghttp.Request, root string) bool {
	indexPath := gfile.Join(root, "index.html")
	var page []byte
	switch {
	case gres.Contains(indexPath):
		page = gres.GetContent(indexPath)
	case gfile.Exists(indexPath):
		page = gfile.GetBytes(indexPath)
	default:
		return false
	}
	r.Response.ClearBuffer()
	r.Response.Header().Del("Content-Type")
	r.Response.Header().Set("Cache-Control", "no-cache")
	middleware.SetPageContentSecurityPolicy(r, page)
	r.Response.ServeFile(indexPath)
	return true
}
