package apisweep

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"time"

	"vogo/utility/snowflake"
)

// Agent 管理（租户侧 CA、配置、节点、性能剖析）和平台侧运行环境、网关证书的用例。
// CA、网关证书在用例里用标准库现场生成：自签 CA（ECDSA P-256），网关证书是这个 CA 签发的服务端证书加 CA 组成的证书链。

const (
	opsAgentCertValidity      = 365 * 24 * time.Hour
	opsAgentClockSkew         = time.Hour
	opsAgentSerialBits        = 62
	opsAgentValidityDays      = 90
	opsAgentTypeTask          = "task"
	opsAgentGatewayHost       = "agent-gateway.apisweep.localhost"
	opsAgentNodeStatusOffline = "offline"
)

// opsAgentCert 是现场生成的证书和私钥（PEM）；生成失败时为空，接口会按格式无效报错，报告里能看到。
type opsAgentCert struct {
	certPEM, keyPEM string
	cert            *x509.Certificate
	key             *ecdsa.PrivateKey
}

// opsAgentNewCert 生成一张证书：parent 为空时是自签 CA，否则是 parent 签发的服务端证书。
func opsAgentNewCert(name string, parent *opsAgentCert) opsAgentCert {
	if parent != nil && parent.cert == nil {
		return opsAgentCert{}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return opsAgentCert{}
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), opsAgentSerialBits))
	if err != nil {
		return opsAgentCert{}
	}
	now := time.Now()
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: name},
		NotBefore: now.Add(-opsAgentClockSkew), NotAfter: now.Add(opsAgentCertValidity), BasicConstraintsValid: true}
	signer, signerKey := template, key
	if parent == nil {
		template.IsCA = true
		template.KeyUsage = x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature
	} else {
		template.DNSNames = []string{name}
		template.KeyUsage = x509.KeyUsageDigitalSignature
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		signer, signerKey = parent.cert, parent.key
	}
	der, err := x509.CreateCertificate(rand.Reader, template, signer, &key.PublicKey, signerKey)
	if err != nil {
		return opsAgentCert{}
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return opsAgentCert{}
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return opsAgentCert{}
	}
	return opsAgentCert{certPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		keyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})), cert: cert, key: key}
}

// opsAgentFixture 是 Agent 管理用例共用的前置数据：巡检自己的运行环境（新建时自动带一份 Task Agent 配置）和它下面启用的 CA。
// 不用默认运行环境：CA 会挡住删除运行环境，配置绑定 CA 后也不再是测试数据的原样。
type opsAgentFixture struct {
	envID, configID, caID, caPEM string
}

func opsAgentFixtureOf(c *caseCtx) *opsAgentFixture {
	st := opsStateOf(c)
	if st.am != nil {
		return st.am
	}
	fx := &opsAgentFixture{}
	fx.envID = opsID(opsTenant(c, "POST /admin/agent-manager/environments/create", nil,
		map[string]any{"code": opsUnique("apisweep-agent-"), "name": "接口巡检运行环境", "enabled": true}))
	configs := opsItems(opsTenant(c, "GET /admin/agent-manager/configurations", map[string]any{"environmentId": fx.envID}, nil))
	if len(configs) > 0 {
		fx.configID = opsText(configs[0]["id"])
	}
	fx.caID, fx.caPEM = opsAgentCreateCA(c, fx.envID, true)
	st.am = fx
	return fx
}

// opsAgentCreateCA 在运行环境下导入一个新生成的 CA（新建时必须带私钥），返回 CA 编号和证书。
func opsAgentCreateCA(c *caseCtx, envID string, enabled bool) (id, certPEM string) {
	ca := opsAgentNewCert("apisweep-ca", nil)
	res := opsTenant(c, "POST /admin/agent-manager/certificate-authorities/create", nil, opsAgentCABody(envID, ca, enabled))
	return opsID(res), ca.certPEM
}

func opsAgentCABody(envID string, ca opsAgentCert, enabled bool) map[string]any {
	return map[string]any{"environmentId": envID, "name": opsUnique("接口巡检 CA "), "certificatePem": ca.certPEM,
		"privateKeyPem": ca.keyPEM, "enabled": enabled}
}

// opsAgentOnlineTarget 是能采集性能剖析的 Agent（在线或排空中）；测试数据里有一台排空中的节点。
func opsAgentOnlineTarget(c *caseCtx) string {
	for _, item := range opsItems(opsTenant(c, "GET /admin/agent-manager/profiling/targets", nil, nil)) {
		if item["online"] == true {
			return opsText(item["id"])
		}
	}
	return ""
}

func opsAgentCollectBody(c *caseCtx) map[string]any {
	return map[string]any{"targetId": opsAgentOnlineTarget(c), "profileTypes": []any{opsHeapProfile}}
}

// opsAgentPlatformEnvironment 用平台接口给测试租户建一个运行环境，返回编号。
func opsAgentPlatformEnvironment(c *caseCtx, enabled bool) string {
	return opsID(opsPlatform(c, "POST /admin/platform/agent-manager/environments/create", nil, map[string]any{
		"tenantId": testTenant, "code": opsUnique("apisweep-platform-"), "name": "接口巡检平台运行环境", "enabled": enabled,
	}))
}

