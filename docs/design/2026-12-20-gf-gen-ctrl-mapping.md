# GoFrame 接口迁移映射

基线为 `d854cf4ef` 的 556 个路由。旧名称只用于核对迁移。路径均含版本前缀，新类型按方法名加 `Req` 和 `Res`，定义位于所列子模块的 `v1` 目录。分组一列为实际绑定前缀，路由保留原中间件。

## 路由与类型

| HTTP | 原路径 | 原请求 / 响应 | 原控制器方法 | 新子模块 | 新方法 | 分组 |
| --- | --- | --- | --- | --- | --- | --- |
| GET | /api/v1/admin/agent-manager/certificate-authorities | CertificateAuthorityListReq / CertificateAuthorityListRes | agentmanager.cAgentManager.CertificateAuthorityList | admin/agentmanager/certificateauthority | GetList | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/certificate-authorities/delete | CertificateAuthorityDeleteReq / CertificateAuthorityDeleteRes | agentmanager.cAgentManager.CertificateAuthorityDelete | admin/agentmanager/certificateauthority | Delete | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/certificate-authorities/save | CertificateAuthoritySaveReq / CertificateAuthoritySaveRes | agentmanager.cAgentManager.CertificateAuthoritySave | admin/agentmanager/certificateauthority | Create / Update | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/certificate-authorities/status | CertificateAuthorityStatusReq / CertificateAuthorityStatusRes | agentmanager.cAgentManager.CertificateAuthorityStatus | admin/agentmanager/certificateauthority | Status | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/configurations | ConfigurationListReq / ConfigurationListRes | agentmanager.cAgentManager.ConfigurationList | admin/agentmanager/configuration | GetList | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/configurations/package | ConfigurationPackageReq / ConfigurationPackageRes | agentmanager.cAgentManager.ConfigurationPackage | admin/agentmanager/configuration | Package | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/configurations/package-readiness | ConfigurationPackageReadinessReq / ConfigurationPackageReadinessRes | agentmanager.cAgentManager.ConfigurationPackageReadiness | admin/agentmanager/configuration | PackageReadiness | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/configurations/save | ConfigurationSaveReq / ConfigurationSaveRes | agentmanager.cAgentManager.ConfigurationSave | admin/agentmanager/configuration | Create / Update | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/configurations/status | ConfigurationStatusReq / ConfigurationStatusRes | agentmanager.cAgentManager.ConfigurationStatus | admin/agentmanager/configuration | Status | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/connections | ConnectionListReq / ConnectionListRes | agentmanager.cAgentManager.ConnectionList | admin/agentmanager/connection | GetList | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/diagnostics | DiagnosticListReq / DiagnosticListRes | agentmanager.cAgentManager.DiagnosticList | admin/agentmanager/diagnostic | GetList | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/environments | RuntimeEnvironmentListReq / RuntimeEnvironmentListRes | agentmanager.cAgentManager.RuntimeEnvironmentList | admin/agentmanager/environment | GetList | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/environments/delete | RuntimeEnvironmentDeleteReq / RuntimeEnvironmentDeleteRes | agentmanager.cAgentManager.RuntimeEnvironmentDelete | admin/agentmanager/environment | Delete | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/environments/options | RuntimeEnvironmentOptionsReq / RuntimeEnvironmentOptionsRes | agentmanager.cAgentManager.RuntimeEnvironmentOptions | admin/agentmanager/environment | Options | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/environments/save | RuntimeEnvironmentSaveReq / RuntimeEnvironmentSaveRes | agentmanager.cAgentManager.RuntimeEnvironmentSave | admin/agentmanager/environment | Create / Update | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/environments/status | RuntimeEnvironmentStatusReq / RuntimeEnvironmentStatusRes | agentmanager.cAgentManager.RuntimeEnvironmentStatus | admin/agentmanager/environment | Status | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/nodes | NodeListReq / NodeListRes | agentmanager.cAgentManager.NodeList | admin/agentmanager/node | GetList | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/nodes/approve | NodeApproveReq / NodeApproveRes | agentmanager.cAgentManager.NodeApprove | admin/agentmanager/node | Approve | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/nodes/delete | NodeDeleteReq / NodeDeleteRes | agentmanager.cAgentManager.NodeDelete | admin/agentmanager/node | Delete | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/nodes/drain | NodeDrainReq / NodeDrainRes | agentmanager.cAgentManager.NodeDrain | admin/agentmanager/node | Drain | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/nodes/status | NodeStatusReq / NodeStatusRes | agentmanager.cAgentManager.NodeStatus | admin/agentmanager/node | Status | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/profiling/analysis | ProfilingAnalysisReq / ProfilingAnalysisRes | agentmanager.cAgentManager.ProfilingAnalysis | admin/agentmanager/profiling | Analysis | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/profiling/collect | ProfilingCollectReq / ProfilingCollectRes | agentmanager.cAgentManager.ProfilingCollect | admin/agentmanager/profiling | Collect | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/agent-manager/profiling/delete | ProfilingDeleteReq / ProfilingDeleteRes | agentmanager.cAgentManager.ProfilingDelete | admin/agentmanager/profiling | Delete | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/profiling/download | ProfilingDownloadReq / ProfilingDownloadRes | agentmanager.cAgentManager.ProfilingDownload | admin/agentmanager/profiling | Download | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/profiling/list | ProfilingListReq / ProfilingListRes | agentmanager.cAgentManager.ProfilingList | admin/agentmanager/profiling | GetList | /api/v1/admin/agent-manager |
| GET | /api/v1/admin/agent-manager/profiling/targets | ProfilingTargetsReq / ProfilingTargetsRes | agentmanager.cAgentManager.ProfilingTargets | admin/agentmanager/profiling | Targets | /api/v1/admin/agent-manager |
| POST | /api/v1/admin/attachment/chunk/begin | AttachmentChunkBeginReq / AttachmentChunkBeginRes | common.cAttachment.ChunkBegin | admin/common/attachment | ChunkBegin | /api/v1/admin/attachment |
| POST | /api/v1/admin/attachment/chunk/cancel | AttachmentChunkCancelReq / AttachmentChunkCancelRes | common.cAttachment.ChunkCancel | admin/common/attachment | ChunkCancel | /api/v1/admin/attachment |
| POST | /api/v1/admin/attachment/chunk/merge | AttachmentChunkMergeReq / AttachmentChunkMergeRes | common.cAttachment.ChunkMerge | admin/common/attachment | ChunkMerge | /api/v1/admin/attachment |
| GET | /api/v1/admin/attachment/chunk/progress | AttachmentChunkProgressReq / AttachmentChunkProgressRes | common.cAttachment.ChunkProgress | admin/common/attachment | ChunkProgress | /api/v1/admin/attachment |
| POST | /api/v1/admin/attachment/chunk/upload | AttachmentChunkUploadReq / AttachmentChunkUploadRes | common.cAttachment.ChunkUpload | admin/common/attachment | ChunkUpload | /api/v1/admin/attachment |
| POST | /api/v1/admin/attachment/delete | AttachmentDeleteReq / AttachmentDeleteRes | common.cAttachment.Delete | admin/common/attachment | Delete | /api/v1/admin/attachment |
| GET | /api/v1/admin/attachment/download | AttachmentDownloadReq / AttachmentDownloadRes | common.cAttachment.DownloadArchive | admin/common/attachment | Download | /api/v1/admin/attachment |
| GET | /api/v1/admin/attachment/list | AttachmentListReq / AttachmentListRes | common.cAttachment.List | admin/common/attachment | GetList | /api/v1/admin/attachment |
| GET | /api/v1/admin/attachment/references | AttachmentReferencesReq / AttachmentReferencesRes | common.cAttachment.References | admin/common/attachment | References | /api/v1/admin/attachment |
| POST | /api/v1/admin/attachment/rename | AttachmentRenameReq / AttachmentRenameRes | common.cAttachment.Rename | admin/common/attachment | Rename | /api/v1/admin/attachment |
| GET | /api/v1/admin/attachment/sign-url | AttachmentSignUrlReq / AttachmentSignUrlRes | common.cAttachment.SignUrl | admin/common/attachment | SignUrl | /api/v1/admin/attachment |
| POST | /api/v1/admin/attachment/upload | AttachmentUploadReq / AttachmentUploadRes | common.cAttachment.Upload | admin/common/attachment | Upload | /api/v1/admin/attachment |
| GET | /api/v1/admin/attachment/usage | AttachmentUsageReq / AttachmentUsageRes | common.cAttachment.Usage | admin/common/attachment | Usage | /api/v1/admin/attachment |
| GET | /api/v1/admin/auth/codes | GetAccessCodesReq / GetAccessCodesRes | common.cAuth.GetAccessCodes | admin/common/session | GetAccessCodes | /api/v1/admin/auth |
| GET | /api/v1/admin/auth/field-access | FieldAccessReq / FieldAccessRes | system.cRole.FieldAccess | admin/common/session | FieldAccess | /api/v1/admin/auth |
| GET | /api/v1/admin/auth/forgot-password/options | PasswordResetOptionsReq / PasswordResetOptionsRes | common.cAuth.PasswordResetOptions | admin/common/auth | PasswordResetOptions | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/forgot-password/reset | PasswordResetReq / PasswordResetRes | common.cAuth.PasswordReset | admin/common/auth | PasswordReset | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/forgot-password/send-code | PasswordResetSendCodeReq / PasswordResetSendCodeRes | common.cAuth.PasswordResetSendCode | admin/common/auth | PasswordResetSendCode | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/identity/authorize | IdentityAuthorizeReq / IdentityAuthorizeRes | common.cAuth.IdentityAuthorize | admin/common/auth | IdentityAuthorize | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/identity/callback | IdentityCallbackReq / IdentityCallbackRes | common.cAuth.IdentityCallback | admin/common/auth | IdentityCallback | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/identity/password | IdentityPasswordReq / IdentityPasswordRes | common.cAuth.IdentityPassword | admin/common/auth | IdentityPassword | /api/v1/admin/auth |
| GET | /api/v1/admin/auth/identity/providers | IdentityProvidersReq / IdentityProvidersRes | common.cAuth.IdentityProviders | admin/common/auth | IdentityProviders | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/identity/saml/acs | IdentitySAMLACSReq / IdentitySAMLACSRes | common.cAuth.IdentitySAMLACS | admin/common/auth | IdentitySAMLACS | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/login | LoginReq / LoginRes | common.cAuth.Login | admin/common/auth | Login | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/logout | LogoutReq / LogoutRes | common.cAuth.Logout | admin/common/auth | Logout | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/mfa/verify | LoginMfaReq / LoginRes | common.cAuth.VerifyMfa | admin/common/auth | LoginMfa | /api/v1/admin/auth |
| POST | /api/v1/admin/auth/unlock | UnlockScreenReq / UnlockScreenRes | common.cAuth.UnlockScreen | admin/common/session | UnlockScreen | /api/v1/admin/auth |
| POST | /api/v1/admin/cms/article/delete | CmsArticleDeleteReq / CmsArticleDeleteRes | content.cCms.ArticleDelete | admin/content/article | Delete | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/article/edit | CmsArticleEditReq / CmsArticleEditRes | content.cCms.ArticleEdit | admin/content/article | Create / Update | /api/v1/admin/cms |
| GET | /api/v1/admin/cms/article/list | CmsArticleListReq / CmsArticleListRes | content.cCms.ArticleList | admin/content/article | GetList | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/article/status | CmsArticleStatusReq / CmsArticleStatusRes | content.cCms.ArticleStatus | admin/content/article | Status | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/doc/category/delete | CmsDocumentCategoryDeleteReq / CmsDocumentCategoryDeleteRes | content.cCms.DocumentCategoryDelete | admin/content/category | Delete | /api/v1/admin/cms |
| GET | /api/v1/admin/cms/doc/category/list | CmsDocumentCategoryListReq / CmsDocumentCategoryListRes | content.cCms.DocumentCategoryList | admin/content/category | GetList | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/doc/category/save | CmsDocumentCategorySaveReq / CmsDocumentCategorySaveRes | content.cCms.DocumentCategorySave | admin/content/category | Create / Update | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/doc/category/status | CmsDocumentCategoryStatusReq / CmsDocumentCategoryStatusRes | content.cCms.DocumentCategoryStatus | admin/content/category | Status | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/doc/delete | CmsDocumentDeleteReq / CmsDocumentDeleteRes | content.cCms.DocumentDelete | admin/content/doc | Delete | /api/v1/admin/cms |
| GET | /api/v1/admin/cms/doc/list | CmsDocumentListReq / CmsDocumentListRes | content.cCms.DocumentList | admin/content/doc | GetList | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/doc/save | CmsDocumentSaveReq / CmsDocumentSaveRes | content.cCms.DocumentSave | admin/content/doc | Create / Update | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/doc/status | CmsDocumentStatusReq / CmsDocumentStatusRes | content.cCms.DocumentStatus | admin/content/doc | Status | /api/v1/admin/cms |
| GET | /api/v1/admin/cms/site | CmsSiteGetReq / CmsSiteGetRes | content.cCms.SiteGet | admin/content/site | Get | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/site/appearance | CmsSiteAppearanceReq / CmsSiteAppearanceRes | content.cCms.SiteAppearance | admin/content/site | Appearance | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/site/section | CmsSiteSectionReq / CmsSiteSectionRes | content.cCms.SiteSection | admin/content/site | Section | /api/v1/admin/cms |
| POST | /api/v1/admin/cms/site/seo | CmsSiteSeoReq / CmsSiteSeoRes | content.cCms.SiteSeo | admin/content/site | Seo | /api/v1/admin/cms |
| GET | /api/v1/admin/config-center/apps | AppListReq / AppListRes | configcenter.cConfigCenter.AppList | admin/configcenter/app | GetList | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/apps/delete | AppDeleteReq / EmptyRes | configcenter.cConfigCenter.AppDelete | admin/configcenter/app | Delete | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/apps/save | AppSaveReq / IdRes | configcenter.cConfigCenter.AppSave | admin/configcenter/app | Create / Update | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/apps/status | AppStatusReq / EmptyRes | configcenter.cConfigCenter.AppStatus | admin/configcenter/app | Status | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/clusters | ClusterListReq / ClusterListRes | configcenter.cConfigCenter.ClusterList | admin/configcenter/cluster | GetList | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/clusters/delete | ClusterDeleteReq / EmptyRes | configcenter.cConfigCenter.ClusterDelete | admin/configcenter/cluster | Delete | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/clusters/save | ClusterSaveReq / IdRes | configcenter.cConfigCenter.ClusterSave | admin/configcenter/cluster | Create / Update | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/environments | EnvironmentListReq / EnvironmentListRes | configcenter.cConfigCenter.EnvironmentList | admin/configcenter/environment | GetList | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/environments/delete | EnvironmentDeleteReq / EmptyRes | configcenter.cConfigCenter.EnvironmentDelete | admin/configcenter/environment | Delete | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/environments/save | EnvironmentSaveReq / IdRes | configcenter.cConfigCenter.EnvironmentSave | admin/configcenter/environment | Create / Update | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/instances | InstanceListReq / InstanceListRes | configcenter.cConfigCenter.InstanceList | admin/configcenter/instance | GetList | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/items | ItemListReq / ItemListRes | configcenter.cConfigCenter.ItemList | admin/configcenter/item | GetList | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/items/delete | ItemDeleteReq / EmptyRes | configcenter.cConfigCenter.ItemDelete | admin/configcenter/item | Delete | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/items/export | ItemExportReq / ItemExportRes | configcenter.cConfigCenter.ItemExport | admin/configcenter/item | Export | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/items/import | ItemImportReq / ItemImportRes | configcenter.cConfigCenter.ItemImport | admin/configcenter/item | Import | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/items/save | ItemSaveReq / IdRes | configcenter.cConfigCenter.ItemSave | admin/configcenter/item | Create / Update | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/items/status | ItemStatusReq / EmptyRes | configcenter.cConfigCenter.ItemStatus | admin/configcenter/item | Status | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/items/sync | ItemSyncReq / ItemSyncRes | configcenter.cConfigCenter.ItemSync | admin/configcenter/item | Sync | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/items/sync-targets | ItemSyncTargetListReq / ItemSyncTargetListRes | configcenter.cConfigCenter.ItemSyncTargetList | admin/configcenter/itemsynctarget | GetList | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/namespace-links | NamespaceLinkListReq / NamespaceLinkListRes | configcenter.cConfigCenter.NamespaceLinkList | admin/configcenter/namespacelink | GetList | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/namespace-links/delete | NamespaceLinkDeleteReq / EmptyRes | configcenter.cConfigCenter.NamespaceLinkDelete | admin/configcenter/namespacelink | Delete | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/namespace-links/save | NamespaceLinkSaveReq / IdRes | configcenter.cConfigCenter.NamespaceLinkSave | admin/configcenter/namespacelink | Create / Update | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/namespaces | NamespaceListReq / NamespaceListRes | configcenter.cConfigCenter.NamespaceList | admin/configcenter/namespace | GetList | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/namespaces/delete | NamespaceDeleteReq / EmptyRes | configcenter.cConfigCenter.NamespaceDelete | admin/configcenter/namespace | Delete | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/namespaces/save | NamespaceSaveReq / IdRes | configcenter.cConfigCenter.NamespaceSave | admin/configcenter/namespace | Create / Update | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/public-namespaces | PublicNamespaceListReq / PublicNamespaceListRes | configcenter.cConfigCenter.PublicNamespaceList | admin/configcenter/publicnamespace | GetList | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/releases | ReleaseListReq / ReleaseListRes | configcenter.cConfigCenter.ReleaseList | admin/configcenter/release | GetList | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/releases/detail | ReleaseDetailReq / ReleaseDetailRes | configcenter.cConfigCenter.ReleaseDetail | admin/configcenter/release | GetOne | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/releases/gray/stop | StopGrayReq / EmptyRes | configcenter.cConfigCenter.StopGray | admin/configcenter/release | StopGray | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/releases/publish | PublishReq / PublishRes | configcenter.cConfigCenter.Publish | admin/configcenter/release | Publish | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/releases/review | ReviewReq / EmptyRes | configcenter.cConfigCenter.Review | admin/configcenter/release | Review | /api/v1/admin/config-center |
| POST | /api/v1/admin/config-center/releases/rollback | RollbackReq / PublishRes | configcenter.cConfigCenter.Rollback | admin/configcenter/release | Rollback | /api/v1/admin/config-center |
| GET | /api/v1/admin/config-center/search | SearchReq / SearchRes | configcenter.cConfigCenter.Search | admin/configcenter/configcenter | Search | /api/v1/admin/config-center |
| GET | /api/v1/admin/config/changes | ConfigChangeListReq / ConfigChangeListRes | system.cConfig.Changes | admin/system/changes | GetList | /api/v1/admin/config |
| GET | /api/v1/admin/config/settings | ConfigSettingsReq / ConfigSettingsRes | system.cConfig.Settings | admin/system/config | Settings | /api/v1/admin/config |
| POST | /api/v1/admin/config/settings | ConfigSaveReq / ConfigSaveRes | system.cConfig.Save | admin/system/config | Update | /api/v1/admin/config |
| POST | /api/v1/admin/cron/delete | CronDeleteReq / CronDeleteRes | monitor.cCron.Delete | admin/monitor/cron | Delete | /api/v1/admin/cron |
| POST | /api/v1/admin/cron/edit | CronEditReq / CronEditRes | monitor.cCron.Edit | admin/monitor/cron | Create / Update | /api/v1/admin/cron |
| GET | /api/v1/admin/cron/handlers | CronHandlersReq / CronHandlersRes | monitor.cCron.Handlers | admin/monitor/cron | Handlers | /api/v1/admin/cron |
| GET | /api/v1/admin/cron/list | CronListReq / CronListRes | monitor.cCron.List | admin/monitor/cron | GetList | /api/v1/admin/cron |
| POST | /api/v1/admin/cron/log/confirm | CronLogConfirmReq / CronLogConfirmRes | monitor.cCron.LogConfirm | admin/monitor/cronlog | Confirm | /api/v1/admin/cron |
| GET | /api/v1/admin/cron/log/detail | CronLogDetailReq / CronLogDetailRes | monitor.cCron.LogDetail | admin/monitor/cronlog | GetOne | /api/v1/admin/cron |
| GET | /api/v1/admin/cron/log/list | CronLogListReq / CronLogListRes | monitor.cCron.LogList | admin/monitor/cronlog | GetList | /api/v1/admin/cron |
| POST | /api/v1/admin/cron/log/retry | CronLogRetryReq / CronLogRetryRes | monitor.cCron.LogRetry | admin/monitor/cronlog | Retry | /api/v1/admin/cron |
| GET | /api/v1/admin/cron/preview | CronPreviewReq / CronPreviewRes | monitor.cCron.Preview | admin/monitor/cron | Preview | /api/v1/admin/cron |
| POST | /api/v1/admin/cron/run | CronRunReq / CronRunRes | monitor.cCron.RunNow | admin/monitor/cron | Run | /api/v1/admin/cron |
| POST | /api/v1/admin/cron/status | CronStatusReq / CronStatusRes | monitor.cCron.SetStatus | admin/monitor/cron | Status | /api/v1/admin/cron |
| GET | /api/v1/admin/dashboard/stats | DashboardStatsReq / DashboardStatsRes | dashboard.cDashboard.GetStats | admin/dashboard/dashboard | Stats | /api/v1/admin/dashboard |
| POST | /api/v1/admin/data-export/create | TenantDataExportCreateReq / TenantDataExportCreateRes | tenant.cTenantDataExport.Create | admin/tenant/dataexport | Create | /api/v1/admin/data-export |
| GET | /api/v1/admin/data-export/download | TenantDataExportDownloadReq / TenantDataExportDownloadRes | tenant.cTenantDataExport.Download | admin/tenant/dataexport | Download | /api/v1/admin/data-export |
| GET | /api/v1/admin/data-export/list | TenantDataExportListReq / TenantDataExportListRes | tenant.cTenantDataExport.List | admin/tenant/dataexport | GetList | /api/v1/admin/data-export |
| GET | /api/v1/admin/deleted-data/list | DeletedDataListReq / DeletedDataListRes | system.cDeletedData.List | admin/system/deleteddata | GetList | /api/v1/admin/deleted-data |
| POST | /api/v1/admin/deleted-data/preview | DeletedDataPreviewReq / DeletedDataPreviewRes | system.cDeletedData.Preview | admin/system/deleteddata | Preview | /api/v1/admin/deleted-data |
| POST | /api/v1/admin/deleted-data/purge | DeletedDataPurgeReq / DeletedDataPurgeRes | system.cDeletedData.Purge | admin/system/deleteddata | Purge | /api/v1/admin/deleted-data |
| POST | /api/v1/admin/deleted-data/restore | DeletedDataRestoreReq / DeletedDataRestoreRes | system.cDeletedData.Restore | admin/system/deleteddata | Restore | /api/v1/admin/deleted-data |
| POST | /api/v1/admin/dept/delete | DeptDeleteReq / DeptDeleteRes | system.cDept.Delete | admin/system/dept | Delete | /api/v1/admin/dept |
| POST | /api/v1/admin/dept/edit | DeptEditReq / DeptEditRes | system.cDept.Edit | admin/system/dept | Create / Update | /api/v1/admin/dept |
| GET | /api/v1/admin/dept/list | DeptListReq / DeptListRes | system.cDept.List | admin/system/dept | GetList | /api/v1/admin/dept |
| POST | /api/v1/admin/dept/member-associate | DeptMemberAssociateReq / DeptMemberAssociateRes | system.cDept.MemberAssociate | admin/system/deptmember | MemberAssociate | /api/v1/admin |
| POST | /api/v1/admin/dept/member-primary | DeptMemberPrimaryReq / DeptMemberPrimaryRes | system.cDept.MemberPrimary | admin/system/deptmember | MemberPrimary | /api/v1/admin |
| GET | /api/v1/admin/dept/members | DeptMembersReq / DeptMembersRes | system.cDept.Members | admin/system/deptmember | Members | /api/v1/admin |
| POST | /api/v1/admin/dept/sort | DeptSortReq / DeptSortRes | system.cDept.Sort | admin/system/dept | Sort | /api/v1/admin/dept |
| POST | /api/v1/admin/dept/status | DeptStatusReq / DeptStatusRes | system.cDept.SetStatus | admin/system/dept | Status | /api/v1/admin/dept |
| POST | /api/v1/admin/dict-data/delete | DictDataDeleteReq / DictDataDeleteRes | system.cDictData.Delete | admin/system/dictdata | Delete | /api/v1/admin/dict-data |
| POST | /api/v1/admin/dict-data/edit | DictDataEditReq / DictDataEditRes | system.cDictData.Edit | admin/system/dictdata | Create / Update | /api/v1/admin/dict-data |
| GET | /api/v1/admin/dict-data/list | DictDataListReq / DictDataListRes | system.cDictData.List | admin/system/dictdata | GetList | /api/v1/admin/dict-data |
| GET | /api/v1/admin/dict-data/options | DictOptionsReq / DictOptionsRes | system.cDictData.Options | admin/system/dictdata | Options | /api/v1/admin/dict-data |
| POST | /api/v1/admin/dict-data/status | DictDataStatusReq / DictDataStatusRes | system.cDictData.SetStatus | admin/system/dictdata | Status | /api/v1/admin/dict-data |
| POST | /api/v1/admin/dict-type/delete | DictTypeDeleteReq / DictTypeDeleteRes | system.cDictType.Delete | admin/system/dicttype | Delete | /api/v1/admin/dict-type |
| POST | /api/v1/admin/dict-type/edit | DictTypeEditReq / DictTypeEditRes | system.cDictType.Edit | admin/system/dicttype | Create / Update | /api/v1/admin/dict-type |
| POST | /api/v1/admin/dict-type/export | DictTypeExportReq / DictTypeExportRes | system.cDictType.Export | admin/system/dicttype | Export | /api/v1/admin/dict-type |
| POST | /api/v1/admin/dict-type/import | DictTypeImportReq / DictTypeImportRes | system.cDictType.Import | admin/system/dicttype | Import | /api/v1/admin/dict-type |
| GET | /api/v1/admin/dict-type/list | DictTypeListReq / DictTypeListRes | system.cDictType.List | admin/system/dicttype | GetList | /api/v1/admin/dict-type |
| POST | /api/v1/admin/dict-type/status | DictTypeStatusReq / DictTypeStatusRes | system.cDictType.SetStatus | admin/system/dicttype | Status | /api/v1/admin/dict-type |
| POST | /api/v1/admin/export-task/cancel | ExportTaskCancelReq / ExportTaskCancelRes | system.cExportTask.Cancel | admin/system/exporttask | Cancel | /api/v1/admin/export-task |
| POST | /api/v1/admin/export-task/create | ExportTaskCreateReq / ExportTaskCreateRes | system.cExportTask.Create | admin/system/exporttask | Create | /api/v1/admin/export-task |
| GET | /api/v1/admin/export-task/detail | ExportTaskDetailReq / ExportTaskDetailRes | system.cExportTask.Detail | admin/system/exporttask | GetOne | /api/v1/admin/export-task |
| GET | /api/v1/admin/export-task/download | ExportTaskDownloadReq / ExportTaskDownloadRes | system.cExportTask.Download | admin/system/exporttask | Download | /api/v1/admin/export-task |
| GET | /api/v1/admin/export-task/list | ExportTaskListReq / ExportTaskListRes | system.cExportTask.List | admin/system/exporttask | GetList | /api/v1/admin/export-task |
| POST | /api/v1/admin/export-task/preview | ExportTaskPreviewReq / ExportTaskPreviewRes | system.cExportTask.Preview | admin/system/exporttask | Preview | /api/v1/admin/export-task |
| POST | /api/v1/admin/export-task/retry | ExportTaskRetryReq / ExportTaskRetryRes | system.cExportTask.Retry | admin/system/exporttask | Retry | /api/v1/admin/export-task |
| GET | /api/v1/admin/flow-center/definitions | FlowDefinitionsReq / FlowDefinitionsRes | flowcenter.Controller.Definitions | admin/flowcenter/definitions | GetList | /api/v1/admin/flow-center |
| GET | /api/v1/admin/flow-center/definitions/detail | FlowDefinitionReq / FlowDefinitionRes | flowcenter.Controller.Definition | admin/flowcenter/definitions | GetOne | /api/v1/admin/flow-center |
| POST | /api/v1/admin/flow-center/definitions/publish | FlowPublishReq / FlowPublishRes | flowcenter.Controller.Publish | admin/flowcenter/definitions | Publish | /api/v1/admin/flow-center |
| POST | /api/v1/admin/flow-center/definitions/save | FlowSaveDefinitionReq / FlowSaveDefinitionRes | flowcenter.Controller.SaveDefinition | admin/flowcenter/definitions | Create / Update | /api/v1/admin/flow-center |
| GET | /api/v1/admin/flow-center/delegation | FlowDelegationReq / FlowDelegationRes | flowcenter.Controller.Delegation | admin/flowcenter/delegation | Delegation | /api/v1/admin/flow-center |
| POST | /api/v1/admin/flow-center/delegation/save | FlowSaveDelegationReq / FlowSaveDelegationRes | flowcenter.Controller.SaveDelegation | admin/flowcenter/delegation | Update | /api/v1/admin/flow-center |
| GET | /api/v1/admin/flow-center/health | FlowHealthReq / FlowHealthRes | flowcenter.Controller.Health | admin/flowcenter/health | Health | /api/v1/admin/flow-center |
| GET | /api/v1/admin/flow-center/instances | FlowInstancesReq / FlowInstancesRes | flowcenter.Controller.Instances | admin/flowcenter/instances | GetList | /api/v1/admin/flow-center |
| POST | /api/v1/admin/flow-center/instances/action | FlowActionReq / FlowActionRes | flowcenter.Controller.Action | admin/flowcenter/instances | Action | /api/v1/admin/flow-center |
| GET | /api/v1/admin/flow-center/instances/detail | FlowDetailReq / FlowDetailRes | flowcenter.Controller.Detail | admin/flowcenter/instances | GetOne | /api/v1/admin/flow-center |
| POST | /api/v1/admin/flow-center/instances/start | FlowStartReq / FlowStartRes | flowcenter.Controller.Start | admin/flowcenter/instances | Start | /api/v1/admin/flow-center |
| GET | /api/v1/admin/flow-center/options | FlowOptionsReq / FlowOptionsRes | flowcenter.Controller.Options | admin/flowcenter/options | Options | /api/v1/admin/flow-center |
| POST | /api/v1/admin/gallery/create | GalleryCreateReq / GalleryCreateRes | system.cGallery.Create | admin/system/gallery | Create | /api/v1/admin/gallery |
| POST | /api/v1/admin/gallery/delete | GalleryDeleteReq / GalleryDeleteRes | system.cGallery.Delete | admin/system/gallery | Delete | /api/v1/admin/gallery |
| GET | /api/v1/admin/gallery/list | GalleryListReq / GalleryListRes | system.cGallery.List | admin/system/gallery | GetList | /api/v1/admin/gallery |
| POST | /api/v1/admin/gallery/update | GalleryUpdateReq / GalleryUpdateRes | system.cGallery.Update | admin/system/gallery | Update | /api/v1/admin/gallery |
| GET | /api/v1/admin/identity-source/accounts | IdentityAccountsReq / IdentityAccountsRes | system.cIdentitySource.Accounts | admin/system/identitysource | Accounts | /api/v1/admin |
| POST | /api/v1/admin/identity-source/apply | IdentityApplyReq / IdentityApplyRes | system.cIdentitySource.Apply | admin/system/identitysource | Apply | /api/v1/admin |
| POST | /api/v1/admin/identity-source/bind | IdentityBindReq / IdentityBindRes | system.cIdentitySource.Bind | admin/system/identitysource | Bind | /api/v1/admin |
| POST | /api/v1/admin/identity-source/delete | IdentityDeleteReq / IdentityDeleteRes | system.cIdentitySource.Delete | admin/system/identitysource | Delete | /api/v1/admin |
| GET | /api/v1/admin/identity-source/detail | IdentityDetailReq / IdentityDetailRes | system.cIdentitySource.Detail | admin/system/identitysource | GetOne | /api/v1/admin |
| GET | /api/v1/admin/identity-source/items | IdentityItemsReq / IdentityItemsRes | system.cIdentitySource.Items | admin/system/identitysource | Items | /api/v1/admin |
| GET | /api/v1/admin/identity-source/list | IdentityListReq / IdentityListRes | system.cIdentitySource.List | admin/system/identitysource | GetList | /api/v1/admin |
| GET | /api/v1/admin/identity-source/metadata | IdentityMetadataReq / IdentityMetadataRes | system.cIdentitySource.Metadata | admin/system/identitysource | Metadata | /api/v1/admin |
| GET | /api/v1/admin/identity-source/organization-units | IdentityOrganizationUnitsReq / IdentityOrganizationUnitsRes | system.cIdentitySource.OrganizationUnits | admin/system/identitysource | OrganizationUnits | /api/v1/admin |
| POST | /api/v1/admin/identity-source/preview | IdentityPreviewReq / IdentityPreviewRes | system.cIdentitySource.Preview | admin/system/identitysource | Preview | /api/v1/admin |
| POST | /api/v1/admin/identity-source/revoke | IdentityRevokeReq / IdentityRevokeRes | system.cIdentitySource.Revoke | admin/system/identitysource | Revoke | /api/v1/admin |
| GET | /api/v1/admin/identity-source/runs | IdentityRunsReq / IdentityRunsRes | system.cIdentitySource.Runs | admin/system/identitysource | Runs | /api/v1/admin |
| POST | /api/v1/admin/identity-source/save | IdentitySaveReq / IdentitySaveRes | system.cIdentitySource.Save | admin/system/identitysource | Create / Update | /api/v1/admin |
| POST | /api/v1/admin/identity-source/status | IdentityStatusReq / IdentityStatusRes | system.cIdentitySource.Status | admin/system/identitysource | Status | /api/v1/admin |
| POST | /api/v1/admin/identity-source/test | IdentityTestReq / IdentityTestRes | system.cIdentitySource.Test | admin/system/identitysource | TestConnection | /api/v1/admin |
| GET | /api/v1/admin/job-center/agent-configurations | TaskAgentConfigurationListReq / TaskAgentConfigurationListRes | jobcenter.cJobCenter.TaskAgentConfigurationList | admin/jobcenter/agentconfigurations | GetList | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/agent-configurations/save | TaskAgentConfigurationSaveReq / TaskAgentConfigurationSaveRes | jobcenter.cJobCenter.TaskAgentConfigurationSave | admin/jobcenter/agentconfigurations | Update | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/agent-configurations/status | TaskAgentConfigurationStatusReq / TaskAgentConfigurationStatusRes | jobcenter.cJobCenter.TaskAgentConfigurationStatus | admin/jobcenter/agentconfigurations | Status | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/alert-events | AlertEventListReq / AlertEventListRes | jobcenter.cJobCenter.AlertEventList | admin/jobcenter/alertevent | GetList | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/alert-events/cancel | AlertEventCancelReq / EmptyRes | jobcenter.cJobCenter.AlertEventCancel | admin/jobcenter/alertevent | Cancel | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/alert-events/retry | AlertEventRetryReq / EmptyRes | jobcenter.cJobCenter.AlertEventRetry | admin/jobcenter/alertevent | Retry | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/alert-rules | AlertRuleListReq / AlertRuleListRes | jobcenter.cJobCenter.AlertRuleList | admin/jobcenter/alertrule | GetList | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/alert-rules/delete | AlertRuleDeleteReq / EmptyRes | jobcenter.cJobCenter.AlertRuleDelete | admin/jobcenter/alertrule | Delete | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/alert-rules/save | AlertRuleSaveReq / IdRes | jobcenter.cJobCenter.AlertRuleSave | admin/jobcenter/alertrule | Create / Update | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/alert-rules/status | AlertRuleStatusReq / EmptyRes | jobcenter.cJobCenter.AlertRuleStatus | admin/jobcenter/alertrule | Status | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/environments/options | TaskEnvironmentOptionsReq / TaskEnvironmentOptionsRes | jobcenter.cJobCenter.TaskEnvironmentOptions | admin/jobcenter/environment | Options | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/environments/scripts | JobScriptListReq / JobScriptListRes | jobcenter.cJobCenter.JobScriptList | admin/jobcenter/jobscript | GetList | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/executions | ExecutionListReq / ExecutionListRes | jobcenter.cJobCenter.ExecutionList | admin/jobcenter/execution | GetList | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/executions/cancel | ExecutionCancelReq / EmptyRes | jobcenter.cJobCenter.ExecutionCancel | admin/jobcenter/execution | Cancel | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/executions/detail | ExecutionDetailReq / ExecutionDetailRes | jobcenter.cJobCenter.ExecutionDetail | admin/jobcenter/execution | GetOne | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/executions/logs | ExecutionLogsReq / ExecutionLogsRes | jobcenter.cJobCenter.ExecutionLogs | admin/jobcenter/execution | Logs | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/executions/logs/stream | ExecutionLogStreamReq / ExecutionLogStreamRes | jobcenter.cJobCenter.ExecutionLogStream | admin/jobcenter/execution | LogStream | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/executions/retry | ExecutionRetryReq / ExecutionRetryRes | jobcenter.cJobCenter.ExecutionRetry | admin/jobcenter/execution | Retry | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/executions/shard-attempts | ExecutionShardAttemptsReq / ExecutionShardAttemptsRes | jobcenter.cJobCenter.ExecutionShardAttempts | admin/jobcenter/execution | ShardAttempts | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/executions/shard-result | ExecutionShardResultReq / ExecutionShardResultRes | jobcenter.cJobCenter.ExecutionShardResult | admin/jobcenter/execution | ShardResult | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/jobs | JobListReq / JobListRes | jobcenter.cJobCenter.JobList | admin/jobcenter/job | GetList | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/jobs/delete | JobDeleteReq / EmptyRes | jobcenter.cJobCenter.JobDelete | admin/jobcenter/job | Delete | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/jobs/detail | JobDetailReq / JobDetailRes | jobcenter.cJobCenter.JobDetail | admin/jobcenter/job | GetOne | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/jobs/options | JobOptionsReq / JobOptionsRes | jobcenter.cJobCenter.JobOptions | admin/jobcenter/job | Options | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/jobs/save | JobSaveReq / IdRes | jobcenter.cJobCenter.JobSave | admin/jobcenter/job | Create / Update | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/jobs/status | JobStatusReq / EmptyRes | jobcenter.cJobCenter.JobStatus | admin/jobcenter/job | Status | /api/v1/admin/job-center |
| POST | /api/v1/admin/job-center/jobs/trigger | JobTriggerReq / JobTriggerRes | jobcenter.cJobCenter.JobTrigger | admin/jobcenter/job | Trigger | /api/v1/admin/job-center |
| GET | /api/v1/admin/job-center/overview | OverviewReq / OverviewRes | jobcenter.cJobCenter.Overview | admin/jobcenter/overview | Overview | /api/v1/admin/job-center |
| GET | /api/v1/admin/lock-screen/background | LockScreenBackgroundReq / LockScreenBackgroundRes | system.cLockScreen.Background | admin/system/lockscreen | Background | /api/v1/admin/lock-screen |
| GET | /api/v1/admin/lock-screen/images | LockScreenImagesReq / LockScreenImagesRes | system.cLockScreen.Images | admin/system/lockscreen | Images | /api/v1/admin/lock-screen |
| GET | /api/v1/admin/lock-screen/preferences | LockScreenPreferencesReq / LockScreenPreferencesRes | system.cLockScreen.Preferences | admin/system/lockscreen | Preferences | /api/v1/admin/lock-screen |
| POST | /api/v1/admin/lock-screen/preferences | LockScreenPreferencesSaveReq / LockScreenPreferencesSaveRes | system.cLockScreen.SavePreferences | admin/system/lockscreen | Update | /api/v1/admin/lock-screen |
| GET | /api/v1/admin/log-forward/backlog | LogForwardBacklogReq / LogForwardBacklogRes | monitor.cLogForward.Backlog | admin/monitor/logforward | Backlog | /api/v1/admin/log-forward |
| POST | /api/v1/admin/log-forward/delete | LogForwardDeleteReq / LogForwardDeleteRes | monitor.cLogForward.Delete | admin/monitor/logforward | Delete | /api/v1/admin/log-forward |
| GET | /api/v1/admin/log-forward/list | LogForwardListReq / LogForwardListRes | monitor.cLogForward.List | admin/monitor/logforward | GetList | /api/v1/admin/log-forward |
| GET | /api/v1/admin/log-forward/notices | LogForwardNoticesReq / LogForwardNoticesRes | monitor.cLogForward.Notices | admin/monitor/logforward | Notices | /api/v1/admin/log-forward |
| POST | /api/v1/admin/log-forward/resend | LogForwardResendReq / LogForwardResendRes | monitor.cLogForward.Resend | admin/monitor/logforward | Resend | /api/v1/admin/log-forward |
| POST | /api/v1/admin/log-forward/save | LogForwardSaveReq / LogForwardSaveRes | monitor.cLogForward.Save | admin/monitor/logforward | Create / Update | /api/v1/admin/log-forward |
| POST | /api/v1/admin/log-forward/status | LogForwardStatusReq / LogForwardStatusRes | monitor.cLogForward.Status | admin/monitor/logforward | Status | /api/v1/admin/log-forward |
| POST | /api/v1/admin/log-forward/test | LogForwardTestReq / LogForwardTestRes | monitor.cLogForward.Test | admin/monitor/logforward | TestConnection | /api/v1/admin/log-forward |
| GET | /api/v1/admin/login-log/list | LoginLogListReq / LoginLogListRes | monitor.cLoginLog.List | admin/monitor/loginlog | GetList | /api/v1/admin/login-log |
| POST | /api/v1/admin/member/avatar/upload | TenantMemberAvatarUploadReq / TenantMemberAvatarUploadRes | member.cMember.UploadAvatar | admin/member/member | AvatarUpload | /api/v1/admin/member |
| GET | /api/v1/admin/member/balance-log/list | TenantMemberBalanceLogListReq / TenantMemberBalanceLogListRes | member.cMember.BalanceLogList | admin/member/balancelog | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/balance/adjust | TenantMemberBalanceAdjustReq / TenantMemberBalanceAdjustRes | member.cMember.BalanceAdjust | admin/member/balance | Adjust | /api/v1/admin/member |
| GET | /api/v1/admin/member/checkin/list | TenantMemberCheckinListReq / TenantMemberCheckinListRes | member.cMember.CheckinList | admin/member/checkin | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/delete | TenantMemberDeleteReq / TenantMemberDeleteRes | member.cMember.Delete | admin/member/member | Delete | /api/v1/admin/member |
| POST | /api/v1/admin/member/edit | TenantMemberEditReq / TenantMemberEditRes | member.cMember.Edit | admin/member/member | Create / Update | /api/v1/admin/member |
| POST | /api/v1/admin/member/group/delete | TenantMemberGroupDeleteReq / TenantMemberGroupDeleteRes | member.cMember.GroupDelete | admin/member/group | Delete | /api/v1/admin/member |
| GET | /api/v1/admin/member/group/list | TenantMemberGroupListReq / TenantMemberGroupListRes | member.cMember.GroupList | admin/member/group | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/group/save | TenantMemberGroupSaveReq / TenantMemberGroupSaveRes | member.cMember.GroupSave | admin/member/group | Create / Update | /api/v1/admin/member |
| POST | /api/v1/admin/member/group/set-members | TenantMemberSetGroupReq / TenantMemberSetGroupRes | member.cMember.SetGroup | admin/member/group | SetMembers | /api/v1/admin/member |
| POST | /api/v1/admin/member/group/status | TenantMemberGroupStatusReq / TenantMemberGroupStatusRes | member.cMember.GroupStatus | admin/member/group | Status | /api/v1/admin/member |
| POST | /api/v1/admin/member/import | TenantMemberCSVImportReq / TenantMemberCSVImportRes | member.cMember.ImportCSV | admin/member/member | CSVImport | /api/v1/admin/member |
| POST | /api/v1/admin/member/level/delete | TenantMemberLevelDeleteReq / TenantMemberLevelDeleteRes | member.cMember.LevelDelete | admin/member/level | Delete | /api/v1/admin/member |
| POST | /api/v1/admin/member/level/edit | TenantMemberLevelEditReq / TenantMemberLevelEditRes | member.cMember.LevelEdit | admin/member/level | Create / Update | /api/v1/admin/member |
| GET | /api/v1/admin/member/level/list | TenantMemberLevelListReq / TenantMemberLevelListRes | member.cMember.LevelList | admin/member/level | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/level/status | TenantMemberLevelStatusReq / TenantMemberLevelStatusRes | member.cMember.LevelStatus | admin/member/level | Status | /api/v1/admin/member |
| GET | /api/v1/admin/member/list | TenantMemberListReq / TenantMemberListRes | member.cMember.List | admin/member/member | GetList | /api/v1/admin/member |
| GET | /api/v1/admin/member/login-log/list | TenantMemberLoginLogListReq / TenantMemberLoginLogListRes | member.cMember.LoginLogList | admin/member/loginlog | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/menu/delete | TenantMemberMenuDeleteReq / TenantMemberMenuDeleteRes | member.cMember.MenuDelete | admin/member/menu | Delete | /api/v1/admin/member |
| GET | /api/v1/admin/member/menu/list | TenantMemberMenuListReq / TenantMemberMenuListRes | member.cMember.MenuList | admin/member/menu | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/menu/save | TenantMemberMenuSaveReq / TenantMemberMenuSaveRes | member.cMember.MenuSave | admin/member/menu | Create / Update | /api/v1/admin/member |
| POST | /api/v1/admin/member/menu/sort | TenantMemberMenuSortReq / TenantMemberMenuSortRes | member.cMember.MenuSort | admin/member/menu | Sort | /api/v1/admin/member |
| POST | /api/v1/admin/member/menu/status | TenantMemberMenuStatusReq / TenantMemberMenuStatusRes | member.cMember.MenuStatus | admin/member/menu | Status | /api/v1/admin/member |
| POST | /api/v1/admin/member/notice/delete | TenantMemberNoticeDeleteReq / TenantMemberNoticeDeleteRes | member.cMember.NoticeDelete | admin/member/notice | Delete | /api/v1/admin/member |
| GET | /api/v1/admin/member/notice/list | TenantMemberNoticeListReq / TenantMemberNoticeListRes | member.cMember.NoticeList | admin/member/notice | GetList | /api/v1/admin/member |
| GET | /api/v1/admin/member/notice/recipients | TenantMemberNoticeRecipientListReq / TenantMemberNoticeRecipientListRes | member.cMember.NoticeRecipientList | admin/member/notice | RecipientList | /api/v1/admin/member |
| POST | /api/v1/admin/member/notice/save | TenantMemberNoticeSaveReq / TenantMemberNoticeSaveRes | member.cMember.NoticeSave | admin/member/notice | Create / Update | /api/v1/admin/member |
| POST | /api/v1/admin/member/notice/status | TenantMemberNoticeStatusReq / TenantMemberNoticeStatusRes | member.cMember.NoticeStatus | admin/member/notice | Status | /api/v1/admin/member |
| GET | /api/v1/admin/member/oauth/health | OAuthHealthReq / OAuthHealthRes | member.cMember.OAuthHealth | admin/member/providers | Health | /api/v1/admin/member |
| GET | /api/v1/admin/member/oauth/platform/apps | OAuthPlatformListReq / OAuthListRes | member.cMember.OAuthPlatformList | admin/member/platformapps | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/oauth/platform/apps/save | OAuthPlatformSaveReq / OAuthSaveRes | member.cMember.OAuthPlatformSave | admin/member/platformapps | Create / Update | /api/v1/admin/member |
| GET | /api/v1/admin/member/oauth/platform/available | OAuthAvailableReq / OAuthListRes | member.cMember.OAuthAvailable | admin/member/platformapps | Available | /api/v1/admin/member |
| POST | /api/v1/admin/member/oauth/platform/grant | OAuthGrantReq / OAuthEmptyRes | member.cMember.OAuthGrant | admin/member/platformapps | Grant | /api/v1/admin/member |
| GET | /api/v1/admin/member/oauth/providers | OAuthListReq / OAuthListRes | member.cMember.OAuthList | admin/member/providers | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/oauth/providers/save | OAuthSaveReq / OAuthSaveRes | member.cMember.OAuthSave | admin/member/providers | Create / Update | /api/v1/admin/member |
| POST | /api/v1/admin/member/oauth/revoke/retry | OAuthRetryRevokeReq / OAuthEmptyRes | member.cMember.OAuthRetryRevoke | admin/member/providers | RetryRevoke | /api/v1/admin/member |
| GET | /api/v1/admin/member/points-log/list | TenantMemberPointsLogListReq / TenantMemberPointsLogListRes | member.cMember.PointsLogList | admin/member/pointslog | GetList | /api/v1/admin/member |
| POST | /api/v1/admin/member/points/adjust | TenantMemberPointsAdjustReq / TenantMemberPointsAdjustRes | member.cMember.AdjustPoints | admin/member/points | Adjust | /api/v1/admin/member |
| POST | /api/v1/admin/member/reset-mfa | TenantMemberResetMfaReq / TenantMemberResetMfaRes | member.cMember.ResetMfa | admin/member/member | ResetMfa | /api/v1/admin/member |
| POST | /api/v1/admin/member/reset-password | TenantMemberResetPasswordReq / TenantMemberResetPasswordRes | member.cMember.ResetPassword | admin/member/member | ResetPassword | /api/v1/admin/member |
| GET | /api/v1/admin/member/security | TenantMemberSecurityReq / TenantMemberSecurityRes | member.cMember.Security | admin/member/member | Security | /api/v1/admin/member |
| POST | /api/v1/admin/member/security | TenantMemberManageSecurityReq / TenantMemberManageSecurityRes | member.cMember.ManageSecurity | admin/member/member | ManageSecurity | /api/v1/admin/member |
| GET | /api/v1/admin/member/sms-login/config | OAuthSMSConfigReq / OAuthSMSConfig | member.cMember.OAuthSMSConfig | admin/member/smslogin | Config | /api/v1/admin/member |
| POST | /api/v1/admin/member/sms-login/config/save | OAuthSMSSaveReq / OAuthEmptyRes | member.cMember.OAuthSMSSave | admin/member/smslogin | Update | /api/v1/admin/member |
| POST | /api/v1/admin/member/status | TenantMemberStatusReq / TenantMemberStatusRes | member.cMember.SetStatus | admin/member/member | Status | /api/v1/admin/member |
| GET | /api/v1/admin/menu/all | GetAllMenusReq / GetAllMenusRes | system.cMenu.GetAllMenus | admin/system/navigation | GetAllMenus | /api/v1/admin/menu |
| POST | /api/v1/admin/menu/delete | MenuDeleteReq / MenuDeleteRes | system.cMenu.Delete | admin/system/menu | Delete | /api/v1/admin/menu |
| POST | /api/v1/admin/menu/edit | MenuEditReq / MenuEditRes | system.cMenu.Edit | admin/system/menu | Create / Update | /api/v1/admin/menu |
| GET | /api/v1/admin/menu/list | MenuListReq / MenuListRes | system.cMenu.List | admin/system/menu | GetList | /api/v1/admin/menu |
| POST | /api/v1/admin/menu/sort | MenuSortReq / MenuSortRes | system.cMenu.Sort | admin/system/menu | Sort | /api/v1/admin/menu |
| POST | /api/v1/admin/menu/status | MenuStatusReq / MenuStatusRes | system.cMenu.SetStatus | admin/system/menu | Status | /api/v1/admin/menu |
| POST | /api/v1/admin/monitor/alert-incidents/acknowledge | AlertIncidentAcknowledgeReq / AlertIncidentAcknowledgeRes | monitor.cMonitor.AlertIncidentAcknowledge | admin/monitor/alertincident | Acknowledge | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/alert-incidents/detail | AlertIncidentDetailReq / AlertIncidentDetailRes | monitor.cMonitor.AlertIncidentDetail | admin/monitor/alertincident | GetOne | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/alert-incidents/list | AlertIncidentListReq / AlertIncidentListRes | monitor.cMonitor.AlertIncidentList | admin/monitor/alertincident | GetList | /api/v1/admin/monitor |
| POST | /api/v1/admin/monitor/alert-incidents/resolve | AlertIncidentResolveReq / AlertIncidentResolveRes | monitor.cMonitor.AlertIncidentResolve | admin/monitor/alertincident | Resolve | /api/v1/admin/monitor |
| POST | /api/v1/admin/monitor/alert-rules/delete | AlertRuleDeleteReq / AlertRuleDeleteRes | monitor.cMonitor.AlertRuleDelete | admin/monitor/alertrule | Delete | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/alert-rules/list | AlertRuleListReq / AlertRuleListRes | monitor.cMonitor.AlertRuleList | admin/monitor/alertrule | GetList | /api/v1/admin/monitor |
| POST | /api/v1/admin/monitor/alert-rules/save | AlertRuleSaveReq / AlertRuleSaveRes | monitor.cMonitor.AlertRuleSave | admin/monitor/alertrule | Create / Update | /api/v1/admin/monitor |
| POST | /api/v1/admin/monitor/alert-rules/silence | AlertRuleSilenceReq / AlertRuleSilenceRes | monitor.cMonitor.AlertRuleSilence | admin/monitor/alertrule | Silence | /api/v1/admin/monitor |
| POST | /api/v1/admin/monitor/alert-rules/status | AlertRuleStatusReq / AlertRuleStatusRes | monitor.cMonitor.AlertRuleStatus | admin/monitor/alertrule | Status | /api/v1/admin/monitor |
| POST | /api/v1/admin/monitor/alert-rules/test-channel | AlertChannelTestReq / AlertChannelTestRes | monitor.cMonitor.AlertChannelTest | admin/monitor/alertrule | TestChannel | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/hosts/trend | HostTrendReq / HostTrendRes | monitor.cMonitor.HostTrend | admin/monitor/monitor | HostTrend | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/info | ServerInfoReq / ServerInfoRes | monitor.cMonitor.GetServerInfo | admin/monitor/monitor | ServerInfo | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/overview | OverviewReq / OverviewRes | monitor.cMonitor.Overview | admin/monitor/monitor | Overview | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/requests/modules | RequestModulesReq / RequestModulesRes | monitor.cMonitor.RequestModules | admin/monitor/requests | Modules | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/requests/slow | SlowRoutesReq / SlowRoutesRes | monitor.cMonitor.SlowRoutes | admin/monitor/requests | SlowRoutes | /api/v1/admin/monitor |
| GET | /api/v1/admin/monitor/requests/trend | RequestTrendReq / RequestTrendRes | monitor.cMonitor.RequestTrend | admin/monitor/requests | Trend | /api/v1/admin/monitor |
| POST | /api/v1/admin/notice/delete | NoticeDeleteReq / NoticeDeleteRes | system.cNotice.Delete | admin/system/notice | Delete | /api/v1/admin/notice |
| POST | /api/v1/admin/notice/edit | NoticeEditReq / NoticeEditRes | system.cNotice.Edit | admin/system/notice | Create / Update | /api/v1/admin/notice |
| GET | /api/v1/admin/notice/inbox | NoticeInboxListReq / NoticeInboxListRes | system.cNotice.InboxList | admin/system/inbox | GetList | /api/v1/admin/notice |
| POST | /api/v1/admin/notice/inbox/clear | NoticeInboxClearReq / NoticeInboxClearRes | system.cNotice.Clear | admin/system/inbox | Clear | /api/v1/admin/notice |
| GET | /api/v1/admin/notice/inbox/detail | NoticeInboxDetailReq / NoticeInboxDetailRes | system.cNotice.InboxDetail | admin/system/inbox | GetOne | /api/v1/admin/notice |
| POST | /api/v1/admin/notice/inbox/dismiss | NoticeInboxDismissReq / NoticeInboxDismissRes | system.cNotice.Dismiss | admin/system/inbox | Dismiss | /api/v1/admin/notice |
| POST | /api/v1/admin/notice/inbox/read | NoticeInboxReadReq / NoticeInboxReadRes | system.cNotice.MarkRead | admin/system/inbox | Read | /api/v1/admin/notice |
| POST | /api/v1/admin/notice/inbox/read-all | NoticeInboxReadAllReq / NoticeInboxReadAllRes | system.cNotice.MarkAllRead | admin/system/inbox | ReadAll | /api/v1/admin/notice |
| POST | /api/v1/admin/notice/inbox/read-batch | NoticeInboxReadBatchReq / NoticeInboxReadBatchRes | system.cNotice.MarkReadBatch | admin/system/inbox | ReadBatch | /api/v1/admin/notice |
| GET | /api/v1/admin/notice/inbox/stream | NoticeInboxStreamReq / NoticeInboxStreamRes | system.cNotice.Stream | admin/system/inbox | Stream | /api/v1/admin/notice |
| GET | /api/v1/admin/notice/list | NoticeListReq / NoticeListRes | system.cNotice.List | admin/system/notice | GetList | /api/v1/admin/notice |
| POST | /api/v1/admin/notice/status | NoticeStatusReq / NoticeStatusRes | system.cNotice.SetStatus | admin/system/notice | Status | /api/v1/admin/notice |
| GET | /api/v1/admin/notification-center/channel-options | NotificationChannelOptionsReq / NotificationChannelOptionsRes | system.cNotificationCenter.ChannelOptions | admin/system/channels | Options | /api/v1/admin/notification-center |
| GET | /api/v1/admin/notification-center/channels | NotificationChannelsReq / NotificationChannelsRes | system.cNotificationCenter.Channels | admin/system/channels | GetList | /api/v1/admin/notification-center |
| POST | /api/v1/admin/notification-center/channels/save | NotificationChannelSaveReq / NotificationChannelSaveRes | system.cNotificationCenter.SaveChannel | admin/system/channels | Update | /api/v1/admin/notification-center |
| POST | /api/v1/admin/notification-center/channels/simulate | NotificationSimulateReq / NotificationSimulateRes | system.cNotificationCenter.Simulate | admin/system/channels | Simulate | /api/v1/admin/notification-center |
| GET | /api/v1/admin/notification-center/deliveries | NotificationDeliveriesReq / NotificationDeliveriesRes | system.cNotificationCenter.Deliveries | admin/system/deliveries | GetList | /api/v1/admin/notification-center |
| POST | /api/v1/admin/notification-center/deliveries/retry | NotificationRetryReq / NotificationRetryRes | system.cNotificationCenter.Retry | admin/system/deliveries | Retry | /api/v1/admin/notification-center |
| GET | /api/v1/admin/notification-center/sms-templates | NotificationTemplatesReq / NotificationTemplatesRes | system.cNotificationCenter.Templates | admin/system/smstemplates | GetList | /api/v1/admin/notification-center |
| GET | /api/v1/admin/notification-center/templates | NotificationMessageTemplatesReq / NotificationMessageTemplatesRes | system.cNotificationCenter.MessageTemplates | admin/system/templates | GetList | /api/v1/admin/notification-center |
| POST | /api/v1/admin/notification-center/templates/preview | NotificationTemplatePreviewReq / NotificationTemplatePreviewRes | system.cNotificationCenter.PreviewTemplate | admin/system/templates | Preview | /api/v1/admin/notification-center |
| POST | /api/v1/admin/notification-center/templates/save | NotificationMessageTemplateSaveReq / NotificationMessageTemplateSaveRes | system.cNotificationCenter.SaveMessageTemplate | admin/system/templates | Create / Update | /api/v1/admin/notification-center |
| POST | /api/v1/admin/notification-center/templates/status | NotificationTemplateStatusReq / NotificationTemplateStatusRes | system.cNotificationCenter.TemplateStatus | admin/system/templates | Status | /api/v1/admin/notification-center |
| POST | /api/v1/admin/online/kick | OnlineKickReq / OnlineKickRes | monitor.cOnline.Kick | admin/monitor/online | Kick | /api/v1/admin/online |
| GET | /api/v1/admin/online/list | OnlineListReq / OnlineListRes | monitor.cOnline.List | admin/monitor/online | GetList | /api/v1/admin/online |
| GET | /api/v1/admin/open-api/apis | OpenAPIListReq / OpenAPIListRes | system.cOpenAPI.List | admin/system/openapi | GetList | /api/v1/admin/open-api |
| POST | /api/v1/admin/open-api/apis/delete | OpenAPIDeleteReq / OpenAPIDeleteRes | system.cOpenAPI.Delete | admin/system/openapi | Delete | /api/v1/admin/open-api |
| POST | /api/v1/admin/open-api/apis/save | OpenAPISaveReq / OpenAPISaveRes | system.cOpenAPI.Save | admin/system/openapi | Create / Update | /api/v1/admin/open-api |
| GET | /api/v1/admin/open-api/options | OpenAPIOptionsReq / OpenAPIOptionsRes | system.cOpenAPI.Options | admin/system/openapi | Options | /api/v1/admin/open-api |
| GET | /api/v1/admin/open-api/tokens | OpenAPITokenListReq / OpenAPITokenListRes | system.cOpenAPI.Tokens | admin/system/tokens | GetList | /api/v1/admin/open-api |
| POST | /api/v1/admin/open-api/tokens/delete | OpenAPITokenDeleteReq / OpenAPITokenDeleteRes | system.cOpenAPI.DeleteToken | admin/system/tokens | Delete | /api/v1/admin/open-api |
| POST | /api/v1/admin/open-api/tokens/rotate | OpenAPITokenRotateReq / OpenAPITokenRotateRes | system.cOpenAPI.RotateToken | admin/system/tokens | Rotate | /api/v1/admin/open-api |
| POST | /api/v1/admin/open-api/tokens/save | OpenAPITokenSaveReq / OpenAPITokenSaveRes | system.cOpenAPI.SaveToken | admin/system/tokens | Create / Update | /api/v1/admin/open-api |
| GET | /api/v1/admin/oper-log/list | OperLogListReq / OperLogListRes | monitor.cOperLog.List | admin/monitor/operlog | GetList | /api/v1/admin/oper-log |
| GET | /api/v1/admin/oper-log/modules | OperLogModulesReq / OperLogModulesRes | monitor.cOperLog.Modules | admin/monitor/operlog | Modules | /api/v1/admin/oper-log |
| GET | /api/v1/admin/oper-log/tenant-activities | OperLogTenantActivitiesReq / OperLogTenantActivitiesRes | monitor.cOperLog.TenantActivities | admin/monitor/operlog | TenantActivities | /api/v1/admin/oper-log |
| GET | /api/v1/admin/platform/agent-manager/environments | PlatformRuntimeEnvironmentListReq / PlatformRuntimeEnvironmentListRes | agentmanager.cAgentManager.PlatformRuntimeEnvironmentList | admin/agentmanager/platformenvironment | GetList | /api/v1/admin/platform/agent-manager |
| POST | /api/v1/admin/platform/agent-manager/environments/delete | PlatformRuntimeEnvironmentDeleteReq / PlatformRuntimeEnvironmentDeleteRes | agentmanager.cAgentManager.PlatformRuntimeEnvironmentDelete | admin/agentmanager/platformenvironment | Delete | /api/v1/admin/platform/agent-manager |
| POST | /api/v1/admin/platform/agent-manager/environments/save | PlatformRuntimeEnvironmentSaveReq / PlatformRuntimeEnvironmentSaveRes | agentmanager.cAgentManager.PlatformRuntimeEnvironmentSave | admin/agentmanager/platformenvironment | Create / Update | /api/v1/admin/platform/agent-manager |
| POST | /api/v1/admin/platform/agent-manager/environments/status | PlatformRuntimeEnvironmentStatusReq / PlatformRuntimeEnvironmentStatusRes | agentmanager.cAgentManager.PlatformRuntimeEnvironmentStatus | admin/agentmanager/platformenvironment | Status | /api/v1/admin/platform/agent-manager |
| GET | /api/v1/admin/platform/agent-manager/gateway-certificate | PlatformGatewayCertificateStatusReq / PlatformGatewayCertificateStatusRes | agentmanager.cAgentManager.PlatformGatewayCertificateStatus | admin/agentmanager/platformgatewaycertificate | Status | /api/v1/admin/platform/agent-manager |
| POST | /api/v1/admin/platform/agent-manager/gateway-certificate/save | PlatformGatewayCertificateSaveReq / PlatformGatewayCertificateSaveRes | agentmanager.cAgentManager.PlatformGatewayCertificateSave | admin/agentmanager/platformgatewaycertificate | Update | /api/v1/admin/platform/agent-manager |
| GET | /api/v1/admin/platform/agent-manager/tenants/options | PlatformTenantOptionsReq / PlatformTenantOptionsRes | agentmanager.cAgentManager.PlatformTenantOptions | admin/agentmanager/platformtenant | Options | /api/v1/admin/platform/agent-manager |
| GET | /api/v1/admin/platform/backup/download | TenantBackupDownloadReq / TenantBackupDownloadRes | tenant.cTenantBackup.Download | admin/tenant/backup | Download | /api/v1/admin/platform/backup |
| POST | /api/v1/admin/platform/backup/export | TenantBackupExportReq / TenantBackupExportRes | tenant.cTenantBackup.Export | admin/tenant/backup | Export | /api/v1/admin/platform/backup |
| GET | /api/v1/admin/platform/backup/list | TenantBackupListReq / TenantBackupListRes | tenant.cTenantBackup.List | admin/tenant/backup | GetList | /api/v1/admin/platform/backup |
| POST | /api/v1/admin/platform/backup/member-restore/create | TenantMemberRestoreCreateReq / TenantMemberRestoreCreateRes | tenant.cTenantBackup.MemberRestoreCreate | admin/tenant/memberrestore | Create | /api/v1/admin/platform/backup |
| GET | /api/v1/admin/platform/backup/member-restore/detail | TenantMemberRestoreDetailReq / TenantMemberRestoreDetailRes | tenant.cTenantBackup.MemberRestoreDetail | admin/tenant/memberrestore | GetOne | /api/v1/admin/platform/backup |
| GET | /api/v1/admin/platform/backup/member-restore/list | TenantMemberRestoreListReq / TenantMemberRestoreListRes | tenant.cTenantBackup.MemberRestoreList | admin/tenant/memberrestore | GetList | /api/v1/admin/platform/backup |
| POST | /api/v1/admin/platform/backup/restore | TenantBackupRestoreReq / TenantBackupRestoreRes | tenant.cTenantBackup.Restore | admin/tenant/backup | Restore | /api/v1/admin/platform/backup |
| GET | /api/v1/admin/platform/backup/restore/list | TenantRestoreListReq / TenantRestoreListRes | tenant.cTenantBackup.RestoreList | admin/tenant/restore | GetList | /api/v1/admin/platform/backup |
| POST | /api/v1/admin/platform/commerce/contract/batch-review | CommerceContractBatchReviewReq / CommerceContractBatchReviewRes | commerce.cCommerce.ContractBatchReview | admin/commerce/contract | BatchReview | /api/v1/admin/platform/commerce |
| GET | /api/v1/admin/platform/commerce/contract/list | CommerceContractListReq / CommerceContractListRes | commerce.cCommerce.ContractList | admin/commerce/contract | GetList | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/contract/save | CommerceContractSaveReq / CommerceContractSaveRes | commerce.cCommerce.ContractSave | admin/commerce/contract | Create / Update | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/contract/status | CommerceContractStatusReq / CommerceContractStatusRes | commerce.cCommerce.ContractStatus | admin/commerce/contract | Status | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/invoice/apply | CommerceInvoiceApplyReq / CommerceInvoiceApplyRes | commerce.cCommerce.InvoiceApply | admin/commerce/invoice | Apply | /api/v1/admin/platform/commerce |
| GET | /api/v1/admin/platform/commerce/invoice/list | CommerceInvoiceListReq / CommerceInvoiceListRes | commerce.cCommerce.InvoiceList | admin/commerce/invoice | GetList | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/invoice/status | CommerceInvoiceStatusReq / CommerceInvoiceStatusRes | commerce.cCommerce.InvoiceStatus | admin/commerce/invoice | Status | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/order/batch-close | CommerceOrderBatchCloseReq / CommerceOrderBatchCloseRes | commerce.cCommerce.OrderBatchClose | admin/commerce/order | BatchClose | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/order/close | CommerceOrderCloseReq / CommerceOrderCloseRes | commerce.cCommerce.OrderClose | admin/commerce/order | Close | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/order/create | CommerceOrderCreateReq / CommerceOrderCreateRes | commerce.cCommerce.OrderCreate | admin/commerce/order | Create | /api/v1/admin/platform/commerce |
| GET | /api/v1/admin/platform/commerce/order/list | CommerceOrderListReq / CommerceOrderListRes | commerce.cCommerce.OrderList | admin/commerce/order | GetList | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/order/pay | CommerceOrderPayReq / CommerceOrderPayRes | commerce.cCommerce.OrderPay | admin/commerce/order | Pay | /api/v1/admin/platform/commerce |
| GET | /api/v1/admin/platform/commerce/payment/channel-list | CommercePaymentChannelListReq / CommercePaymentChannelListRes | commerce.cCommerce.PaymentChannelList | admin/commerce/channels | GetList | /api/v1/admin/platform/commerce |
| GET | /api/v1/admin/platform/commerce/payment/config | CommercePaymentConfigReq / CommercePaymentConfigRes | commerce.cCommerce.PaymentConfig | admin/commerce/paymentconfig | CommercePaymentConfig | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/payment/config/save | CommercePaymentConfigSaveReq / CommercePaymentConfigSaveRes | commerce.cCommerce.PaymentConfigSave | admin/commerce/paymentconfig | Update | /api/v1/admin/platform/commerce |
| GET | /api/v1/admin/platform/commerce/payment/list | CommercePaymentListReq / CommercePaymentListRes | commerce.cCommerce.PaymentList | admin/commerce/payment | GetList | /api/v1/admin/platform/commerce |
| POST | /api/v1/admin/platform/commerce/refund/create | CommerceRefundCreateReq / CommerceRefundCreateRes | commerce.cCommerce.RefundCreate | admin/commerce/refund | Create | /api/v1/admin/platform/commerce |
| GET | /api/v1/admin/platform/commerce/refund/list | CommerceRefundListReq / CommerceRefundListRes | commerce.cCommerce.RefundList | admin/commerce/refund | GetList | /api/v1/admin/platform/commerce |
| GET | /api/v1/admin/platform/gen/column/list | GenColumnListReq / GenColumnListRes | devtool.cGen.ColumnList | admin/devtool/columns | GetList | /api/v1/admin/platform/gen |
| POST | /api/v1/admin/platform/gen/create-table | GenCreateTableReq / GenCreateTableRes | devtool.cGen.CreateTable | admin/devtool/gen | CreateTable | /api/v1/admin/platform/gen |
| POST | /api/v1/admin/platform/gen/delete | GenCodesDeleteReq / GenCodesDeleteRes | devtool.cGen.Delete | admin/devtool/gen | Delete | /api/v1/admin/platform/gen |
| GET | /api/v1/admin/platform/gen/detail | GenDetailReq / GenDetailRes | devtool.cGen.Detail | admin/devtool/gen | GetOne | /api/v1/admin/platform/gen |
| POST | /api/v1/admin/platform/gen/edit | GenCodesEditReq / GenCodesEditRes | devtool.cGen.Edit | admin/devtool/gen | Create / Update | /api/v1/admin/platform/gen |
| POST | /api/v1/admin/platform/gen/execute | GenExecuteReq / GenExecuteRes | devtool.cGen.Execute | admin/devtool/gen | Execute | /api/v1/admin/platform/gen |
| GET | /api/v1/admin/platform/gen/list | GenCodesListReq / GenCodesListRes | devtool.cGen.List | admin/devtool/gen | GetList | /api/v1/admin/platform/gen |
| GET | /api/v1/admin/platform/gen/preview | GenPreviewReq / GenPreviewRes | devtool.cGen.Preview | admin/devtool/gen | Preview | /api/v1/admin/platform/gen |
| GET | /api/v1/admin/platform/gen/selects | GenSelectsReq / GenSelectsRes | devtool.cGen.Selects | admin/devtool/gen | Selects | /api/v1/admin/platform/gen |
| POST | /api/v1/admin/platform/gen/sync-columns | GenSyncColumnsReq / GenSyncColumnsRes | devtool.cGen.SyncColumns | admin/devtool/gen | SyncColumns | /api/v1/admin/platform/gen |
| GET | /api/v1/admin/platform/gen/table/list | GenTableListReq / GenTableListRes | devtool.cGen.TableList | admin/devtool/tables | GetList | /api/v1/admin/platform/gen |
| POST | /api/v1/admin/platform/package/delete | TenantPackageDeleteReq / TenantPackageDeleteRes | tenant.cTenantPackage.Delete | admin/tenant/packages | Delete | /api/v1/admin/platform/package |
| GET | /api/v1/admin/platform/package/detail | TenantPackageDetailReq / TenantPackageDetailRes | tenant.cTenantPackage.Detail | admin/tenant/packages | GetOne | /api/v1/admin/platform/package |
| POST | /api/v1/admin/platform/package/edit | TenantPackageEditReq / TenantPackageEditRes | tenant.cTenantPackage.Edit | admin/tenant/packages | Create / Update | /api/v1/admin/platform/package |
| GET | /api/v1/admin/platform/package/list | TenantPackageListReq / TenantPackageListRes | tenant.cTenantPackage.List | admin/tenant/packages | GetList | /api/v1/admin/platform/package |
| POST | /api/v1/admin/platform/package/status | TenantPackageStatusReq / TenantPackageStatusRes | tenant.cTenantPackage.SetStatus | admin/tenant/packages | Status | /api/v1/admin/platform/package |
| POST | /api/v1/admin/platform/package/sync | TenantPackageSyncReq / TenantPackageSyncRes | tenant.cTenantPackage.Sync | admin/tenant/packages | Sync | /api/v1/admin/platform/package |
| GET | /api/v1/admin/platform/package/sync-preview | TenantPackageSyncPreviewReq / TenantPackageSyncPreviewRes | tenant.cTenantPackage.SyncPreview | admin/tenant/packages | SyncPreview | /api/v1/admin/platform/package |
| POST | /api/v1/admin/platform/tenant/admin-password/reset | TenantAdminPasswordResetReq / TenantAdminPasswordResetRes | tenant.cTenant.ResetAdminPassword | admin/tenant/admin | PasswordReset | /api/v1/admin/platform/tenant |
| GET | /api/v1/admin/platform/tenant/admins | TenantAdminListReq / TenantAdminListRes | tenant.cTenant.Admins | admin/tenant/admin | GetList | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/archive | TenantArchiveReq / TenantArchiveRes | tenant.cTenant.Archive | admin/tenant/tenant | Archive | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/batch-status | TenantBatchStatusReq / TenantBatchStatusRes | tenant.cTenant.BatchStatus | admin/tenant/tenant | BatchStatus | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/delete | TenantDeleteReq / TenantDeleteRes | tenant.cTenant.Delete | admin/tenant/tenant | Delete | /api/v1/admin/platform/tenant |
| GET | /api/v1/admin/platform/tenant/detail | TenantDetailReq / TenantDetailRes | tenant.cTenant.Detail | admin/tenant/tenant | GetOne | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/edit | TenantEditReq / TenantEditRes | tenant.cTenant.Edit | admin/tenant/tenant | Create / Update | /api/v1/admin/platform/tenant |
| GET | /api/v1/admin/platform/tenant/list | TenantListReq / TenantListRes | tenant.cTenant.List | admin/tenant/tenant | GetList | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/maintenance | TenantMaintenanceReq / TenantMaintenanceRes | tenant.cTenant.SetMaintenance | admin/tenant/tenant | Maintenance | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/platform-maintenance | TenantPlatformMaintenanceReq / TenantPlatformMaintenanceRes | tenant.cTenant.SetPlatformMaintenance | admin/tenant/tenant | PlatformMaintenance | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/provision/cancel | TenantProvisionCancelReq / TenantProvisionCancelRes | tenant.cTenant.ProvisionCancel | admin/tenant/provision | Cancel | /api/v1/admin/platform/tenant |
| GET | /api/v1/admin/platform/tenant/provision/list | TenantProvisionListReq / TenantProvisionListRes | tenant.cTenant.ProvisionList | admin/tenant/provision | GetList | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/provision/retry | TenantProvisionRetryReq / TenantProvisionRetryRes | tenant.cTenant.ProvisionRetry | admin/tenant/provision | Retry | /api/v1/admin/platform/tenant |
| GET | /api/v1/admin/platform/tenant/purged/list | TenantPurgedListReq / TenantPurgedListRes | tenant.cTenant.PurgedList | admin/tenant/purged | GetList | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/quota | TenantQuotaEditReq / TenantQuotaEditRes | tenant.cTenant.QuotaEdit | admin/tenant/quota | Update | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/renew | TenantRenewReq / TenantRenewRes | tenant.cTenant.Renew | admin/tenant/tenant | Renew | /api/v1/admin/platform/tenant |
| GET | /api/v1/admin/platform/tenant/renew-records | TenantRenewRecordListReq / TenantRenewRecordListRes | tenant.cTenant.RenewRecords | admin/tenant/renewrecords | GetList | /api/v1/admin/platform/tenant |
| GET | /api/v1/admin/platform/tenant/stats | TenantStatsReq / TenantStatsRes | tenant.cTenant.Stats | admin/tenant/tenant | Stats | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/platform/tenant/status | TenantStatusReq / TenantStatusRes | tenant.cTenant.SetStatus | admin/tenant/tenant | Status | /api/v1/admin/platform/tenant |
| POST | /api/v1/admin/post/delete | PostDeleteReq / PostDeleteRes | system.cPost.Delete | admin/system/post | Delete | /api/v1/admin/post |
| POST | /api/v1/admin/post/edit | PostEditReq / PostEditRes | system.cPost.Edit | admin/system/post | Create / Update | /api/v1/admin/post |
| GET | /api/v1/admin/post/list | PostListReq / PostListRes | system.cPost.List | admin/system/post | GetList | /api/v1/admin/post |
| POST | /api/v1/admin/post/status | PostStatusReq / PostStatusRes | system.cPost.SetStatus | admin/system/post | Status | /api/v1/admin/post |
| GET | /api/v1/admin/profiling/analysis | ServerProfilingAnalysisReq / ProfilingAnalysisRes | monitor.cServerProfiling.Analysis | admin/monitor/profiling | Analysis | /api/v1/admin/profiling |
| POST | /api/v1/admin/profiling/collect | ServerProfilingCollectReq / ProfilingCollectRes | monitor.cServerProfiling.Collect | admin/monitor/profiling | Collect | /api/v1/admin/profiling |
| POST | /api/v1/admin/profiling/delete | ServerProfilingDeleteReq / ProfilingDeleteRes | monitor.cServerProfiling.Delete | admin/monitor/profiling | Delete | /api/v1/admin/profiling |
| GET | /api/v1/admin/profiling/download | ServerProfilingDownloadReq / ProfilingDownloadRes | monitor.cServerProfiling.Download | admin/monitor/profiling | Download | /api/v1/admin/profiling |
| GET | /api/v1/admin/profiling/list | ServerProfilingListReq / ProfilingListRes | monitor.cServerProfiling.List | admin/monitor/profiling | GetList | /api/v1/admin/profiling |
| GET | /api/v1/admin/profiling/targets | ServerProfilingTargetsReq / ProfilingTargetsRes | monitor.cServerProfiling.Targets | admin/monitor/profiling | Targets | /api/v1/admin/profiling |
| POST | /api/v1/admin/queue/cancel | QueueCancelReq / QueueCancelRes | system.cQueue.Cancel | admin/system/queue | Cancel | /api/v1/admin/queue |
| GET | /api/v1/admin/queue/list | QueueListReq / QueueListRes | system.cQueue.List | admin/system/queue | GetList | /api/v1/admin/queue |
| GET | /api/v1/admin/queue/overview | QueueOverviewReq / QueueOverviewRes | system.cQueue.Overview | admin/system/queue | Overview | /api/v1/admin/queue |
| POST | /api/v1/admin/queue/retry | QueueRetryReq / QueueRetryRes | system.cQueue.Retry | admin/system/queue | Retry | /api/v1/admin/queue |
| GET | /api/v1/admin/reference/options | ReferenceOptionsReq / ReferenceOptionsRes | system.cReference.Options | admin/system/reference | Options | /api/v1/admin/reference |
| POST | /api/v1/admin/role/delete | RoleDeleteReq / RoleDeleteRes | system.cRole.Delete | admin/system/role | Delete | /api/v1/admin/role |
| GET | /api/v1/admin/role/list | RoleListReq / RoleListRes | system.cRole.List | admin/system/role | GetList | /api/v1/admin/role |
| POST | /api/v1/admin/role/members/add | RoleMembersAddReq / RoleMembersAddRes | system.cRole.AddMembers | admin/system/role | MembersAdd | /api/v1/admin/role |
| POST | /api/v1/admin/role/members/remove | RoleMembersRemoveReq / RoleMembersRemoveRes | system.cRole.RemoveMembers | admin/system/role | MembersRemove | /api/v1/admin/role |
| POST | /api/v1/admin/role/permissions | RolePermissionSaveReq / RolePermissionSaveRes | system.cRole.SavePermissions | admin/system/role | Create / Update | /api/v1/admin/role |
| POST | /api/v1/admin/role/scope-preview | RoleScopePreviewReq / RoleScopePreviewRes | system.cRole.ScopePreview | admin/system/role | ScopePreview | /api/v1/admin/role |
| POST | /api/v1/admin/role/status | RoleStatusReq / RoleStatusRes | system.cRole.SetStatus | admin/system/role | Status | /api/v1/admin/role |
| GET | /api/v1/admin/role/workspace | RoleWorkspaceReq / RoleWorkspaceRes | system.cRole.Workspace | admin/system/role | Workspace | /api/v1/admin/role |
| POST | /api/v1/admin/server-center/encryption/history-remove | EncryptionHistoryRemoveReq / EncryptionHistoryRemoveRes | servercenter.cEncryption.HistoryRemove | admin/servercenter/encryption | HistoryRemove | /api/v1/admin/server-center |
| POST | /api/v1/admin/server-center/encryption/local-key | EncryptionGenerateKeyReq / EncryptionGenerateKeyRes | servercenter.cEncryption.GenerateLocalKey | admin/servercenter/encryption | GenerateKey | /api/v1/admin/server-center |
| POST | /api/v1/admin/server-center/encryption/rewrap | EncryptionRewrapReq / EncryptionRewrapRes | servercenter.cEncryption.Rewrap | admin/servercenter/encryption | Rewrap | /api/v1/admin/server-center |
| POST | /api/v1/admin/server-center/encryption/save | EncryptionSaveReq / EncryptionSaveRes | servercenter.cEncryption.Save | admin/servercenter/encryption | Update | /api/v1/admin/server-center |
| GET | /api/v1/admin/server-center/encryption/status | EncryptionStatusReq / EncryptionStatusRes | servercenter.cEncryption.Status | admin/servercenter/encryption | Status | /api/v1/admin/server-center |
| GET | /api/v1/admin/server-center/nodes | ServerNodeListReq / ServerNodeListRes | servercenter.cServerCenter.ServerNodeList | admin/servercenter/nodes | GetList | /api/v1/admin/server-center |
| POST | /api/v1/admin/server-center/nodes/sync-master-keys | ServerNodeSyncMasterKeysReq / ServerNodeSyncMasterKeysRes | servercenter.cServerCenter.ServerNodeSyncMasterKeys | admin/servercenter/nodes | SyncMasterKeys | /api/v1/admin/server-center |
| GET | /api/v1/admin/sms/log/list | LogListReq / LogListRes | sms.cSMS.LogList | admin/sms/log | GetList | /api/v1/admin/sms |
| POST | /api/v1/admin/sms/preview | PreviewReq / PreviewRes | sms.cSMS.Preview | admin/sms/sms | Preview | /api/v1/admin/sms |
| POST | /api/v1/admin/sms/send | SendReq / SendRes | sms.cSMS.Send | admin/sms/sms | Send | /api/v1/admin/sms |
| POST | /api/v1/admin/sms/template/delete | TemplateDeleteReq / TemplateDeleteRes | sms.cSMS.TemplateDelete | admin/sms/template | Delete | /api/v1/admin/sms |
| GET | /api/v1/admin/sms/template/list | TemplateListReq / TemplateListRes | sms.cSMS.TemplateList | admin/sms/template | GetList | /api/v1/admin/sms |
| POST | /api/v1/admin/sms/template/save | TemplateSaveReq / TemplateSaveRes | sms.cSMS.TemplateSave | admin/sms/template | Create / Update | /api/v1/admin/sms |
| POST | /api/v1/admin/sms/template/status | TemplateStatusReq / TemplateStatusRes | sms.cSMS.TemplateStatus | admin/sms/template | Status | /api/v1/admin/sms |
| POST | /api/v1/admin/storage-config/default | StorageConfigDefaultReq / StorageConfigDefaultRes | system.cStorageConfig.SetDefault | admin/system/storageconfig | Default | /api/v1/admin/storage-config |
| POST | /api/v1/admin/storage-config/delete | StorageConfigDeleteReq / StorageConfigDeleteRes | system.cStorageConfig.Delete | admin/system/storageconfig | Delete | /api/v1/admin/storage-config |
| POST | /api/v1/admin/storage-config/edit | StorageConfigEditReq / StorageConfigEditRes | system.cStorageConfig.Edit | admin/system/storageconfig | Create / Update | /api/v1/admin/storage-config |
| GET | /api/v1/admin/storage-config/list | StorageConfigListReq / StorageConfigListRes | system.cStorageConfig.List | admin/system/storageconfig | GetList | /api/v1/admin/storage-config |
| POST | /api/v1/admin/storage-config/migrate | StorageConfigMigrateReq / StorageConfigMigrateRes | system.cStorageConfig.Migrate | admin/system/storageconfig | Migrate | /api/v1/admin/storage-config |
| GET | /api/v1/admin/storage-config/migrations | StorageMigrationListReq / StorageMigrationListRes | system.cStorageConfig.Migrations | admin/system/storagemigration | GetList | /api/v1/admin/storage-config |
| POST | /api/v1/admin/storage-config/migrations/stop | StorageMigrationStopReq / StorageMigrationStopRes | system.cStorageConfig.StopMigration | admin/system/storagemigration | Stop | /api/v1/admin/storage-config |
| POST | /api/v1/admin/storage-config/test | StorageConfigTestReq / StorageConfigTestRes | system.cStorageConfig.Test | admin/system/storageconfig | TestConnection | /api/v1/admin/storage-config |
| GET | /api/v1/admin/storage-config/usage | StorageConfigUsageReq / StorageConfigUsageRes | system.cStorageConfig.Usage | admin/system/storageconfig | Usage | /api/v1/admin/storage-config |
| POST | /api/v1/admin/subscription/order/cancel | SubscriptionOrderCancelReq / SubscriptionOrderCancelRes | tenant.cTenantSubscription.OrderCancel | admin/tenant/subscriptionorder | Cancel | /api/v1/admin/subscription |
| GET | /api/v1/admin/subscription/order/list | SubscriptionOrderListReq / SubscriptionOrderListRes | tenant.cTenantSubscription.OrderList | admin/tenant/subscriptionorder | GetList | /api/v1/admin/subscription |
| GET | /api/v1/admin/subscription/overview | SubscriptionOverviewReq / SubscriptionOverviewRes | tenant.cTenantSubscription.Overview | admin/tenant/subscription | Overview | /api/v1/admin/subscription |
| POST | /api/v1/admin/subscription/renew | SubscriptionRenewReq / SubscriptionRenewRes | tenant.cTenantSubscription.Renew | admin/tenant/subscription | Renew | /api/v1/admin/subscription |
| POST | /api/v1/admin/table-export/file | TableExportFileReq / TableExportFileRes | common.cTableExport.File | admin/common/tableexport | File | /api/v1/admin/table-export |
| POST | /api/v1/admin/user/avatar/upload | UserAvatarUploadReq / UserAvatarUploadRes | system.cUser.UploadAvatar | admin/system/user | AvatarUpload | /api/v1/admin/user |
| POST | /api/v1/admin/user/change-password | UserChangePasswordReq / UserChangePasswordRes | system.cUser.ChangePassword | admin/system/user | ChangePassword | /api/v1/admin/user |
| POST | /api/v1/admin/user/delete | UserDeleteReq / UserDeleteRes | system.cUser.Delete | admin/system/user | Delete | /api/v1/admin/user |
| POST | /api/v1/admin/user/dept | UserDeptReq / UserDeptRes | system.cUser.SetDept | admin/system/user | Dept | /api/v1/admin/user |
| POST | /api/v1/admin/user/edit | UserEditReq / UserEditRes | system.cUser.Edit | admin/system/user | Create / Update | /api/v1/admin/user |
| POST | /api/v1/admin/user/import | UserCSVImportReq / UserCSVImportRes | system.cUser.ImportCSV | admin/system/user | CSVImport | /api/v1/admin/user |
| GET | /api/v1/admin/user/info | GetUserInfoReq / GetUserInfoRes | system.cUser.GetUserInfo | admin/system/user | GetUserInfo | /api/v1/admin/user |
| GET | /api/v1/admin/user/list | UserListReq / UserListRes | system.cUser.List | admin/system/user | GetList | /api/v1/admin/user |
| POST | /api/v1/admin/user/lock | UserLockReq / UserLockRes | system.cUser.Lock | admin/system/user | Lock | /api/v1/admin/user |
| GET | /api/v1/admin/user/mfa | UserMfaStatusReq / UserMfaStatusRes | system.cUser.MfaStatus | admin/system/user | MfaStatus | /api/v1/admin/user |
| POST | /api/v1/admin/user/mfa/disable | UserMfaDisableReq / UserMfaDisableRes | system.cUser.MfaDisable | admin/system/user | MfaDisable | /api/v1/admin/user |
| POST | /api/v1/admin/user/mfa/enable | UserMfaEnableReq / UserMfaEnableRes | system.cUser.MfaEnable | admin/system/user | MfaEnable | /api/v1/admin/user |
| POST | /api/v1/admin/user/mfa/recovery-codes | UserMfaRecoveryCodesReq / UserMfaRecoveryCodesRes | system.cUser.MfaRecoveryCodes | admin/system/user | MfaRecoveryCodes | /api/v1/admin/user |
| POST | /api/v1/admin/user/mfa/reset | UserMfaResetReq / UserMfaResetRes | system.cUser.MfaReset | admin/system/user | MfaReset | /api/v1/admin/user |
| POST | /api/v1/admin/user/mfa/setup | UserMfaSetupReq / UserMfaSetupRes | system.cUser.MfaSetup | admin/system/user | MfaSetup | /api/v1/admin/user |
| GET | /api/v1/admin/user/notification-preferences | NotificationPreferencesReq / NotificationPreferencesRes | system.cUser.GetNotificationPreferences | admin/system/user | NotificationPreferences | /api/v1/admin/user |
| POST | /api/v1/admin/user/notification-preferences | NotificationPreferencesUpdateReq / NotificationPreferencesUpdateRes | system.cUser.UpdateNotificationPreferences | admin/system/user | NotificationPreferencesUpdate | /api/v1/admin/user |
| POST | /api/v1/admin/user/password-change-request | UserPasswordChangeRequestReq / UserPasswordChangeRequestRes | system.cUser.PasswordChangeRequest | admin/system/user | PasswordChangeRequest | /api/v1/admin/user |
| GET | /api/v1/admin/user/preferences | UserPreferencesReq / UserPreferencesRes | system.cUser.GetPreferences | admin/system/preferences | GetOne | /api/v1/admin/user |
| POST | /api/v1/admin/user/preferences | UserPreferencesSaveReq / UserPreferencesSaveRes | system.cUser.SavePreferences | admin/system/preferences | Update | /api/v1/admin/user |
| GET | /api/v1/admin/user/profile | UserProfileReq / UserProfileRes | system.cUser.GetProfile | admin/system/user | Profile | /api/v1/admin/user |
| POST | /api/v1/admin/user/profile | UserProfileUpdateReq / UserProfileUpdateRes | system.cUser.UpdateProfile | admin/system/user | ProfileUpdate | /api/v1/admin/user |
| POST | /api/v1/admin/user/profile/avatar | UserProfileAvatarReq / UserProfileAvatarRes | system.cUser.SetProfileAvatar | admin/system/user | ProfileAvatar | /api/v1/admin/user |
| POST | /api/v1/admin/user/reset-password | UserResetPasswordReq / UserResetPasswordRes | system.cUser.ResetPassword | admin/system/user | ResetPassword | /api/v1/admin/user |
| POST | /api/v1/admin/user/restore-rename-handled | UserRestoreRenameHandledReq / UserRestoreRenameHandledRes | system.cUser.RestoreRenameHandled | admin/system/user | RestoreRenameHandled | /api/v1/admin/user |
| GET | /api/v1/admin/user/security | UserSecurityReq / UserSecurityRes | system.cUser.Security | admin/system/user | Security | /api/v1/admin/user |
| POST | /api/v1/admin/user/security | UserManageSecurityReq / UserManageSecurityRes | system.cUser.ManageSecurity | admin/system/user | ManageSecurity | /api/v1/admin/user |
| POST | /api/v1/admin/user/status | UserStatusReq / UserStatusRes | system.cUser.SetStatus | admin/system/user | Status | /api/v1/admin/user |
| POST | /api/v1/admin/user/unlock | UserUnlockReq / UserUnlockRes | system.cUser.Unlock | admin/system/user | Unlock | /api/v1/admin/user |
| POST | /api/v1/admin/user/verify-contact | UserVerifyContactReq / UserVerifyContactRes | system.cUser.VerifyContact | admin/system/user | VerifyContact | /api/v1/admin/user |
| GET | /api/v1/attachment/download | DownloadReq / DownloadRes | attachment.cAttachment.Download | api/attachment | Download | /api/v1 |
| GET | /api/v1/captcha | CaptchaReq / CaptchaRes | captcha.cCaptcha.Issue | api/captcha | Captcha | /api/v1 |
| GET | /api/v1/cms/article/detail | PortalArticleDetailReq / PortalArticleDetailRes | content.cPortal.ArticleDetail | api/content | PortalArticleDetail | /api/v1 |
| GET | /api/v1/cms/articles | PortalArticleListReq / PortalArticleListRes | content.cPortal.ArticleList | api/content | PortalArticleList | /api/v1 |
| GET | /api/v1/cms/home | PortalHomeReq / PortalHomeRes | content.cPortal.Home | api/content | PortalHome | /api/v1 |
| GET | /api/v1/configfiles/{format}/{appId}/{cluster}/{namespace} | RawConfigReq / RawConfigRes | config.cConfig.Raw | api/config | RawConfig | /api/v1 |
| GET | /api/v1/configs/{appId}/{cluster}/{namespace} | ConfigReq / ConfigRes | config.cConfig.Get | api/config | Config | /api/v1 |
| GET | /api/v1/docs/detail | DetailReq / DetailRes | docs.cDocs.Detail | api/docs | GetOne | /api/v1 |
| GET | /api/v1/docs/documents | DocumentsReq / DocumentsRes | docs.cDocs.Documents | api/docs | Documents | /api/v1 |
| GET | /api/v1/docs/search | SearchReq / SearchRes | docs.cDocs.Search | api/docs | Search | /api/v1 |
| GET | /api/v1/docs/tree | TreeReq / TreeRes | docs.cDocs.Tree | api/docs | Tree | /api/v1 |
| GET | /api/v1/health | HealthReq / HealthRes | health.cHealth.Check | api/health | Health | /api/v1 |
| GET | /api/v1/health/live | LiveReq / LiveRes | health.cHealth.Live | api/health | Live | /api/v1 |
| POST | /api/v1/job/trigger | TriggerReq / TriggerRes | job.cJob.Trigger | api/job | Trigger | /api/v1 |
| POST | /api/v1/member/account/delete | AccountDeleteReq / AuthEmptyRes | member.cMember.AccountDelete | api/member | AccountDelete | /api/v1 |
| GET | /api/v1/member/auth/options | AuthOptionsReq / AuthOptionsRes | member.cMember.AuthOptions | api/member | AuthOptions | /api/v1 |
| GET | /api/v1/member/balance/logs | BalanceLogsReq / BalanceLogsRes | member.cMember.BalanceLogs | api/member | BalanceLogs | /api/v1 |
| POST | /api/v1/member/checkin | CheckinReq / CheckinRes | member.cMember.Checkin | api/member | Checkin | /api/v1 |
| GET | /api/v1/member/checkin/status | CheckinStatusReq / CheckinRes | member.cMember.CheckinStatus | api/member | CheckinStatus | /api/v1 |
| POST | /api/v1/member/email/change | EmailChangeReq / AuthEmptyRes | member.cMember.EmailChange | api/member | EmailChange | /api/v1 |
| POST | /api/v1/member/email/code | EmailCodeReq / EmailCodeRes | member.cMember.EmailCode | api/member | EmailCode | /api/v1 |
| POST | /api/v1/member/email/unbind | EmailUnbindReq / AuthEmptyRes | member.cMember.EmailUnbind | api/member | EmailUnbind | /api/v1 |
| POST | /api/v1/member/identities/bind/confirm | AuthBindReq / AuthEmptyRes | member.cMember.AuthBind | api/member | AuthBind | /api/v1 |
| POST | /api/v1/member/identities/unbind | AuthUnbindReq / AuthEmptyRes | member.cMember.AuthUnbind | api/member | AuthUnbind | /api/v1 |
| POST | /api/v1/member/login | PortalMemberLoginReq / PortalMemberLoginRes | member.cMember.MemberLogin | api/member | PortalMemberLogin | /api/v1 |
| POST | /api/v1/member/logout | AuthLogoutReq / AuthEmptyRes | member.cMember.AuthLogout | api/member | AuthLogout | /api/v1 |
| GET | /api/v1/member/menus | MenusReq / MenusRes | member.cMember.Menus | api/member | Menus | /api/v1 |
| GET | /api/v1/member/mfa | MfaStatusReq / MfaStatusRes | member.cMember.MfaStatus | api/member | MfaStatus | /api/v1 |
| POST | /api/v1/member/mfa/disable | MfaDisableReq / AuthEmptyRes | member.cMember.MfaDisable | api/member | MfaDisable | /api/v1 |
| POST | /api/v1/member/mfa/enable | MfaEnableReq / MfaRecoveryCodesRes | member.cMember.MfaEnable | api/member | MfaEnable | /api/v1 |
| POST | /api/v1/member/mfa/recovery-codes | MfaRecoveryCodesReq / MfaRecoveryCodesRes | member.cMember.MfaRecoveryCodes | api/member | MfaRecoveryCodes | /api/v1 |
| POST | /api/v1/member/mfa/setup | MfaSetupReq / MfaSetupRes | member.cMember.MfaSetup | api/member | MfaSetup | /api/v1 |
| POST | /api/v1/member/mfa/verify | MfaVerifyReq / AuthCompleteRes | member.cMember.MfaVerify | api/member | MfaVerify | /api/v1 |
| GET | /api/v1/member/notices | NoticesReq / NoticesRes | member.cMember.Notices | api/member | Notices | /api/v1 |
| POST | /api/v1/member/notices/read | NoticeReadReq / NoticeReadRes | member.cMember.NoticeRead | api/member | NoticeRead | /api/v1 |
| POST | /api/v1/member/oauth/callback/apple/{appRef} | AuthAppleCallbackReq / AuthAppleCallbackRes | member.cMember.AuthAppleCallback | api/member | AuthAppleCallback | /api/v1 |
| GET | /api/v1/member/oauth/callback/{provider}/{appRef} | AuthCallbackReq / AuthCallbackRes | member.cMember.AuthCallback | api/member | AuthCallback | /api/v1 |
| POST | /api/v1/member/oauth/complete | AuthCompleteReq / AuthCompleteRes | member.cMember.AuthComplete | api/member | AuthComplete | /api/v1 |
| GET | /api/v1/member/oauth/entry | AuthEntryReq / AuthEntryRes | member.cMember.AuthEntry | api/member | AuthEntry | /api/v1 |
| POST | /api/v1/member/oauth/events/alipay/{appRef}/{scope} | AlipayNotificationReq / AuthEmptyRes | member.cMember.AlipayNotification | api/member | AlipayNotification | /api/v1 |
| POST | /api/v1/member/oauth/events/apple/{appRef}/{scope} | AppleNotificationReq / AuthEmptyRes | member.cMember.AppleNotification | api/member | AppleNotification | /api/v1 |
| POST | /api/v1/member/oauth/jsapi/code | AuthJSAPIReq / AuthJSAPIRes | member.cMember.AuthJSAPI | api/member | AuthJSAPI | /api/v1 |
| POST | /api/v1/member/oauth/register/confirm | AuthRegisterReq / AuthCompleteRes | member.cMember.AuthRegister | api/member | AuthRegister | /api/v1 |
| GET | /api/v1/member/oauth/resume | AuthResumeReq / AuthResumeRes | member.cMember.AuthResume | api/member | AuthResume | /api/v1 |
| POST | /api/v1/member/oauth/start | AuthStartReq / AuthStartRes | member.cMember.AuthStart | api/member | AuthStart | /api/v1 |
| POST | /api/v1/member/password/change | ChangePasswordReq / ChangePasswordRes | member.cMember.ChangePassword | api/member | ChangePassword | /api/v1 |
| GET | /api/v1/member/password/forgot/options | PasswordForgotOptionsReq / PasswordForgotOptionsRes | member.cMember.PasswordForgotOptions | api/member | PasswordForgotOptions | /api/v1 |
| POST | /api/v1/member/password/forgot/reset | PasswordForgotResetReq / PasswordForgotResetRes | member.cMember.PasswordForgotReset | api/member | PasswordForgotReset | /api/v1 |
| POST | /api/v1/member/password/forgot/send | PasswordForgotSendReq / PasswordForgotSendRes | member.cMember.PasswordForgotSend | api/member | PasswordForgotSend | /api/v1 |
| POST | /api/v1/member/password/set | AuthSetPasswordReq / AuthEmptyRes | member.cMember.AuthSetPassword | api/member | AuthSetPassword | /api/v1 |
| POST | /api/v1/member/phone/bind | PhoneBindReq / AuthEmptyRes | member.cMember.PhoneBind | api/member | PhoneBind | /api/v1 |
| POST | /api/v1/member/phone/change | PhoneChangeReq / AuthEmptyRes | member.cMember.PhoneChange | api/member | PhoneChange | /api/v1 |
| POST | /api/v1/member/phone/unbind | PhoneUnbindReq / AuthEmptyRes | member.cMember.PhoneUnbind | api/member | PhoneUnbind | /api/v1 |
| GET | /api/v1/member/points/logs | PointsLogsReq / PointsLogsRes | member.cMember.PointsLogs | api/member | PointsLogs | /api/v1 |
| GET | /api/v1/member/profile | PortalMemberProfileReq / PortalMemberProfileRes | member.cMember.MemberProfile | api/member | PortalMemberProfile | /api/v1 |
| POST | /api/v1/member/profile/update | UpdateProfileReq / UpdateProfileRes | member.cMember.UpdateProfile | api/member | UpdateProfile | /api/v1 |
| POST | /api/v1/member/qr/approve | QRApproveReq / QRRes | member.cMember.QRApprove | api/member | QRApprove | /api/v1 |
| POST | /api/v1/member/qr/cancel | QRCancelReq / QRRes | member.cMember.QRCancel | api/member | QRCancel | /api/v1 |
| POST | /api/v1/member/qr/complete | QRCompleteReq / AuthCompleteRes | member.cMember.QRComplete | api/member | QRComplete | /api/v1 |
| GET | /api/v1/member/qr/confirm | QRConfirmReq / AuthEntryRes | member.cMember.QRConfirm | api/member | QRConfirm | /api/v1 |
| POST | /api/v1/member/qr/mobile/start | QRMobileStartReq / AuthStartRes | member.cMember.QRMobileStart | api/member | QRMobileStart | /api/v1 |
| POST | /api/v1/member/qr/register/confirm | QRRegisterReq / AuthCompleteRes | member.cMember.QRRegister | api/member | QRRegister | /api/v1 |
| GET | /api/v1/member/qr/scan | QRScanReq / AuthEntryRes | member.cMember.QRScan | api/member | QRScan | /api/v1 |
| POST | /api/v1/member/qr/start | QRStartReq / QRRes | member.cMember.QRStart | api/member | QRStart | /api/v1 |
| GET | /api/v1/member/qr/status | QRStatusReq / QRRes | member.cMember.QRStatus | api/member | QRStatus | /api/v1 |
| POST | /api/v1/member/register | PortalMemberRegisterReq / PortalMemberRegisterRes | member.cMember.MemberRegister | api/member | PortalMemberRegister | /api/v1 |
| GET | /api/v1/member/security | AuthSecurityReq / AuthSecurityRes | member.cMember.AuthSecurity | api/member | AuthSecurity | /api/v1 |
| POST | /api/v1/member/security/reauth/password | AuthReauthReq / AuthGrantRes | member.cMember.AuthReauth | api/member | AuthReauth | /api/v1 |
| POST | /api/v1/member/sms/register/confirm | SMSRegisterReq / AuthCompleteRes | member.cMember.SMSRegister | api/member | SMSRegister | /api/v1 |
| POST | /api/v1/member/sms/send | SMSSendReq / SMSSendRes | member.cMember.SMSSend | api/member | SMSSend | /api/v1 |
| POST | /api/v1/member/sms/verify | SMSVerifyReq / AuthCompleteRes | member.cMember.SMSVerify | api/member | SMSVerify | /api/v1 |
| GET | /api/v1/notifications/v2 | NotificationsReq / NotificationsRes | config.cConfig.Notifications | api/config | Notifications | /api/v1 |
| POST | /api/v1/payment/alipay/callback | CommerceAlipayCallbackReq / CommercePaymentCallbackRes | commerce.cCommerce.AlipayCallback | admin/commerce/callback | AlipayCallback | /api/v1/payment |
| POST | /api/v1/payment/callback | CommercePaymentCallbackReq / CommercePaymentCallbackRes | commerce.cCommerce.PaymentCallback | admin/commerce/callback | PaymentCallback | /api/v1/payment |
| POST | /api/v1/payment/wechat-pay/callback | CommerceWechatPayCallbackReq / CommercePaymentCallbackRes | commerce.cCommerce.WechatPayCallback | admin/commerce/callback | WechatPayCallback | /api/v1/payment |
| GET | /api/v1/site/config | PortalSiteConfigReq / PortalSiteConfigRes | content.cPortal.SiteConfig | api/content | PortalSiteConfig | /api/v1 |
| GET | /api/v1/site/legal | PortalLegalReq / PortalLegalRes | content.cPortal.Legal | api/content | PortalLegal | /api/v1 |
| GET | /api/v1/site/legal/versions | PortalLegalVersionsReq / PortalLegalVersionsRes | content.cPortal.LegalVersions | api/content | PortalLegalVersions | /api/v1 |
| GET | /api/v1/tenant/config | TenantPublicConfigReq / TenantPublicConfigRes | tenant.cTenantPublic.Config | admin/tenant/publicconfig | Config | /api/v1/tenant |

