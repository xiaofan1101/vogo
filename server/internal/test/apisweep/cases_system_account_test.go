package apisweep

import (
	"context"
	"encoding/base32"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"vogo/internal/library/accountmfa"
	"vogo/internal/service/passwordreset"
	systemauth "vogo/internal/service/system/auth"
)

// sysNewPassword 是重置、修改密码时换上的新密码：和 sweepPassword 不同（改密码不允许新旧相同），同样满足强度规则。
const sysNewPassword = sweepPassword + "-new"

// sysLockDuration 是手动锁定巡检账号的时长：截止时间必须晚于当前时间。
const sysLockDuration = time.Hour

// sysRoleDataScope 是巡检角色的数据范围：取接口的默认值（本部门），不超出测试租户管理员能授出的范围。
const sysRoleDataScope = 3

// sysAccount 是巡检自己建的测试租户后台账号，每种用途一个：开关二次验证、锁定、重置和修改密码都对它们做，
// 不动测试数据里的账号和巡检的登录账号。
type sysAccount struct {
	id       string
	username string
	who      identity // 登录后的身份；没登录过时 token 为空
	secret   []byte   // 二次验证密钥（绑定过时）
	lastStep int64    // 已经用过的最大 TOTP 时间步：同一步的动态码只能用一次
}

// nextCode 算下一个可用的动态码：时间步要大于上次用过的，又不能超出服务端允许的前后各一步。
func (a *sysAccount) nextCode() string {
	step := max(a.lastStep+1, accountmfa.StepAt(time.Now())-accountmfa.SkewSteps)
	a.lastStep = step
	return accountmfa.CodeAt(a.secret, step)
}

// sysTenantAccount 按用途取（第一次时新建）巡检自己的后台账号。
func sysTenantAccount(c *caseCtx, purpose string) *sysAccount {
	st := sysState(c)
	if a := st.accounts[purpose]; a != nil {
		return a
	}
	username := sysUnique("apisweep_" + purpose)
	c.call("POST /admin/user/create", c.env().tenant, request{body: sysUserBody(username)})
	list := c.call("GET /admin/user/list", c.env().tenant, request{query: sysPage(map[string]any{"username": username})})
	a := &sysAccount{id: sysStr(sysFindRow(list.Data, "username", username)["id"]), username: username}
	st.accounts[purpose] = a
	return a
}

// sysUserBody 是新建后台账号的请求体：邮箱、手机号带序号保证唯一，找回密码要用到邮箱。
func sysUserBody(username string) map[string]any {
	return map[string]any{"username": username, "password": sweepPassword, "realName": "接口巡检账号",
		"email": username + "@example.com", "phone": fmt.Sprintf("139%08d", uniqueSeq.Add(1)), "gender": 0, "status": sysStatusEnabled}
}

// sysLoggedIn 取巡检账号并用它登录（只登录一次），返回的身份用来调「当前用户」类接口。
func sysLoggedIn(c *caseCtx, purpose string) *sysAccount {
	a := sysTenantAccount(c, purpose)
	if a.who.session.credential != nil {
		return a
	}
	res := c.call("POST /admin/auth/login", c.env().tenantAn, request{body: sysLoginBody(a.username)})
	a.who = identity{name: "巡检账号（" + purpose + "）", host: testTenantHost, session: res.browserSession()}
	return a
}

func sysLoginBody(username string) map[string]any {
	return map[string]any{"username": username, "password": sweepPassword, "tenantId": testTenant}
}

// sysSetupMfa 用账号自己的身份开始绑定二次验证，记下返回的密钥，之后按 TOTP 算法现场算动态码。
func sysSetupMfa(c *caseCtx, a *sysAccount) {
	res := c.call("POST /admin/user/mfa/setup", a.who, request{body: map[string]any{}})
	encoded, _ := sysData(res)["secret"].(string)
	if secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(encoded); err == nil && len(secret) > 0 {
		a.secret, a.lastStep = secret, 0
	}
}

