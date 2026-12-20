package apisweep

import "maps"

// 配置中心的用例：按父子顺序用接口建出巡检自己的两个应用（应用 → 环境 → 集群 → 命名空间 → 配置项 → 发布），
// 读、改、发布都用它们；删除类接口删巡检刚建的那条，删除前先删掉下级（下级记录会挡住删除）。

const (
	opsCfgEnvDev           = "DEV"
	opsCfgEnvTest          = "TEST"
	opsCfgDefaultCluster   = "default"
	opsCfgDefaultNamespace = "application"
	opsCfgFormat           = "properties"
	opsCfgValueType        = "string"
	opsCfgStatusEnabled    = 1
	opsCfgStatusDisabled   = 2
	opsCfgReleaseNormal    = "normal"
	opsCfgReleaseGray      = "gray"
	// opsCfgGrayIP 是灰度规则命中的客户端 IP（文档保留地址，不会有真实客户端）。
	opsCfgGrayIP = "192.0.2.10"
)

// opsCfgApp 是巡检建的一个配置应用：新建应用时自动带 DEV、TEST、PROD 三个环境，各有 default 集群和 application 命名空间。
type opsCfgApp struct {
	id         string
	envs       map[string]string // 环境编码 → 环境编号
	clusters   map[string]string // 环境编码 → default 集群编号
	namespaces map[string]string // 环境编码 → default 集群里 application 命名空间编号
}

// opsCfgFixture 是配置中心用例共用的前置数据：a 是主应用，b 用来关联 a 的公共命名空间（关联要求跨应用、同环境同集群）。
type opsCfgFixture struct {
	a, b     opsCfgApp
	publicNS string // a 的 DEV default 集群里的公共命名空间
}

func opsCfgFixtureOf(c *caseCtx) *opsCfgFixture {
	st := opsStateOf(c)
	if st.cc == nil {
		a := opsCfgCreateApp(c)
		// 同步、导入、发布都要源命名空间里有配置项。
		opsCfgSaveItem(c, a.namespaces[opsCfgEnvDev], "sweep.key", "v1")
		st.cc = &opsCfgFixture{a: a, b: opsCfgCreateApp(c), publicNS: opsCfgNewNamespace(c, a.clusters[opsCfgEnvDev], true)}
	}
	return st.cc
}

// opsCfgCreateApp 新建一个应用，再按列表接口读出自动建好的环境、集群、命名空间编号。
func opsCfgCreateApp(c *caseCtx) opsCfgApp {
	res := opsTenant(c, "POST /admin/config-center/apps/create", nil, opsCfgAppBody())
	app := opsCfgApp{id: opsID(res), envs: map[string]string{}, clusters: map[string]string{}, namespaces: map[string]string{}}
	for _, env := range opsCfgEnvironments(c, app.id) {
		envCode := opsText(env["code"])
		app.envs[envCode] = opsText(env["id"])
		app.clusters[envCode] = opsFind(opsCfgClusters(c, app.envs[envCode]), "code", opsCfgDefaultCluster)
		app.namespaces[envCode] = opsFind(opsCfgNamespaces(c, app.clusters[envCode]), "name", opsCfgDefaultNamespace)
	}
	return app
}

func opsCfgAppBody() map[string]any {
	code := opsUnique("apisweep-app-")
	return map[string]any{"appId": code, "name": "接口巡检-" + code, "status": opsCfgStatusEnabled}
}

func opsCfgEnvironments(c *caseCtx, appID string) []map[string]any {
	return opsItems(opsTenant(c, "GET /admin/config-center/environments", map[string]any{"appId": appID}, nil))
}

func opsCfgClusters(c *caseCtx, envID string) []map[string]any {
	return opsItems(opsTenant(c, "GET /admin/config-center/clusters", map[string]any{"environmentId": envID}, nil))
}

func opsCfgNamespaces(c *caseCtx, clusterID string) []map[string]any {
	return opsItems(opsTenant(c, "GET /admin/config-center/namespaces", map[string]any{"clusterId": clusterID}, nil))
}

// opsCfgNewNamespace 在集群里新建一个命名空间；public 为 true 时是公共命名空间（启用状态，别的应用可以关联）。
func opsCfgNewNamespace(c *caseCtx, clusterID string, public bool) string {
	return opsID(opsTenant(c, "POST /admin/config-center/namespaces/create", nil, map[string]any{
		"clusterId": clusterID, "name": opsUnique("sweep.ns"), "format": opsCfgFormat, "isPublic": public, "status": opsCfgStatusEnabled,
	}))
}

