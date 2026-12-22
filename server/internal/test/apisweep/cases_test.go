package apisweep

import (
	"fmt"

	"vogo/internal/library/envelope"
)

// 自动填法调不通的接口在这里补用例，按模块分文件（cases_<模块>_test.go），在 init 里用 registerCases 登记。
// 用例能改参数、换身份，也能先调别的接口拿到要用的编号或凭证（见 caseCtx）。

// caseFunc 调整一个接口的一次调用：改 req 的参数、文件或身份。
type caseFunc func(c *caseCtx, req *request)

var (
	cases     = map[string]caseFunc{}
	notCalled = map[string]string{} // 巡检不调用的接口和原因：调了会改源码目录这类巡检环境以外的东西
)

func registerCases(m map[string]caseFunc) {
	for key, f := range m {
		if _, dup := cases[key]; dup {
			panic("apisweep: duplicate case " + key)
		}
		cases[key] = f
	}
}

// registerNotCalled 登记巡检不调用的接口：主流程跳过，用例里也调不到（caseCtx.call 直接报错）。
func registerNotCalled(m map[string]string) {
	for key, reason := range m {
		if _, dup := notCalled[key]; dup {
			panic("apisweep: duplicate not-called operation " + key)
		}
		notCalled[key] = reason
	}
}

// afterSuccess 是接口调通以后巡检接着要做的事（按 "方法 路径" 登记），例如新增租户只排进后台创建，巡检不起后台任务，
// 要把排队的建租户处理完，后面拿这个租户号的接口才用得上它。做失败时这次调用记为没调通。
var afterSuccess = map[string]func() error{}

func registerAfterSuccess(m map[string]func() error) {
	for key, f := range m {
		if _, dup := afterSuccess[key]; dup {
			panic("apisweep: duplicate after-success hook " + key)
		}
		afterSuccess[key] = f
	}
}

func runAfterSuccess(key string) error {
	if f := afterSuccess[key]; f != nil {
		return f()
	}
	return nil
}

// caseCtx 是用例能用的东西：收集到的编号、三种身份、调别的接口、读测试库。
type caseCtx struct {
	s       *sweep
	op      *operation
	variant string
}

func (c *caseCtx) harvest() *harvest { return c.s.h }
func (c *caseCtx) env() *env         { return c.s.env }

// call 调另一个接口（按 "方法 路径" 找），结果照常记进报告；成功时它的响应也会被收集。
func (c *caseCtx) call(key string, who identity, req request) response {
	op := c.s.byKey[key]
	if op == nil {
		panic("apisweep: unknown operation " + key)
	}
	if reason, skip := notCalled[key]; skip {
		panic("apisweep: " + key + " must not be called: " + reason)
	}
	if req.query == nil {
		req.query = map[string]any{}
	}
	return c.s.do(op, who, "helper", req)
}

// value 从测试库读一个值（超级用户连接，不受行级安全限制）；读不到时返回空字符串。
func (c *caseCtx) value(query string, args ...any) string {
	var v any
	if err := c.s.env.db.QueryRow(query, args...).Scan(&v); err != nil || v == nil {
		return ""
	}
	if b, ok := v.([]byte); ok {
		return string(b)
	}
	return fmt.Sprint(v)
}

func applyCase(s *sweep, op *operation, variant string, req *request) {
	if f := cases[op.key()]; f != nil {
		f(&caseCtx{s: s, op: op, variant: variant}, req)
	}
}

// memberSiteOrigin 是会员站点的来源：会员端的写接口只接受 https 来源，巡检把会员登录站点设成测试租户的域名。
const memberSiteOrigin = "https://" + testTenantHost

// setupStep 是正式巡检前按顺序做的准备：用到的接口在后面的阶段里照常再调。
type setupStep struct {
	op   string
	who  func(e *env) identity
	body func(h *harvest) map[string]any
}

func asPlatform(e *env) identity { return e.platform }

// setupSteps：
//   - 生成并启用本地加密主密钥：保存短信、存储、支付、身份源等密钥，二次验证、手机号登录都要它；
//   - 平台系统配置里设会员登录站点：会员第三方登录、扫码登录的接口要它。
var setupSteps = []setupStep{
	{op: "POST /admin/server-center/encryption/local-key", who: asPlatform, body: func(*harvest) map[string]any { return map[string]any{} }},
	{op: "POST /admin/server-center/encryption/update", who: asPlatform, body: func(h *harvest) map[string]any {
		key := h.objectFor(apiPrefix + "/admin/server-center/encryption/local-key")
		d := envelope.DefaultSettings()
		return map[string]any{"mode": "local", "password": sweepPassword, "fingerprint": key["fingerprint"],
			"reuseSeconds": d.ReuseSeconds, "maxUses": d.MaxUses, "cacheInitialSeconds": d.CacheInitialSeconds,
			"cacheExtendSeconds": d.CacheExtendSeconds, "cacheMaxAgeSeconds": d.CacheMaxAgeSeconds, "cacheMaxEntries": d.CacheMaxEntries}
	}},
	{op: "POST /admin/config/settings", who: asPlatform, body: func(*harvest) map[string]any {
		return map[string]any{"values": map[string]any{"member.loginOrigin": memberSiteOrigin}}
	}},
}

func init() {
	registerCases(map[string]caseFunc{
		"GET /admin/config/security/settings": func(_ *caseCtx, req *request) { req.query = map[string]any{"section": "login-policy"} },
		"GET /admin/config/security/changes":  func(_ *caseCtx, req *request) { req.query = map[string]any{"section": "login-policy"} },
		"POST /admin/config/security/settings": func(_ *caseCtx, req *request) {
			req.body = map[string]any{"section": "login-policy", "reset": []string{"auth.rememberAccountEnabled"}}
		},
		// 登录用巡检账号的正确密码：错密码会记登录失败，累计几次后同一 IP 的登录都要图形验证码。
		"POST /admin/auth/login": func(_ *caseCtx, req *request) {
			req.body = map[string]any{"username": "admin", "password": sweepPassword, "tenantId": testTenant}
		},
	})
}