// sysMfaAccount 取一个已经开启二次验证的巡检账号：登录、开始绑定、用动态码确认开启。
func sysMfaAccount(c *caseCtx, purpose string) *sysAccount {
	a := sysLoggedIn(c, purpose)
	if len(a.secret) > 0 {
		return a
	}
	sysSetupMfa(c, a)
	c.call("POST /admin/user/mfa/enable", a.who, request{body: map[string]any{"code": a.nextCode()}})
	return a
}

// sysStepUp 用巡检操作人本人依次绑定、复核、关闭，三个动作各用一个不同时间步。
// 避免改变其他巡检（例如加密管理）的登录要求。
func sysStepUp(c *caseCtx, req *request, who identity) {
	a := &sysAccount{who: who}
	sysSetupMfa(c, a)
	c.call("POST /admin/user/mfa/enable", who, request{body: map[string]any{"code": a.nextCode()}})
	req.as = &who
	req.body["operatorCode"] = a.nextCode()
	req.after = func() {
		c.call("POST /admin/user/mfa/disable", who, request{body: map[string]any{"password": sweepPassword, "code": a.nextCode()}})
	}
}

// sysResetCodes 记下找回密码发出的验证码（收件邮箱 → 验证码），重置密码的用例用它。
var sysResetCodes sync.Map

// 找回密码的两个测试替换点（见 service/system/auth/auth_password_reset.go 里「测试可替换」的说明）：
//   - 发送验证码前的图形验证码换成放行：图形验证码是挡机器人的，巡检没法识别图片；
//   - 投递验证码时先记下验证码再照常投递（投递连外部邮件服务，失败只写日志），重置密码时才有码可填。
//
// 在 init 里替换（Server 启动前），不和处理请求的协程抢着读写。
func init() {
	systemauth.VerifyPasswordResetCaptcha = func(context.Context, string, string) error { return nil }
	deliver := systemauth.AdminPasswordResetDeliver
	systemauth.AdminPasswordResetDeliver = func(ctx context.Context, d passwordreset.Delivery) {
		sysResetCodes.Store(strings.ToLower(d.Receiver), d.Code)
		deliver(ctx, d)
	}
}

