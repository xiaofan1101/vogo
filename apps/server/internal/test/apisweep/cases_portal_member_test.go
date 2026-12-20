package apisweep

import (
	"encoding/base32"
	"fmt"
	"sync/atomic"
	"time"

	"vogo/internal/library/accountmfa"
)

// 会员账号相关的用例：注册、重新验证密码、改密码、注销、解除邮箱和二次验证。

func init() {
	registerCases(map[string]caseFunc{
		"POST /member/register":                 caseMemberRegister,
		"POST /member/login":                    caseMemberLogin,
		"POST /member/security/reauth/password": caseReauthPassword,
		"POST /member/password/change":          casePasswordChange,
		"POST /member/account/delete":           caseAccountDelete,
		"POST /member/email/unbind":             caseEmailUnbind,
		"POST /member/mfa/setup":                caseMfaSetup,
		"POST /member/mfa/enable":               caseMfaEnable,
		"POST /member/mfa/recovery-codes":       caseMfaRecoveryCodes,
		"POST /member/mfa/verify":               caseMfaVerify,
		"POST /member/mfa/disable":              caseMfaDisable,
	})
}

// portalNewPassword 是改密码用例换上的新密码：在巡检密码后面加一段，满足密码强度且与原密码不同。
const portalNewPassword = sweepPassword + "-renewed"

var portalMemberSeq atomic.Int64

// portalMember 是用例自己注册并登录的会员。
type portalMember struct {
	username string
	id       string
	who      identity
}

func newPortalUsername(label string) string {
	return fmt.Sprintf("sweep_portal_%s_%d", label, portalMemberSeq.Add(1))
}

// registerBody 是会员注册的请求体：注册必须勾选同意，并带上官网当前展示的《用户协议》《隐私政策》版本。
func registerBody(c *caseCtx, username string) map[string]any {
	versions := dataMap(c.call("GET /site/legal/versions", c.env().tenantAn, request{}).Data)
	return map[string]any{"username": username, "password": sweepPassword, "nickname": "接口巡检会员", "agreed": true,
		"termsVersion": dataString(versions, "termsVersion"), "privacyVersion": dataString(versions, "privacyVersion")}
}

func registerPortalMember(c *caseCtx, label string) string {
	username := newPortalUsername(label)
	c.mustCall("POST /member/register", c.env().tenantAn, request{body: registerBody(c, username)})
	return username
}

// newPortalMember 用官网注册接口注册一个会员并用密码登录。
func newPortalMember(c *caseCtx, label string) portalMember {
	return loginPortalMember(c, registerPortalMember(c, label))
}

// loginPortalMember 用巡检密码登录会员；开启了二次验证的会员拿不到令牌（要走 mfa/verify）。
func loginPortalMember(c *caseCtx, username string) portalMember {
	res := c.call("POST /member/login", c.env().tenantAn, request{body: map[string]any{"username": username, "password": sweepPassword}})
	data := dataMap(res.Data)
	return portalMember{username: username, id: dataString(data, "memberId"),
		who: identity{name: "会员 " + username, host: testTenantHost, token: dataString(data, "accessToken")}}
}

// reauthGrant 用密码再验证，拿到只能用于 action 这一种操作的一次性许可。
func reauthGrant(c *caseCtx, m portalMember, action string) string {
	res := c.call("POST /member/security/reauth/password", m.who, request{body: map[string]any{"password": sweepPassword, "action": action}})
	return dataString(dataMap(res.Data), "grant")
}

// caseMemberRegister 用新账号名注册，带上协议同意（不同意或版本不对会被拒绝）。
func caseMemberRegister(c *caseCtx, req *request) {
	req.body = registerBody(c, newPortalUsername("register"))
	req.as = &c.env().tenantAn
}

func caseMemberLogin(c *caseCtx, req *request) {
	req.as = &c.env().tenantAn
	req.body = map[string]any{"username": registerPortalMember(c, "login"), "password": sweepPassword}
}

// caseReauthPassword 使用独立会员，避免影响其他流程的操作许可。
func caseReauthPassword(c *caseCtx, req *request) {
	m := newPortalMember(c, "reauth")
	req.body = map[string]any{"password": sweepPassword, "action": "delete_account"}
	req.as = &m.who
}

// casePasswordChange 改自己注册的会员的密码（改密码让会员的其他会话失效）。
func casePasswordChange(c *caseCtx, req *request) {
	m := newPortalMember(c, "password")
	req.body = map[string]any{"oldPassword": sweepPassword, "newPassword": portalNewPassword}
	req.as = &m.who
}

// caseAccountDelete 注销自己注册的会员：先用密码再验证拿注销许可，账号名要与当前会员一致。
func caseAccountDelete(c *caseCtx, req *request) {
	m := newPortalMember(c, "delete")
	req.body = map[string]any{"grant": reauthGrant(c, m, "delete_account"), "username": m.username}
	req.as = &m.who
}