// opsCfgSaveItem 在命名空间里新建一个启用的字符串配置项，返回编号。
func opsCfgSaveItem(c *caseCtx, namespaceID, key, value string) string {
	return opsID(opsTenant(c, "POST /admin/config-center/items/create", nil, map[string]any{
		"namespaceId": namespaceID, "key": key, "value": value, "valueType": opsCfgValueType, "status": opsCfgStatusEnabled,
	}))
}

// opsCfgPublishBody 是提交发布的请求体：expectedDraftVersion 要等于命名空间当前的草稿版本（防止发布期间草稿被别人改了）。
func opsCfgPublishBody(c *caseCtx, clusterID, namespaceID, releaseType string) map[string]any {
	var draft any = 0
	for _, item := range opsCfgNamespaces(c, clusterID) {
		if opsText(item["id"]) == namespaceID {
			draft = item["draftVersion"]
		}
	}
	body := map[string]any{"namespaceId": namespaceID, "expectedDraftVersion": draft, "title": "接口巡检发布",
		"comment": "接口巡检", "releaseType": releaseType}
	if releaseType == opsCfgReleaseGray {
		body["grayRule"] = map[string]any{"ips": []any{opsCfgGrayIP}, "labels": map[string]any{}}
	}
	return body
}

func opsCfgPublish(c *caseCtx, clusterID, namespaceID, releaseType string) string {
	return opsID(opsTenant(c, "POST /admin/config-center/releases/publish", nil, opsCfgPublishBody(c, clusterID, namespaceID, releaseType)))
}

// opsCfgPublishedNamespace 新建一个有一个配置项、已全量发布一次的命名空间（在主应用 DEV 环境，不需要审批），
// 返回集群、命名空间和这次发布的编号。
func opsCfgPublishedNamespace(c *caseCtx) (clusterID, namespaceID, releaseID string) {
	clusterID = opsCfgFixtureOf(c).a.clusters[opsCfgEnvDev]
	namespaceID = opsCfgNewNamespace(c, clusterID, false)
	opsCfgSaveItem(c, namespaceID, "sweep.key", "v1")
	return clusterID, namespaceID, opsCfgPublish(c, clusterID, namespaceID, opsCfgReleaseNormal)
}

// opsCfgDeleteNamespacesIn、opsCfgDeleteClustersIn、opsCfgDeleteEnvironmentsIn 自下而上删掉巡检新建的记录的下级。
func opsCfgDeleteNamespacesIn(c *caseCtx, clusterID string) {
	for _, ns := range opsCfgNamespaces(c, clusterID) {
		opsTenant(c, "POST /admin/config-center/namespaces/delete", nil, map[string]any{"id": ns["id"]})
	}
}

func opsCfgDeleteClustersIn(c *caseCtx, envID string) {
	for _, cluster := range opsCfgClusters(c, envID) {
		opsCfgDeleteNamespacesIn(c, opsText(cluster["id"]))
		opsTenant(c, "POST /admin/config-center/clusters/delete", nil, map[string]any{"id": cluster["id"]})
	}
}

func opsCfgDeleteEnvironmentsIn(c *caseCtx, appID string) {
	for _, env := range opsCfgEnvironments(c, appID) {
		opsCfgDeleteClustersIn(c, opsText(env["id"]))
		opsTenant(c, "POST /admin/config-center/environments/delete", nil, map[string]any{"id": env["id"]})
	}
}

// opsCfgLinkBody 是共享命名空间关联：b 的 DEV default 集群关联 a 的公共命名空间，别名要在目标集群里唯一。
func opsCfgLinkBody(c *caseCtx) map[string]any {
	fx := opsCfgFixtureOf(c)
	return map[string]any{"targetClusterId": fx.b.clusters[opsCfgEnvDev], "sourceNamespaceId": fx.publicNS,
		"namespaceName": opsUnique("sweep.link"), "status": opsCfgStatusEnabled}
}

