package admin

import (
	"sync"
	flowController "vogo/internal/controller/admin/flowcenter"

	agentManagerController "vogo/internal/controller/admin/agentmanager"
	commerceController "vogo/internal/controller/admin/commerce"
	commonController "vogo/internal/controller/admin/common"
	configCenterController "vogo/internal/controller/admin/configcenter"
	contentController "vogo/internal/controller/admin/content"
	dashboardController "vogo/internal/controller/admin/dashboard"
	genController "vogo/internal/controller/admin/devtool"
	jobCenterController "vogo/internal/controller/admin/jobcenter"
	memberController "vogo/internal/controller/admin/member"
	monitorController "vogo/internal/controller/admin/monitor"
	smsController "vogo/internal/controller/admin/sms"
	systemController "vogo/internal/controller/admin/system"
	tenantController "vogo/internal/controller/admin/tenant"
)

type GeneratedRoute struct {
	Prefix   string
	Handlers []any
}

var (
	generatedRoutesMu sync.RWMutex
	generatedRoutes   []GeneratedRoute
)

func RegisterGeneratedRoute(prefix string, handlers ...any) {
	generatedRoutesMu.Lock()
	defer generatedRoutesMu.Unlock()
	generatedRoutes = append(generatedRoutes, GeneratedRoute{Prefix: prefix, Handlers: handlers})
}

func GeneratedRoutes() []GeneratedRoute {
	generatedRoutesMu.RLock()
	defer generatedRoutesMu.RUnlock()
	result := make([]GeneratedRoute, len(generatedRoutes))
	copy(result, generatedRoutes)
	return result
}

var (
	IdentitySource     = systemController.IdentitySource
	FlowCenter         = flowController.FlowCenter
	AgentManager       = agentManagerController.AgentManager
	Attachment         = commonController.Attachment
	Auth               = commonController.Auth
	Cms                = contentController.Cms
	Commerce           = commerceController.Commerce
	ConfigCenter       = configCenterController.ConfigCenter
	Config             = systemController.Config
	StorageConfig      = systemController.StorageConfig
	Encryption         = systemController.Encryption
	Cron               = monitorController.Cron
	Dashboard          = dashboardController.Dashboard
	Dept               = systemController.Dept
	DeletedData        = systemController.DeletedData
	DictData           = systemController.DictData
	DictType           = systemController.DictType
	ExportTask         = systemController.ExportTask
	Gallery            = systemController.Gallery
	Gen                = genController.Gen
	JobCenter          = jobCenterController.JobCenter
	LockScreen         = systemController.LockScreen
	LoginLog           = monitorController.LoginLog
	Member             = memberController.Member
	Menu               = systemController.Menu
	Monitor            = monitorController.Monitor
	Notice             = systemController.Notice
	Online             = monitorController.Online
	OperLog            = monitorController.OperLog
	LogForward         = monitorController.LogForward
	ServerProfiling    = monitorController.ServerProfiling
	TableExport        = commonController.TableExport
	Post               = systemController.Post
	Queue              = systemController.Queue
	Role               = systemController.Role
	OpenAPI            = systemController.OpenAPI
	SMS                = smsController.SMS
	Tenant             = tenantController.Tenant
	TenantBackup       = tenantController.TenantBackup
	TenantDataExport   = tenantController.TenantDataExport
	TenantPackage      = tenantController.TenantPackage
	TenantPublic       = tenantController.TenantPublic
	TenantSubscription = tenantController.TenantSubscription
	User               = systemController.User
)

var NotificationCenter = systemController.NotificationCenter