func systemAccountCases() map[string]caseFunc {
	return map[string]caseFunc{
		// 二次验证、找回密码：都对巡检自己建的账号做。
		"POST /admin/auth/mfa/verify": func(c *caseCtx, req *request) {
			a := sysMfaAccount(c, "mfa_login")
			res := c.call("POST /admin/auth/login", c.env().tenantAn, request{body: sysLoginBody(a.username)})
			req.body = map[string]any{"ticket": sysData(res)["mfaTicket"], "code": a.nextCode()}
		},
		// 管理员关掉账户安全提醒要先输动态码；巡检只存一份开着的偏好。
		"POST /admin/user/notification-preferences": func(c *caseCtx, req *request) {
			req.body = map[string]any{"accountSecurity": true, "systemMessage": true, "todoTask": false}
		},
		// 每种填法各用一个新账号（前面的用例开过二次验证后，这个接口还会多一种原样回放的填法）。
		"POST /admin/user/mfa/enable": func(c *caseCtx, req *request) {
			a := sysLoggedIn(c, "mfa_toggle_"+c.variant)
			sysSetupMfa(c, a)
			req.as, req.body = &a.who, map[string]any{"code": a.nextCode()}
		},
		"POST /admin/user/mfa/recovery-codes": func(c *caseCtx, req *request) {
			a := sysMfaAccount(c, "mfa_codes")
			req.as, req.body = &a.who, map[string]any{"code": a.nextCode()}
		},
		// 关闭后不能重复使用同一个账号。每种填法对应自己已启用二次验证的账号。
		"POST /admin/user/mfa/disable": func(c *caseCtx, req *request) {
			a := sysMfaAccount(c, "mfa_toggle_"+c.variant)
			req.as, req.body = &a.who, map[string]any{"password": sweepPassword, "code": a.nextCode()}
		},
		// 管理员重置别人的二次验证：对开着二次验证的巡检账号做（重置后它的会话失效，之后不再用它）。
		"POST /admin/user/mfa/reset": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": sysMfaAccount(c, "mfa_login").id}
			sysStepUp(c, req, c.env().tenant)
		},
		"GET /admin/user/security": func(c *caseCtx, req *request) { req.query = map[string]any{"id": sysTenantAccount(c, "security").id} },
		"POST /admin/user/security": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{sysTenantAccount(c, "security").id}, "action": "require-mfa"}
		},
		"POST /admin/user/verify-contact": func(c *caseCtx, req *request) {
			a := sysLoggedIn(c, "verify")
			id, _ := strconv.ParseInt(a.id, 10, 64)
			code, _ := passwordreset.Issue(context.Background(), passwordreset.Subject{Realm: "admin_verify_email", TenantID: testTenant, Account: a.id, Target: a.username + "@example.com"}, id)
			req.as, req.body = &a.who, map[string]any{"password": sweepPassword, "code": code, "channel": "email"}
		},
		"POST /admin/auth/forgot-password/send-code": func(c *caseCtx, req *request) {
			a := sysTenantAccount(c, "forgot")
			req.body = map[string]any{"tenantId": testTenant, "username": a.username, "channel": "email"}
		},
		"POST /admin/auth/forgot-password/reset": func(c *caseCtx, req *request) {
			a := sysTenantAccount(c, "forgot")
			code, _ := sysResetCodes.Load(strings.ToLower(a.username + "@example.com"))
			req.body = map[string]any{"tenantId": testTenant, "username": a.username, "code": sysStr(code), "newPassword": sysNewPassword}
		},
		"POST /admin/user/create": sysEditUserCase,
		"POST /admin/user/update": sysEditUserCase,
		"POST /admin/user/lock":   sysLockUserCase,
		"POST /admin/user/password-change-request": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{sysTenantAccount(c, "lock").id}, "action": "require"}
		},
		"POST /admin/user/reset-password": sysResetPasswordCase,
		// 修改当前用户密码会让这个账号的其他会话失效，用巡检自己的账号，不用巡检的登录账号。
		"POST /admin/user/change-password": func(c *caseCtx, req *request) {
			// 其他用例可能撤销了已有会话，修改密码前用专用账号重新登录。
			sysTenantAccount(c, "password").who = identity{}
			a := sysLoggedIn(c, "password")
			req.as, req.body = &a.who, map[string]any{"oldPassword": sweepPassword, "newPassword": sysNewPassword}
		},
		"GET /admin/role/workspace": func(c *caseCtx, req *request) {
			if c.variant == variantFull {
				list := c.mustCall("GET /admin/role/list", c.env().tenant, request{query: sysPage(nil)})
				req.query["id"] = firstItem(list, "items")["id"]
			}
		},
		// 读取结果中的租户背景不是个人设置。仅回填允许自定义的个人背景和个人锁屏时间。
		"POST /admin/lock-screen/preferences": func(c *caseCtx, req *request) {
			if c.variant == variantRoundTrip {
				prefs := c.harvest().objectFor(c.op.Path)
				req.body = map[string]any{"autoLockMinutes": dataMap(prefs["autoLock"])["userMinutes"]}
				if prefs["allowUserOverride"] == true {
					req.body["settings"] = prefs["user"]
				}
			}
		},
		"POST /admin/role/permissions/create": writeSystemRoleCase,
		"POST /admin/role/permissions/update": writeSystemRoleCase,
		"POST /admin/role/status": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{sysCreateRole(c, "status")}, "status": sysStatusDisabled}
		},
		"POST /admin/role/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{sysCreateRole(c, "delete")}}
		},
		"POST /admin/dept/status": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{sysCreateDept(c)}, "status": sysStatusDisabled}
		},
		"POST /admin/dept/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{sysCreateDept(c)}}
		},
	}
}