## 保存操作

按实际写入分类。第 1 类新增和修改分开，第 2 类仅修改或保存单份配置。包括 53 个以 Edit 或 Save 结尾的请求和流程中心的两个 Save 开头的操作。第 1 类共 44 项，第 2 类共 11 项。原服务列沿用迁移前的包别名，最后一列按新路径顺序列出相应服务方法。

| 分类 | 原路径 | 新路径 | 原服务 | 新服务方法 |
| --- | --- | --- | --- | --- |
| 1 | /api/v1/admin/agent-manager/certificate-authorities/save | /api/v1/admin/agent-manager/certificate-authorities/create , /api/v1/admin/agent-manager/certificate-authorities/update | agentmanagerService.AgentManager().CertificateAuthoritySave | CertificateAuthorityCreate / CertificateAuthorityUpdate |
| 1 | /api/v1/admin/agent-manager/configurations/save | /api/v1/admin/agent-manager/configurations/create , /api/v1/admin/agent-manager/configurations/update | agentmanagerService.AgentManager().ConfigurationSave | ConfigurationCreate / ConfigurationUpdate |
| 1 | /api/v1/admin/agent-manager/environments/save | /api/v1/admin/agent-manager/environments/create , /api/v1/admin/agent-manager/environments/update | agentmanagerService.AgentManager().RuntimeEnvironmentSave | RuntimeEnvironmentCreate / RuntimeEnvironmentUpdate |
| 1 | /api/v1/admin/cms/article/edit | /api/v1/admin/cms/article/create , /api/v1/admin/cms/article/update | contentservice.Cms().ArticleEdit | ArticleCreate / ArticleUpdate |
| 1 | /api/v1/admin/cms/doc/category/save | /api/v1/admin/cms/doc/category/create , /api/v1/admin/cms/doc/category/update | contentservice.Cms().DocumentCategorySave | DocumentCategoryCreate / DocumentCategoryUpdate |
| 1 | /api/v1/admin/cms/doc/save | /api/v1/admin/cms/doc/create , /api/v1/admin/cms/doc/update | contentservice.Cms().DocumentSave | DocumentCreate / DocumentUpdate |
| 1 | /api/v1/admin/config-center/apps/save | /api/v1/admin/config-center/apps/create , /api/v1/admin/config-center/apps/update | configService.ConfigCenter().AppSave | AppCreate / AppUpdate |
| 1 | /api/v1/admin/config-center/clusters/save | /api/v1/admin/config-center/clusters/create , /api/v1/admin/config-center/clusters/update | configService.ConfigCenter().ClusterSave | ClusterCreate / ClusterUpdate |
| 1 | /api/v1/admin/config-center/environments/save | /api/v1/admin/config-center/environments/create , /api/v1/admin/config-center/environments/update | configService.ConfigCenter().EnvironmentSave | EnvironmentCreate / EnvironmentUpdate |
| 1 | /api/v1/admin/config-center/items/save | /api/v1/admin/config-center/items/create , /api/v1/admin/config-center/items/update | configService.ConfigCenter().ItemSave | ItemCreate / ItemUpdate |
| 1 | /api/v1/admin/config-center/namespace-links/save | /api/v1/admin/config-center/namespace-links/create , /api/v1/admin/config-center/namespace-links/update | configService.ConfigCenter().NamespaceLinkSave | NamespaceLinkCreate / NamespaceLinkUpdate |
| 1 | /api/v1/admin/config-center/namespaces/save | /api/v1/admin/config-center/namespaces/create , /api/v1/admin/config-center/namespaces/update | configService.ConfigCenter().NamespaceSave | NamespaceCreate / NamespaceUpdate |
| 2 | /api/v1/admin/config/settings | /api/v1/admin/config/settings | systemconfig.Config().SaveSettings | UpdateSettings |
| 1 | /api/v1/admin/cron/edit | /api/v1/admin/cron/create , /api/v1/admin/cron/update | cronservice.Cron().Edit | Create / Update |
| 1 | /api/v1/admin/dept/edit | /api/v1/admin/dept/create , /api/v1/admin/dept/update | systemorg.Dept().Edit | Create / Update |
| 1 | /api/v1/admin/dict-data/edit | /api/v1/admin/dict-data/create , /api/v1/admin/dict-data/update | systemdict.DictData().Edit | Create / Update |
| 1 | /api/v1/admin/dict-type/edit | /api/v1/admin/dict-type/create , /api/v1/admin/dict-type/update | systemdict.DictType().Edit | Create / Update |
| 1 | /api/v1/admin/flow-center/definitions/save | /api/v1/admin/flow-center/definitions/create , /api/v1/admin/flow-center/definitions/update | service.FlowCenter().SaveDefinition | CreateDefinition / UpdateDefinition |
| 2 | /api/v1/admin/flow-center/delegation/save | /api/v1/admin/flow-center/delegation/update | service.FlowCenter().SaveDelegation | UpdateDelegation |
| 1 | /api/v1/admin/identity-source/save | /api/v1/admin/identity-source/create , /api/v1/admin/identity-source/update | systemidentity.IdentitySource().Save | Create / Update |
| 2 | /api/v1/admin/job-center/agent-configurations/save | /api/v1/admin/job-center/agent-configurations/update | jobcenterService.JobCenter().TaskAgentConfigurationSave | TaskAgentConfigurationUpdate |
| 1 | /api/v1/admin/job-center/alert-rules/save | /api/v1/admin/job-center/alert-rules/create , /api/v1/admin/job-center/alert-rules/update | jobcenterService.JobCenter().AlertRuleSave | AlertRuleCreate / AlertRuleUpdate |
| 1 | /api/v1/admin/job-center/jobs/save | /api/v1/admin/job-center/jobs/create , /api/v1/admin/job-center/jobs/update | jobcenterService.JobCenter().JobSave | JobCreate / JobUpdate |
| 2 | /api/v1/admin/lock-screen/preferences | /api/v1/admin/lock-screen/preferences | systemgallery.LockScreen().SavePreferences | UpdatePreferences |
| 1 | /api/v1/admin/log-forward/save | /api/v1/admin/log-forward/create , /api/v1/admin/log-forward/update | logforwardservice.Service().Save | Create / Update |
| 1 | /api/v1/admin/member/edit | /api/v1/admin/member/create , /api/v1/admin/member/update | memberservice.Member().Edit | Create / Update |
| 1 | /api/v1/admin/member/group/save | /api/v1/admin/member/group/create , /api/v1/admin/member/group/update | memberservice.Member().GroupSave | GroupCreate / GroupUpdate |
| 1 | /api/v1/admin/member/level/edit | /api/v1/admin/member/level/create , /api/v1/admin/member/level/update | memberservice.Member().LevelEdit | LevelCreate / LevelUpdate |
| 1 | /api/v1/admin/member/menu/save | /api/v1/admin/member/menu/create , /api/v1/admin/member/menu/update | memberservice.Member().MenuSave | MenuCreate / MenuUpdate |
| 1 | /api/v1/admin/member/notice/save | /api/v1/admin/member/notice/create , /api/v1/admin/member/notice/update | memberservice.Member().NoticeSave | NoticeCreate / NoticeUpdate |
| 1 | /api/v1/admin/member/oauth/platform/apps/save | /api/v1/admin/member/oauth/platform/apps/create , /api/v1/admin/member/oauth/platform/apps/update | memberservice.MemberAuth().ConfigSave | ConfigCreate / ConfigUpdate |
| 1 | /api/v1/admin/member/oauth/providers/save | /api/v1/admin/member/oauth/providers/create , /api/v1/admin/member/oauth/providers/update | memberservice.MemberAuth().ConfigSave | ConfigCreate / ConfigUpdate |
| 2 | /api/v1/admin/member/sms-login/config/save | /api/v1/admin/member/sms-login/config/update | memberservice.MemberAuth().SMSSave | SMSUpdate |
| 1 | /api/v1/admin/menu/edit | /api/v1/admin/menu/create , /api/v1/admin/menu/update | systemmenu.Menu().Edit | Create / Update |
| 1 | /api/v1/admin/monitor/alert-rules/save | /api/v1/admin/monitor/alert-rules/create , /api/v1/admin/monitor/alert-rules/update | monitorservice.Monitor().AlertRuleSave | AlertRuleCreate / AlertRuleUpdate |
| 1 | /api/v1/admin/notice/edit | /api/v1/admin/notice/create , /api/v1/admin/notice/update | notificationservice.Notice().Edit | Create / Update |
| 2 | /api/v1/admin/notification-center/channels/save | /api/v1/admin/notification-center/channels/update | notificationservice.NotificationCenter().SaveChannel | UpdateChannel |
| 1 | /api/v1/admin/notification-center/templates/save | /api/v1/admin/notification-center/templates/create , /api/v1/admin/notification-center/templates/update | notificationservice.NotificationCenter().SaveMessageTemplate | CreateMessageTemplate / UpdateMessageTemplate |
| 1 | /api/v1/admin/open-api/apis/save | /api/v1/admin/open-api/apis/create , /api/v1/admin/open-api/apis/update | systemopenapi.OpenAPIManagement().SaveAPI | CreateAPI / UpdateAPI |
| 1 | /api/v1/admin/open-api/tokens/save | /api/v1/admin/open-api/tokens/create , /api/v1/admin/open-api/tokens/update | systemopenapi.OpenAPIManagement().SaveToken | CreateToken / UpdateToken |
| 1 | /api/v1/admin/platform/agent-manager/environments/save | /api/v1/admin/platform/agent-manager/environments/create , /api/v1/admin/platform/agent-manager/environments/update | agentmanagerService.AgentManager().PlatformRuntimeEnvironmentSave | PlatformRuntimeEnvironmentCreate / PlatformRuntimeEnvironmentUpdate |
| 2 | /api/v1/admin/platform/agent-manager/gateway-certificate/save | /api/v1/admin/platform/agent-manager/gateway-certificate/update | agentmanagerService.AgentManager().PlatformGatewayCertificateSave | PlatformGatewayCertificateUpdate |
| 1 | /api/v1/admin/platform/commerce/contract/save | /api/v1/admin/platform/commerce/contract/create , /api/v1/admin/platform/commerce/contract/update | commerceservice.Commerce().ContractSave | ContractCreate / ContractUpdate |
| 2 | /api/v1/admin/platform/commerce/payment/config/save | /api/v1/admin/platform/commerce/payment/config/update | commerceservice.Commerce().PaymentConfigSave | PaymentConfigUpdate |
| 1 | /api/v1/admin/platform/gen/edit | /api/v1/admin/platform/gen/create , /api/v1/admin/platform/gen/update | devtoolservice.Gen().Edit | Create / Update |
| 1 | /api/v1/admin/platform/package/edit | /api/v1/admin/platform/package/create , /api/v1/admin/platform/package/update | tenantservice.TenantPackage().Edit | Create / Update |
| 1 | /api/v1/admin/platform/tenant/edit | /api/v1/admin/platform/tenant/create , /api/v1/admin/platform/tenant/update | tenantservice.Tenant().Edit | Create / Update |
| 2 | /api/v1/admin/platform/tenant/quota | /api/v1/admin/platform/tenant/quota | tenantservice.Tenant().QuotaEdit | QuotaUpdate |
| 1 | /api/v1/admin/post/edit | /api/v1/admin/post/create , /api/v1/admin/post/update | systemorg.Post().Edit | Create / Update |
| 1 | /api/v1/admin/role/permissions | /api/v1/admin/role/permissions/create , /api/v1/admin/role/permissions/update | systemrole.Role().Edit | Create / Update |
| 2 | /api/v1/admin/server-center/encryption/save | /api/v1/admin/server-center/encryption/update | encryptionservice.Save | Update |
| 1 | /api/v1/admin/sms/template/save | /api/v1/admin/sms/template/create , /api/v1/admin/sms/template/update | smsservice.SMS().TemplateSave | TemplateCreate / TemplateUpdate |
| 1 | /api/v1/admin/storage-config/edit | /api/v1/admin/storage-config/create , /api/v1/admin/storage-config/update | systemstorage.StorageConfig().Edit | Create / Update |
| 1 | /api/v1/admin/user/edit | /api/v1/admin/user/create , /api/v1/admin/user/update | systemuser.User().Edit | Create / Update |
| 2 | /api/v1/admin/user/preferences | /api/v1/admin/user/preferences | systemuser.User().SavePreferences | UpdatePreferences |
