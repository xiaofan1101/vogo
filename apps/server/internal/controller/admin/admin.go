package admin

import (
	agentController "vogo/internal/controller/admin/agent"
	commerceController "vogo/internal/controller/admin/commerce"
	commonController "vogo/internal/controller/admin/common"
	contentController "vogo/internal/controller/admin/content"
	dashboardController "vogo/internal/controller/admin/dashboard"
	dataIntegrationController "vogo/internal/controller/admin/data"
	genController "vogo/internal/controller/admin/devtool"
	memberController "vogo/internal/controller/admin/member"
	monitorController "vogo/internal/controller/admin/monitor"
	platformController "vogo/internal/controller/admin/platform"
	strategyController "vogo/internal/controller/admin/strategy"
	systemController "vogo/internal/controller/admin/system"
	tenantController "vogo/internal/controller/admin/tenant"
)

var (
	Agent           = agentController.Agent
	App             = platformController.App
	AppConfig       = systemController.AppConfig
	Attachment      = commonController.Attachment
	Auth            = commonController.Auth
	Cms             = contentController.Cms
	Commerce        = commerceController.Commerce
	Config          = systemController.Config
	Cron            = monitorController.Cron
	Dashboard       = dashboardController.Dashboard
	DataIntegration = dataIntegrationController.DataIntegration
	Dept            = systemController.Dept
	DictData        = systemController.DictData
	DictType        = systemController.DictType
	Gen             = genController.Gen
	LoginLog        = monitorController.LoginLog
	Member          = memberController.Member
	Menu            = systemController.Menu
	Monitor         = monitorController.Monitor
	Notice          = systemController.Notice
	Online          = monitorController.Online
	OperLog         = monitorController.OperLog
	PlatformAudit   = platformController.PlatformAudit
	Portal          = contentController.Portal
	Post            = systemController.Post
	Role            = systemController.Role
	Security        = strategyController.Security
	Strategy        = strategyController.Strategy
	SystemStatus    = monitorController.SystemStatus
	Tenant          = tenantController.Tenant
	TenantBackup    = tenantController.TenantBackup
	TenantPackage   = tenantController.TenantPackage
	TenantPublic    = tenantController.TenantPublic
	User            = systemController.User
)