func init() {
	registerCases(map[string]caseFunc{
		"POST /admin/config-center/apps/create": func(_ *caseCtx, req *request) {
			req.body = opsCfgAppBody()
		},
		"GET /admin/config-center/items/sync-targets": func(c *caseCtx, req *request) {
			req.query["sourceNamespaceId"] = opsCfgFixtureOf(c).a.namespaces[opsCfgEnvDev]
		},
		// b 的 DEV default 集群能关联 a 的公共命名空间（同环境编码、同集群编码、同数据中心）。
		"GET /admin/config-center/public-namespaces": func(c *caseCtx, req *request) {
			req.query["targetClusterId"] = opsCfgFixtureOf(c).b.clusters[opsCfgEnvDev]
		},
		"POST /admin/config-center/environments/create":    opsCfgEnvironmentSave,
		"POST /admin/config-center/environments/update":    opsCfgEnvironmentSave,
		"POST /admin/config-center/clusters/create":        opsCfgClusterSave,
		"POST /admin/config-center/clusters/update":        opsCfgClusterSave,
		"POST /admin/config-center/namespaces/create":      opsCfgNamespaceSave,
		"POST /admin/config-center/namespaces/update":      opsCfgNamespaceSave,
		"POST /admin/config-center/namespace-links/create": writeConfigcenterNamespacelinkCase,
		"POST /admin/config-center/namespace-links/update": writeConfigcenterNamespacelinkCase,
		"POST /admin/config-center/items/import": func(c *caseCtx, req *request) {
			req.body = map[string]any{"namespaceId": opsCfgFixtureOf(c).a.namespaces[opsCfgEnvDev], "replace": true,
				"items": []any{map[string]any{"key": "sweep.import", "value": "1", "valueType": opsCfgValueType, "remark": "接口巡检导入"}}}
		},
		// 把主应用 DEV 的配置项同步到 TEST 环境同名集群的草稿。
		"POST /admin/config-center/items/sync": func(c *caseCtx, req *request) {
			fx := opsCfgFixtureOf(c)
			req.body = map[string]any{"sourceNamespaceId": fx.a.namespaces[opsCfgEnvDev],
				"targetClusterIds": []any{fx.a.clusters[opsCfgEnvTest]}, "strategy": "cover"}
		},
		"POST /admin/config-center/releases/publish": func(c *caseCtx, req *request) {
			clusterID := opsCfgFixtureOf(c).a.clusters[opsCfgEnvDev]
			namespaceID := opsCfgNewNamespace(c, clusterID, false)
			opsCfgSaveItem(c, namespaceID, "sweep.key", "v1")
			req.body = opsCfgPublishBody(c, clusterID, namespaceID, opsCfgReleaseNormal)
		},
		// 灰度发布要先有全量版本，灰度内容还要和全量不同：全量发布后加一个配置项再灰度发布，停掉这次灰度。
		"POST /admin/config-center/releases/gray/stop": func(c *caseCtx, req *request) {
			clusterID, namespaceID, _ := opsCfgPublishedNamespace(c)
			opsCfgSaveItem(c, namespaceID, "sweep.gray", "v2")
			req.body = map[string]any{"releaseId": opsCfgPublish(c, clusterID, namespaceID, opsCfgReleaseGray)}
		},
		// 回滚到第一次全量发布：之后加一个配置项又发布了一次，回滚后的内容和当前不同。
		"POST /admin/config-center/releases/rollback": func(c *caseCtx, req *request) {
			clusterID, namespaceID, first := opsCfgPublishedNamespace(c)
			opsCfgSaveItem(c, namespaceID, "sweep.next", "v2")
			opsCfgPublish(c, clusterID, namespaceID, opsCfgReleaseNormal)
			req.body = map[string]any{"releaseId": first, "title": "接口巡检回滚", "comment": "接口巡检"}
		},
		// 审批不能审自己提交的发布：测试数据里有别的管理员提交、待审批的发布，按列表找出来批准。
		"POST /admin/config-center/releases/review": func(c *caseCtx, req *request) {
			res := opsTenant(c, "GET /admin/config-center/releases", map[string]any{"status": "pending", "page": 1, "pageSize": 20}, nil)
			for _, item := range opsItems(res) {
				if opsText(item["requestedBy"]) != opsTenantAdmin {
					req.body = map[string]any{"releaseId": item["id"], "approve": true, "comment": "接口巡检批准"}
					return
				}
			}
		},
		// 删除巡检刚在主应用 DEV 的 application 命名空间里新建的配置项。
		"POST /admin/config-center/items/update": func(c *caseCtx, req *request) {
			namespaceID := opsCfgFixtureOf(c).a.namespaces[opsCfgEnvDev]
			key := opsUnique("sweep.update")
			id := opsCfgSaveItem(c, namespaceID, key, "v1")
			req.body = map[string]any{"id": id, "namespaceId": namespaceID, "key": key, "value": "v2", "valueType": opsCfgValueType, "status": opsCfgStatusEnabled}
		},
		"POST /admin/config-center/items/delete": func(c *caseCtx, req *request) {
			namespaceID := opsCfgFixtureOf(c).a.namespaces[opsCfgEnvDev]
			id := opsCfgSaveItem(c, namespaceID, opsUnique("sweep.delete"), "v1")
			req.body = map[string]any{"namespaceId": namespaceID, "ids": []any{id}}
		},
		"POST /admin/config-center/namespaces/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": opsCfgNewNamespace(c, opsCfgFixtureOf(c).a.clusters[opsCfgEnvDev], false)}
		},
		"POST /admin/config-center/namespace-links/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": opsID(opsTenant(c, "POST /admin/config-center/namespace-links/create", nil, opsCfgLinkBody(c)))}
		},
		// 新建集群会带一个 application 命名空间，先删掉它。
		"POST /admin/config-center/clusters/delete": func(c *caseCtx, req *request) {
			id := opsID(opsTenant(c, "POST /admin/config-center/clusters/create", nil, opsCfgClusterBody(opsCfgFixtureOf(c).a.envs[opsCfgEnvDev])))
			opsCfgDeleteNamespacesIn(c, id)
			req.body = map[string]any{"id": id}
		},
		// 新建环境会带 default 集群和 application 命名空间，先删掉它们。
		"POST /admin/config-center/environments/delete": func(c *caseCtx, req *request) {
			id := opsID(opsTenant(c, "POST /admin/config-center/environments/create", nil, opsCfgEnvironmentBody(opsCfgFixtureOf(c).a.id)))
			opsCfgDeleteClustersIn(c, id)
			req.body = map[string]any{"id": id}
		},
		// 新建应用会带三个环境及其集群、命名空间，全部删掉后再删应用。
		"POST /admin/config-center/apps/delete": func(c *caseCtx, req *request) {
			app := opsCfgCreateApp(c)
			opsCfgDeleteEnvironmentsIn(c, app.id)
			req.body = map[string]any{"ids": []any{app.id}}
		},
	})
}