// caseEmailUnbind 解除邮箱要会员已有邮箱：注册不填邮箱，先由后台给会员填上，再重新登录（后台改资料可能让会员已有的会话失效），
// 最后用密码再验证拿解除邮箱的许可。
func caseEmailUnbind(c *caseCtx, req *request) {
	m := newPortalMember(c, "email")
	c.call("POST /admin/member/update", c.env().tenant, request{body: map[string]any{"id": m.id, "username": m.username,
		"email": m.username + "@example.com", "nickname": "接口巡检会员", "status": 1}})
	m = loginPortalMember(c, m.username)
	req.body = map[string]any{"grant": reauthGrant(c, m, "unbind_email")}
	req.as = &m.who
}

// portalMfa 是二次验证几个接口共用的会员：开启、换恢复码、登录时验证、关闭依次作用在它身上。
type portalMfa struct {
	member   portalMember
	secret   []byte
	lastStep int64 // 最近用过的动态码时间步：同一时间步的码只能用一次
	enabled  bool
	used     int // 已用掉的恢复码个数
}

var portalMfas perSweep[portalMfa]

func mfaState(c *caseCtx) *portalMfa {
	return portalMfas.get(c, func() *portalMfa { return &portalMfa{member: newPortalMember(c, "mfa")} })
}

// totpEncoding 是验证器通用的 base32 密钥写法（大写、不带填充），与 mfa/setup 返回的 secret 一致。
var totpEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// setup 开始绑定：服务端生成新的待确认密钥，返回给验证器用的 base32 密钥。
func (st *portalMfa) setup(c *caseCtx) {
	res := c.call("POST /member/mfa/setup", st.member.who, request{body: map[string]any{}})
	st.secret, _ = totpEncoding.DecodeString(dataString(dataMap(res.Data), "secret"))
}

// nextTotp 返回下一个能用的动态码：用过的时间步不能再用，所以每次至少往后取一步（服务端接受前后各一步）。
func (st *portalMfa) nextTotp() string {
	step := max(accountmfa.StepAt(time.Now()), st.lastStep+1)
	st.lastStep = step
	return accountmfa.CodeAt(st.secret, step)
}

// ensureEnabled 让会员开启二次验证：前面的开启用例没有成功（或还没轮到）时这里自己开启。
func (st *portalMfa) ensureEnabled(c *caseCtx) {
	if st.enabled {
		return
	}
	st.setup(c)
	c.call("POST /member/mfa/enable", st.member.who, request{body: map[string]any{"code": st.nextTotp()}})
	st.enabled = true
}

// recoveryCode 取一个还没用过的恢复码：换过恢复码时用最新的一组，否则用开启时返回的那组（都从成功的响应里收集）。
func (st *portalMfa) recoveryCode(c *caseCtx) string {
	obj := c.harvest().objectFor(apiPrefix + "/member/mfa/recovery-codes")
	if obj == nil {
		obj = c.harvest().objectFor(apiPrefix + "/member/mfa/enable")
	}
	codes, _ := dataMap(obj)["recoveryCodes"].([]any)
	if st.used >= len(codes) {
		return ""
	}
	st.used++
	return fmt.Sprint(codes[st.used-1])
}

// caseMfaSetup 用一个单独的会员开始绑定：共用会员的绑定在开启用例里做，免得这里重新生成密钥让开启用例的动态码对不上。
func caseMfaSetup(c *caseCtx, req *request) {
	m := newPortalMember(c, "mfasetup")
	req.body = map[string]any{}
	req.as = &m.who
}

// caseMfaEnable 先开始绑定拿到密钥，再用按密钥算出的当前动态码确认开启。
func caseMfaEnable(c *caseCtx, req *request) {
	st := mfaState(c)
	st.setup(c)
	req.body = map[string]any{"code": st.nextTotp()}
	req.as = &st.member.who
	st.enabled = true
}

// caseMfaRecoveryCodes 用下一个时间步的动态码换一组新的恢复码。
func caseMfaRecoveryCodes(c *caseCtx, req *request) {
	st := mfaState(c)
	st.ensureEnabled(c)
	req.body = map[string]any{"code": st.nextTotp()}
	req.as = &st.member.who
}

// caseMfaVerify 开启了二次验证的会员用密码登录只拿到二次验证票据，再用一个恢复码完成登录
// （动态码在同一时间窗口里已经用过两次，恢复码不受时间步限制）。
func caseMfaVerify(c *caseCtx, req *request) {
	st := mfaState(c)
	st.ensureEnabled(c)
	login := c.call("POST /member/login", c.env().tenantAn, request{body: map[string]any{"username": st.member.username, "password": sweepPassword}})
	req.body = map[string]any{"ticket": dataString(dataMap(login.Data), "mfaTicket"), "code": st.recoveryCode(c)}
	req.as = &c.env().tenantAn
}

// caseMfaDisable 用另一个恢复码关闭二次验证（关闭会让这个会员的会话失效，所以放在共用会员的最后一步）。
func caseMfaDisable(c *caseCtx, req *request) {
	st := mfaState(c)
	st.ensureEnabled(c)
	req.body = map[string]any{"code": st.recoveryCode(c)}
	req.as = &st.member.who
}