func init() {
	registerExpected(map[string]string{
		"POST /admin/agent-manager/nodes/approve": "批准要求待审核节点持有有效的节点证书，节点证书只在 Agent 经 Agent Gateway（独立的 mTLS 监听）" +
			"接入时签发；巡检不启动 Agent Manager 网关，也没有 Agent 进程，测试数据造不出真实签发的证书",
		"GET /admin/agent-manager/profiling/analysis": "要已完成的 Agent 采集：剖析文件由 Agent 经网关上传，巡检没有在线 Agent，" +
			"测试数据也造不出能解析的 pprof 打包文件（只造了失败、超时的采集）",
		"GET /admin/agent-manager/profiling/download": "同 profiling/analysis：没有已完成的 Agent 采集可下载",
	})
	registerCases(map[string]caseFunc{
		// 编辑巡检的 CA（证书不变时不用再传私钥），另导入一个新 CA。
		"POST /admin/agent-manager/certificate-authorities/create": writeAgentmanagerCertificateauthorityCase,
		"POST /admin/agent-manager/certificate-authorities/update": writeAgentmanagerCertificateauthorityCase,
		"POST /admin/agent-manager/certificate-authorities/status": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{opsAgentFixtureOf(c).caID}, "enabled": true}
		},
		// 删除巡检新导入、没有被配置引用的 CA。
		"POST /admin/agent-manager/certificate-authorities/delete": func(c *caseCtx, req *request) {
			id, _ := opsAgentCreateCA(c, opsAgentFixtureOf(c).envID, false)
			req.body = map[string]any{"ids": []any{id}}
		},
		// 巡检运行环境的 Task Agent 配置绑定巡检的 CA。新增用例单独准备没有配置的运行环境。
		"POST /admin/agent-manager/configurations/create": writeAgentmanagerConfigurationCase,
		"POST /admin/agent-manager/configurations/update": writeAgentmanagerConfigurationCase,
		// 下载安装包前要求配置选好客户端证书 CA：先让巡检运行环境的配置绑定巡检的 CA（保存接口按编号更新）。
		"POST /admin/agent-manager/configurations/package": func(c *caseCtx, req *request) {
			fx := opsAgentFixtureOf(c)
			opsTenant(c, "POST /admin/agent-manager/configurations/update", nil, map[string]any{"id": fx.configID,
				"environmentId": fx.envID, "agentType": opsAgentTypeTask, "certificateAuthorityId": fx.caID,
				"certificateValidityDays": opsAgentValidityDays, "enabled": true})
			req.body = map[string]any{"id": fx.configID, "os": "linux", "arch": "amd64"}
		},
		// 排空要求节点不是待审核、停用、吊销：先把一台离线节点排空，再用本接口恢复（节点回到离线）。
		"POST /admin/agent-manager/nodes/drain": func(c *caseCtx, req *request) {
			res := opsTenant(c, "GET /admin/agent-manager/nodes", map[string]any{"status": opsAgentNodeStatusOffline, "page": 1, "pageSize": 20}, nil)
			items := opsItems(res)
			if len(items) == 0 {
				return
			}
			opsTenant(c, "POST /admin/agent-manager/nodes/drain", nil, map[string]any{"id": items[0]["id"], "draining": true})
			req.body = map[string]any{"id": items[0]["id"], "draining": false}
		},
		"POST /admin/agent-manager/profiling/collect": func(c *caseCtx, req *request) {
			req.body = opsAgentCollectBody(c)
		},
		// 删除巡检刚发起、还在等 Agent 领取的采集（一并撤回请求）。
		"POST /admin/agent-manager/profiling/delete": func(c *caseCtx, req *request) {
			res := opsTenant(c, "POST /admin/agent-manager/profiling/collect", nil, opsAgentCollectBody(c))
			req.body = map[string]any{"ids": []any{opsText(opsData(res)["id"])}}
		},
		"POST /admin/platform/agent-manager/environments/status": func(c *caseCtx, req *request) {
			req.body = map[string]any{"tenantId": testTenant, "ids": []any{opsAgentPlatformEnvironment(c, true)}, "enabled": false}
		},
		"POST /admin/platform/agent-manager/environments/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"tenantId": testTenant, "ids": []any{opsAgentPlatformEnvironment(c, false)}}
		},
		// 网关证书要完整证书链：巡检 CA 签发的服务端证书（serverAuth）在前，CA 在后。
		"POST /admin/platform/agent-manager/gateway-certificate/update": func(_ *caseCtx, req *request) {
			ca := opsAgentNewCert("apisweep-gateway-ca", nil)
			leaf := opsAgentNewCert(opsAgentGatewayHost, &ca)
			req.body = map[string]any{"certificatePem": leaf.certPEM + ca.certPEM, "privateKeyPem": leaf.keyPEM}
		},
	})
}

func writeAgentmanagerCertificateauthorityCase(c *caseCtx, req *request) {
	fx := opsAgentFixtureOf(c)
	req.body = opsAgentCABody(fx.envID, opsAgentNewCert("apisweep-ca", nil), false)
	if c.variant == variantUpdate {
		req.body = map[string]any{"id": fx.caID, "environmentId": fx.envID, "name": opsUnique("接口巡检 CA "),
			"certificatePem": fx.caPEM, "enabled": true}
	}
}

func writeAgentmanagerConfigurationCase(c *caseCtx, req *request) {
	fx := opsAgentFixtureOf(c)
	req.body = map[string]any{"environmentId": fx.envID, "agentType": opsAgentTypeTask, "certificateAuthorityId": fx.caID,
		"certificateValidityDays": opsAgentValidityDays, "enabled": true}
	if c.variant == variantUpdate {
		req.body["id"] = fx.configID
	} else {
		// 正常创建环境时会自动建立 Task 配置，这里单独准备尚未配置的环境。
		id := snowflake.GenID()
		envID := c.value("INSERT INTO shared.agent_runtime_environment (id,tenant_id,code,name) VALUES ($1,$2,$3,$4) RETURNING id", id, testTenant, opsUnique("apisweep-config-"), "巡检新增配置")
		caID, _ := opsAgentCreateCA(c, envID, true)
		req.body["environmentId"], req.body["certificateAuthorityId"] = envID, caID
	}
}
