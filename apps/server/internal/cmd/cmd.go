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

	admin "vogo/internal/controller/admin"
	agentController "vogo/internal/controller/admin/agent"
	dataIntegrationController "vogo/internal/controller/admin/data"
	strategyController "vogo/internal/controller/admin/strategy"
	"vogo/internal/middleware"
	"vogo/internal/service"
	"vogo/utility"
)

var (
	Main = gcmd.Command{
		Name:  "main",
		Usage: "main",
		Brief: "Vogo 后台管理系统",
		Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
			if nodeID, err := utility.InitSnowflakeWithDBLease(ctx); err != nil {
				return err
			} else {
				g.Log().Infof(ctx, "Snowflake nodeId 租约已获取: %d", nodeID)
			}

			s := g.Server()
			s.SetDumpRouterMap(false)
			if err := service.DataIntegrationAgent().ConfigureServerTLS(ctx, s); err != nil {
				g.Log().Warningf(ctx, "配置 agent mTLS 失败: %v", err)
			}
			s.SetServerRoot("resource/public/portal")
			s.AddStaticPath("/admin", "resource/public/admin")
			s.SetIndexFolder(false)
			s.BindStatusHandler(http.StatusNotFound, serveFrontendFallback)

			if err := service.Config().ApplyRuntime(ctx); err != nil {
				g.Log().Warningf(ctx, "应用系统运行配置失败: %v", err)
			}

			uploadPath := service.Config().RuntimeString(ctx, "upload.localPath", "upload.localPath", "./resource/upload")
			uploadPrefix := strings.TrimRight(service.Config().RuntimeString(ctx, "upload.publicPrefix", "upload.publicPrefix", "/api/v1/upload"), "/")
			if err := gfile.Mkdir(uploadPath); err != nil {
				g.Log().Warningf(ctx, "创建上传目录失败: %v", err)
			} else {
				s.AddStaticPath(uploadPrefix, uploadPath)
			}

			// 全局中间件
			s.Use(middleware.CORS)
			s.Use(middleware.ResponseHandler)

			// API v1 路由。官网公开接口直接挂在 /api/v1，后台接口挂在 /api/v1/admin。
			s.Group("/api/v1", func(group *ghttp.RouterGroup) {
				group.GET("/health", func(r *ghttp.Request) {
					r.Response.WriteJson(g.Map{"status": "ok"})
				})
				group.Group("/tenant", func(group *ghttp.RouterGroup) {
					group.Bind(admin.TenantPublic.Config)
				})
				group.Group("/payment", func(group *ghttp.RouterGroup) {
					group.Bind(admin.Commerce.PaymentCallback)
					group.Bind(admin.Commerce.AlipayCallback)
					group.Bind(admin.Commerce.WechatPayCallback)
				})
				group.Bind(admin.Portal.SiteConfig)
				group.Bind(admin.Portal.Home)
				group.Bind(admin.Portal.ArticleList)
				group.Bind(admin.Portal.ArticleDetail)
				group.Bind(admin.Portal.MemberRegister)
				group.Bind(admin.Portal.MemberLogin)
				group.Bind(admin.Portal.MemberProfile)
				group.Group("/data-integration", func(group *ghttp.RouterGroup) {
					group.Bind(dataIntegrationController.DataIntegration.Ingest)
					group.Bind(dataIntegrationController.DataIntegration.AgentEnroll)
				})
				group.GET("/data-integration/agent/ws", service.DataIntegrationAgent().ServeWebSocket)

				// 后台管理路由
				group.Group("/admin", func(group *ghttp.RouterGroup) {
					// 认证路由（无需登录）
					group.Group("/auth", func(group *ghttp.RouterGroup) {
						group.Bind(admin.Auth.Login)
						group.Bind(admin.Auth.RefreshToken)
						group.Bind(admin.Auth.Logout)
					})

					// 需要登录的路由
					group.Group("/", func(group *ghttp.RouterGroup) {
						group.Middleware(middleware.AdminAuth)
						group.Middleware(middleware.TenantResolver)
						group.Middleware(middleware.MaintenanceGuard)
						group.Middleware(middleware.SecurityGuard)
						group.Middleware(middleware.ForcePasswordChange)
						group.Middleware(middleware.Permission)
						group.Middleware(middleware.OperLog)

						group.Group("/auth", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Auth.GetAccessCodes)
						})

						group.Group("/user", func(group *ghttp.RouterGroup) {
							group.Bind(admin.User.GetUserInfo)
							group.Bind(admin.User.List)
							group.Bind(admin.User.Edit)
							group.Bind(admin.User.Delete)
							group.Bind(admin.User.SetStatus)
							group.Bind(admin.User.ResetPassword)
							group.Bind(admin.User.ChangePassword)
						})

						group.Group("/menu", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Menu.GetAllMenus)
							group.Bind(admin.Menu.List)
							group.Bind(admin.Menu.Edit)
							group.Bind(admin.Menu.Delete)
						})

						group.Group("/dept", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Dept.List)
							group.Bind(admin.Dept.Edit)
							group.Bind(admin.Dept.Delete)
						})

						group.Group("/post", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Post.List)
							group.Bind(admin.Post.Edit)
							group.Bind(admin.Post.Delete)
							group.Bind(admin.Post.SetStatus)
						})

						group.Group("/role", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Role.List)
							group.Bind(admin.Role.Edit)
							group.Bind(admin.Role.Delete)
							group.Bind(admin.Role.SetStatus)
							group.Bind(admin.Role.GetMenuIds)
						})

						// 字典管理
						group.Group("/dict-type", func(group *ghttp.RouterGroup) {
							group.Bind(admin.DictType.List)
							group.Bind(admin.DictType.Edit)
							group.Bind(admin.DictType.Delete)
							group.Bind(admin.DictType.SetStatus)
						})
						group.Group("/dict-data", func(group *ghttp.RouterGroup) {
							group.Bind(admin.DictData.List)
							group.Bind(admin.DictData.Edit)
							group.Bind(admin.DictData.Delete)
							group.Bind(admin.DictData.SetStatus)
							group.Bind(admin.DictData.GetByType)
						})
						// 系统配置
						group.Group("/config", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Config.List)
							group.Bind(admin.Config.Edit)
							group.Bind(admin.Config.Delete)
							group.Bind(admin.Config.GetByKey)
						})
						// 应用配置
						group.Group("/app-config", func(group *ghttp.RouterGroup) {
							group.Bind(admin.AppConfig.List)
							group.Bind(admin.AppConfig.Edit)
							group.Bind(admin.AppConfig.Delete)
							group.Bind(admin.AppConfig.GetByKey)
						})
						// 操作日志
						group.Group("/oper-log", func(group *ghttp.RouterGroup) {
							group.Bind(admin.OperLog.List)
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
							group.Bind(admin.Attachment.SignUrl)
							group.Bind(admin.Attachment.Delete)
							group.Bind(admin.Attachment.Upload)
						})
						// 应用管理
						group.Group("/app", func(group *ghttp.RouterGroup) {
							group.Bind(admin.App.List)
							group.Bind(admin.App.Edit)
							group.Bind(admin.App.Delete)
							group.Bind(admin.App.Status)
						})
						// 定时任务
						group.Group("/cron", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Cron.List)
							group.Bind(admin.Cron.Edit)
							group.Bind(admin.Cron.Delete)
							group.Bind(admin.Cron.SetStatus)
						})
						// 通知公告
						group.Group("/notice", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Notice.List)
							group.Bind(admin.Notice.Edit)
							group.Bind(admin.Notice.Delete)
							group.Bind(admin.Notice.SetStatus)
						})
						// 数据集成
						group.Group("/data-integration", func(group *ghttp.RouterGroup) {
							group.Bind(dataIntegrationController.DataIntegration.DataSourceList)
							group.Bind(dataIntegrationController.DataIntegration.DataSourceEdit)
							group.Bind(dataIntegrationController.DataIntegration.DataSourceDelete)
							group.Bind(dataIntegrationController.DataIntegration.DataSourceStatus)
							group.Bind(dataIntegrationController.DataIntegration.DataSourceTest)
							group.Bind(dataIntegrationController.DataIntegration.CleanTaskList)
							group.Bind(dataIntegrationController.DataIntegration.CleanTaskEdit)
							group.Bind(dataIntegrationController.DataIntegration.CleanTaskDelete)
							group.Bind(dataIntegrationController.DataIntegration.CleanTaskStatus)
							group.Bind(dataIntegrationController.DataIntegration.CleanTaskTest)
							group.Bind(dataIntegrationController.DataIntegration.CleanTaskSample)
							group.Bind(dataIntegrationController.DataIntegration.SinkList)
							group.Bind(dataIntegrationController.DataIntegration.SinkEdit)
							group.Bind(dataIntegrationController.DataIntegration.SinkDelete)
							group.Bind(dataIntegrationController.DataIntegration.SinkStatus)
							group.Bind(dataIntegrationController.DataIntegration.SinkTest)
							group.Bind(dataIntegrationController.DataIntegration.FieldTemplateList)
							group.Bind(dataIntegrationController.DataIntegration.FieldTemplateEdit)
							group.Bind(dataIntegrationController.DataIntegration.FieldTemplateDelete)
							group.Bind(dataIntegrationController.DataIntegration.FieldTemplateStatus)
						})
						// Agent 管理
						group.Group("/agent", func(group *ghttp.RouterGroup) {
							group.Bind(agentController.Agent.List)
							group.Bind(agentController.Agent.Approve)
							group.Bind(agentController.Agent.Dispatch)
							group.Bind(agentController.Agent.Reject)
							group.Bind(agentController.Agent.FieldList)
							group.Bind(agentController.Agent.TaskList)
							group.Bind(agentController.Agent.ShardList)
						})
						// 策略引擎
						group.Group("/strategy", func(group *ghttp.RouterGroup) {
							group.Bind(strategyController.Strategy.SetList)
							group.Bind(strategyController.Strategy.SetEdit)
							group.Bind(strategyController.Strategy.SetDelete)
							group.Bind(strategyController.Strategy.SetStatus)
							group.Bind(strategyController.Strategy.List)
							group.Bind(strategyController.Strategy.Edit)
							group.Bind(strategyController.Strategy.Delete)
							group.Bind(strategyController.Strategy.Status)
							group.Bind(strategyController.Strategy.Test)
							group.Bind(strategyController.Strategy.EventSchemaList)
							group.Bind(strategyController.Strategy.EventSchemaEdit)
							group.Bind(strategyController.Strategy.EventSchemaDelete)
							group.Bind(strategyController.Strategy.EventSchemaStatus)
							group.Bind(strategyController.Strategy.ActionList)
							group.Bind(strategyController.Strategy.ActionEdit)
							group.Bind(strategyController.Strategy.ActionDelete)
							group.Bind(strategyController.Strategy.ActionStatus)
							group.Bind(strategyController.Strategy.LogList)
							group.Bind(strategyController.Strategy.IngestLogList)
							group.Bind(strategyController.Strategy.OutputLogList)
							group.Bind(strategyController.Strategy.EventQueueList)
							group.Bind(strategyController.Strategy.EventQueueRetry)
							group.Bind(strategyController.Strategy.RuntimeStats)
						})
						// 安全检测
						group.Group("/security", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Security.EventList)
							group.Bind(admin.Security.EventStatus)
							group.Bind(admin.Security.BlockIpList)
							group.Bind(admin.Security.BlockIpEdit)
							group.Bind(admin.Security.BlockIpDelete)
							group.Bind(admin.Security.AccountUnlock)
							group.Bind(admin.Security.Stats)
						})
						// 会员管理
						group.Group("/member", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Member.List)
							group.Bind(admin.Member.Edit)
							group.Bind(admin.Member.Delete)
							group.Bind(admin.Member.SetStatus)
							group.Bind(admin.Member.ResetPassword)
							group.Bind(admin.Member.LevelList)
							group.Bind(admin.Member.LevelEdit)
							group.Bind(admin.Member.LevelDelete)
							group.Bind(admin.Member.AdjustPoints)
							group.Bind(admin.Member.PointsLogList)
							group.Bind(admin.Member.LoginLogList)
						})
						// 内容管理
						group.Group("/cms", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Cms.CategoryList)
							group.Bind(admin.Cms.CategoryEdit)
							group.Bind(admin.Cms.CategoryDelete)
							group.Bind(admin.Cms.ArticleList)
							group.Bind(admin.Cms.ArticleEdit)
							group.Bind(admin.Cms.ArticleDelete)
							group.Bind(admin.Cms.ArticleStatus)
							group.Bind(admin.Cms.BlockList)
							group.Bind(admin.Cms.BlockEdit)
							group.Bind(admin.Cms.BlockDelete)
						})
						// 系统监控
						group.Group("/monitor", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Monitor.GetServerInfo)
						})
						// 系统管理扩展状态页
						group.Group("/system", func(group *ghttp.RouterGroup) {
							group.Bind(admin.SystemStatus.CronLogList)
							group.Bind(admin.SystemStatus.MigrationList)
							group.Bind(admin.SystemStatus.Storage)
						})
						// 代码生成
						group.Group("/gen", func(group *ghttp.RouterGroup) {
							group.Bind(admin.Gen.SchemaList)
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
						// 平台控制面新路径（旧 /tenant 和 /gen 暂保留兼容）
						group.Group("/platform", func(group *ghttp.RouterGroup) {
							group.Middleware(middleware.PlatformOnly)
							group.Group("/gen", func(group *ghttp.RouterGroup) {
								group.Bind(admin.Gen.SchemaList)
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
							})
							group.Group("/audit", func(group *ghttp.RouterGroup) {
								group.Bind(admin.PlatformAudit.List)
							})
							group.Group("/commerce", func(group *ghttp.RouterGroup) {
								group.Bind(admin.Commerce.SubscriptionList)
								group.Bind(admin.Commerce.OrderList)
								group.Bind(admin.Commerce.OrderCreate)
								group.Bind(admin.Commerce.OrderPay)
								group.Bind(admin.Commerce.PaymentList)
								group.Bind(admin.Commerce.PaymentChannelList)
								group.Bind(admin.Commerce.PaymentConfig)
								group.Bind(admin.Commerce.PaymentConfigSave)
								group.Bind(admin.Commerce.PaymentReconcile)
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
						// 租户套餐管理
						group.Group("/tenant/package", func(group *ghttp.RouterGroup) {
							group.Bind(admin.TenantPackage.List)
							group.Bind(admin.TenantPackage.Detail)
							group.Bind(admin.TenantPackage.Edit)
							group.Bind(admin.TenantPackage.Delete)
							group.Bind(admin.TenantPackage.SetStatus)
							group.Bind(admin.TenantPackage.SyncPreview)
							group.Bind(admin.TenantPackage.Sync)
						})
						// 租户管理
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

			// 启动定时任务引擎
			if err := service.CronEngine().Start(ctx); err != nil {
				g.Log().Warningf(ctx, "启动定时任务引擎失败: %v", err)
			}
			if err := service.DataIntegrationRunner().Start(ctx); err != nil {
				g.Log().Warningf(ctx, "启动数据集成 Runner 失败: %v", err)
			}

			s.Run()
			return nil
		},
	}
)

func serveFrontendFallback(r *ghttp.Request) {
	path := r.URL.Path
	if strings.HasPrefix(path, "/api/") {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}

	root := "resource/public/portal"
	if path == "/admin" || strings.HasPrefix(path, "/admin/") {
		root = "resource/public/admin"
	}
	if serveFrontendIndex(r, root) {
		return
	}
	r.Response.WriteStatus(http.StatusNotFound)
}

func serveFrontendIndex(r *ghttp.Request, root string) bool {
	indexPath := gfile.Join(root, "index.html")
	if gres.Contains(indexPath) {
		r.Response.WriteStatus(http.StatusOK)
		r.Response.Write(gres.GetContent(indexPath))
		return true
	}
	if gfile.Exists(indexPath) {
		r.Response.WriteStatus(http.StatusOK)
		r.Response.ServeFile(indexPath)
		return true
	}
	return false
}