// sysEditUserCase：编辑改巡检自己的账号（不带密码，改密码要走重置密码）；新建用唯一的用户名、邮箱、手机号。
//
// 修改当前用户密码在收尾阶段调，那时巡检的租户管理员已经退出登录、建不了账号，它用的账号在这里先建好。
func sysEditUserCase(c *caseCtx, req *request) {
	sysTenantAccount(c, "password")
	if c.variant == variantCreate {
		req.body = sysUserBody(sysUnique("apisweep_new"))
		return
	}
	a := sysTenantAccount(c, "edit")
	req.body = map[string]any{"id": a.id, "username": a.username, "realName": "接口巡检改名", "email": a.username + "@example.com",
		"phone": fmt.Sprintf("139%08d", uniqueSeq.Add(1)), "gender": 0, "status": sysStatusEnabled}
}

func sysLockUserCase(c *caseCtx, req *request) {
	req.body = map[string]any{"id": sysTenantAccount(c, "lock").id, "lockedUntil": time.Now().Add(sysLockDuration).Format(time.RFC3339)}
}

func sysResetPasswordCase(c *caseCtx, req *request) {
	req.body = map[string]any{"ids": []any{sysTenantAccount(c, "lock").id}, "password": sysNewPassword}
}

// sysRoleBody 是新建角色的完整请求：四类权限（菜单、部门、字段、开放接口）都要提交，没有就交空数组；
// catalogVersion 取自角色工作区，防止按过期的授权目录保存。
func sysRoleBody(c *caseCtx, code string) map[string]any {
	workspace := c.call("GET /admin/role/workspace", c.env().tenant, request{query: map[string]any{"id": 0}})
	return map[string]any{"name": "接口巡检角色", "code": code, "dataScope": sysRoleDataScope, "status": sysStatusEnabled,
		"menuIds": []any{}, "deptIds": []any{}, "fieldPermissions": []any{}, "apiPermissions": []any{},
		"catalogVersion": sysData(workspace)["catalogVersion"]}
}

// sysCreateRole 新建一个巡检角色，按编码从列表里找回它的编号（保存接口不返回编号）。
func sysCreateRole(c *caseCtx, purpose string) string {
	code := sysUnique("apisweep_" + purpose)
	c.call("POST /admin/role/permissions/create", c.env().tenant, request{body: sysRoleBody(c, code)})
	list := c.call("GET /admin/role/list", c.env().tenant, request{query: sysPage(map[string]any{"code": code})})
	return sysStr(sysFindRow(list.Data, "code", code)["id"])
}

// sysCreateDept 独立创建本地顶级部门，避免在目录同步管理的部门下手动新增。
func sysCreateDept(c *caseCtx) string {
	name := sysUnique("接口巡检部门")
	c.mustCall("POST /admin/dept/create", c.env().tenant, request{body: map[string]any{"pid": 0, "name": name, "status": sysStatusEnabled}})
	// 部门列表按上级分批返回，按名称搜索找回新建的部门。
	tree := c.call("GET /admin/dept/list", c.env().tenant, request{query: map[string]any{"keyword": name}})
	id := sysStr(sysFindRow(tree.Data, "name", name)["id"])
	if id == "" {
		c.s.t.Fatalf("%s 未找到新建的巡检部门", c.op.key())
	}
	return id
}

func init() {
	registerCases(map[string]caseFunc{
		// 踢出巡检自己的一个账号：先登录让它有在线会话再踢，不碰巡检登录用的管理员。自动填参在全量测试里会取到别的测试包
		// 留下、已经删掉的用户。
		"POST /admin/online/kick": func(c *caseCtx, req *request) {
			req.body = map[string]any{"userIds": []any{sysLoggedIn(c, "kick").id}}
		},
	})
}

func writeSystemRoleCase(c *caseCtx, req *request) {
	code := sysUnique("apisweep_role")
	req.body = sysRoleBody(c, code)
	if c.variant == variantUpdate {
		c.call("POST /admin/role/permissions/create", c.env().tenant, request{body: req.body})
		id := c.value("SELECT id FROM shared.admin_role WHERE tenant_id=$1 AND code=$2", testTenant, code)
		workspace := sysData(c.call("GET /admin/role/workspace", c.env().tenant, request{query: map[string]any{"id": id}}))
		req.body["id"], req.body["version"], req.body["catalogVersion"] = id, workspace["version"], workspace["catalogVersion"]
		req.body["name"] = "已修改的巡检角色"
	}
}