func opsCfgEnvironmentBody(appID string) map[string]any {
	return map[string]any{"appId": appID, "code": opsUnique("SWEEP"), "name": "接口巡检环境", "status": opsCfgStatusEnabled}
}

func opsCfgClusterBody(envID string) map[string]any {
	return map[string]any{"environmentId": envID, "code": opsUnique("sweep-cluster-"), "name": "接口巡检集群", "status": opsCfgStatusEnabled}
}

// opsCfgEnvironmentSave：编辑主应用的 DEV 环境（编码不能改，按原值存回），新建一个新编码的环境。
func opsCfgEnvironmentSave(c *caseCtx, req *request) {
	fx := opsCfgFixtureOf(c)
	req.body = opsCfgEnvironmentBody(fx.a.id)
	if c.variant == variantUpdate {
		req.body = map[string]any{"id": fx.a.envs[opsCfgEnvDev], "appId": fx.a.id, "code": opsCfgEnvDev, "name": "开发环境",
			"requireApproval": false, "status": opsCfgStatusEnabled, "sort": 1}
	}
}

// opsCfgClusterSave：编辑主应用 DEV 的 default 集群（编码、数据中心不能改），新建一个集群。
func opsCfgClusterSave(c *caseCtx, req *request) {
	fx := opsCfgFixtureOf(c)
	req.body = opsCfgClusterBody(fx.a.envs[opsCfgEnvDev])
	if c.variant == variantUpdate {
		req.body = map[string]any{"id": fx.a.clusters[opsCfgEnvDev], "environmentId": fx.a.envs[opsCfgEnvDev], "code": opsCfgDefaultCluster,
			"name": "默认集群", "dataCenter": "", "status": opsCfgStatusEnabled, "sort": 1}
	}
}

// opsCfgNamespaceSave：编辑主应用 DEV 的 application 命名空间（名称、格式不能改），新建一个命名空间。
func opsCfgNamespaceSave(c *caseCtx, req *request) {
	fx := opsCfgFixtureOf(c)
	req.body = map[string]any{"clusterId": fx.a.clusters[opsCfgEnvDev], "name": opsUnique("sweep.ns"), "format": opsCfgFormat,
		"status": opsCfgStatusEnabled}
	if c.variant == variantUpdate {
		req.body = map[string]any{"id": fx.a.namespaces[opsCfgEnvDev], "clusterId": fx.a.clusters[opsCfgEnvDev], "name": opsCfgDefaultNamespace,
			"format": opsCfgFormat, "isPublic": false, "status": opsCfgStatusEnabled, "remark": "接口巡检"}
	}
}

func writeConfigcenterNamespacelinkCase(c *caseCtx, req *request) {
	req.body = opsCfgLinkBody(c)
	if c.variant == variantUpdate {
		// 编辑巡检刚建的关联：只改状态（目标集群、源命名空间、别名不能改）。
		created := opsCfgLinkBody(c)
		req.body = maps.Clone(created)
		req.body["id"] = opsID(opsTenant(c, "POST /admin/config-center/namespace-links/create", nil, created))
		req.body["status"] = opsCfgStatusDisabled
	}
}
