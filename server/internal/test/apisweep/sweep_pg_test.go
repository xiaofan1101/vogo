package apisweep

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/sqlobserve"
)

// requestIDPrefix 标出巡检发出的请求：数据库语句按这个请求编号归到发出它的那次调用。
const requestIDPrefix = "apisweep-"

// TestEveryAPIRouteRunsPostgres 按接口文档逐个调用全部接口（后台、会员、门户、回调），用测试数据里的两个租户：
// 除会改写源码的接口外，每个接口都要独立调通，每种已执行的正向填法都要成功。连库全量测试采集 SQL 时，这里发出的语句
// 和别的测试一起进入 SQL 大数据量性能测试；每次调用发了几条语句写进报告（设置 VOGO_APISWEEP_OUT 时）。
// 巡检会改平台级设置（加密主密钥、会员登录站点）、留下平台租户的数据，只能在一次性测试库上跑，
// 连库全量测试（scripts/vogo/ci/test-postgres.sh）把它放在所有包之后；同一个库要再跑先重建。
func TestEveryAPIRouteRunsPostgres(t *testing.T) {
	ops, err := loadOperations()
	if err != nil {
		t.Fatal(err)
	}
	e := setupEnv(t)
	counter := installStatementCounter(t)
	s := &sweep{t: t, env: e, h: newHarvest(), counter: counter, byKey: map[string]*operation{}}
	for _, op := range ops {
		s.byKey[op.key()] = op
	}
	s.login(t)
	s.setup(t)
	s.checkReferenceOptions(t)
	for _, op := range ordered(ops) {
		s.run(t, op)
	}
	s.background(t)
	rep := s.report(ops)
	writeReport(t, rep)
	for _, line := range rep.unexpected() {
		t.Error(line)
	}
}

type sweep struct {
	t       *testing.T
	env     *env
	byKey   map[string]*operation
	h       *harvest
	counter *statementCounter
	seq     atomic.Int64
	results []callResult
}

// callResult 是一次调用的结果。
type callResult struct {
	Op         string              `json:"op"`
	Summary    string              `json:"summary"`
	Phase      string              `json:"phase"`
	Variant    string              `json:"variant"`
	Identity   string              `json:"identity"`
	Status     int                 `json:"status"`
	Code       int                 `json:"code"`
	Reason     string              `json:"reason,omitempty"`
	WantError  *failureExpectation `json:"wantError,omitempty"`
	Message    string              `json:"message,omitempty"`
	Statements int                 `json:"statements"`
	Millis     float64             `json:"millis"`
	OK         bool                `json:"ok"`

	Fields []string `json:"fields,omitempty"`
}

// login 用真实登录接口登录三个账号：平台管理员、测试租户管理员、测试租户会员。
func (s *sweep) login(t *testing.T) {
	t.Helper()
	e := s.env
	e.platform = s.adminLogin(t, "平台管理员", platformHost, platformTenant)
	e.tenant = s.adminLogin(t, "测试租户管理员", testTenantHost, testTenant)
	var username string
	if err := e.db.QueryRow("SELECT username FROM shared.tenant_member WHERE tenant_id = $1 AND id = $2", testTenant, testMemberID).
		Scan(&username); err != nil {
		t.Fatal(err)
	}
	op := &operation{Method: "POST", Path: apiPrefix + "/member/login", bodyKind: "json"}
	res := s.do(op, e.tenantAn, "login", request{query: map[string]any{}, body: map[string]any{"username": username, "password": sweepPassword}})
	e.member = identity{name: "测试租户会员", host: testTenantHost, session: sessionOf(t, res)}
}

func (s *sweep) adminLogin(t *testing.T, name, host, tenant string) identity {
	t.Helper()
	op := &operation{Method: "POST", Path: apiPrefix + "/admin/auth/login", bodyKind: "json"}
	res := s.do(op, identity{name: "匿名", host: host}, "login",
		request{query: map[string]any{}, body: map[string]any{"username": "admin", "password": sweepPassword, "tenantId": tenant}})
	return identity{name: name, host: host, session: sessionOf(t, res)}
}

func sessionOf(t *testing.T, res response) browserSession {
	t.Helper()
	data, _ := res.Data.(map[string]any)
	if _, leaked := data["accessToken"]; leaked {
		t.Fatal("登录响应不能包含访问令牌")
	}
	session := res.browserSession()
	if session.credential == nil || session.proof == nil {
		t.Fatalf("登录失败：code=%d %s", res.Code, res.Message)
	}
	return session
}

// setup 按 setupSteps 做准备；准备失败时后面很多接口调不通，直接报错。
func (s *sweep) setup(t *testing.T) {
	t.Helper()
	for _, step := range setupSteps {
		op := s.byKey[step.op]
		if op == nil {
			t.Fatalf("准备步骤的接口 %s 不在接口文档里", step.op)
		}
		res := s.do(op, step.who(s.env), "setup", request{query: map[string]any{}, body: step.body(s.h)})
		if res.Code != consts.CodeSuccess {
			t.Fatalf("准备步骤 %s 失败：code=%d %s", step.op, res.Code, res.Message)
		}
	}
}

// run 按接口的每种填法各调一次；一种身份没有权限时换下一种。
func (s *sweep) run(t *testing.T, op *operation) {
	sorted := false
	if _, skip := notCalled[op.key()]; skip {
		return
	}
	for _, variant := range variantsFor(op) {
		req, ok := build(op, s.h, variant)
		if !ok {
			continue
		}
		applyCase(s, op, variant, &req)
		identities := s.env.identitiesFor(op)
		if req.as != nil {
			identities = []identity{*req.as}
		}
		// 成对写接口还要验证对不存在的主键执行修改会被拒绝。
		base := strings.TrimSuffix(op.key(), "/"+op.verb())
		paired := (variant == variantCreate || variant == variantUpdate) &&
			s.byKey[base+"/create"] != nil && s.byKey[base+"/update"] != nil
		succeeded := false
		for _, who := range identities {
			res := s.do(op, who, variant, req)
			if res.Status >= 200 && res.Status < 400 && res.Code == consts.CodeSuccess {
				succeeded = true
				if paired && variant == variantUpdate {
					s.checkMissingUpdate(t, op, who, req)
				}
			}
			if !sorted && op.Method == "GET" && op.queryParams["sortBy"] != nil && res.Status == 200 && res.Code == consts.CodeSuccess {
				sorted = true
				s.checkListOrder(t, op, who, req)
			}
			if res.Code != consts.CodeNoPermission && res.Code != consts.CodeNotLoggedIn {
				break
			}
		}
		if req.after != nil {
			req.after()
		}
		if req.wantError == nil && !succeeded {
			t.Errorf("%s 的 %s 用例未独立调通，详见巡检记录", op.key(), variant)
		}
	}
}

// do 发一次请求，记下结果和这次请求发出的语句数；成功时收集响应里的编号。
func (s *sweep) do(op *operation, who identity, variant string, req request) response {
	requestID := fmt.Sprintf("%s%d", requestIDPrefix, s.seq.Add(1))
	clearRateLimits()
	started := time.Now()
	res, err := s.env.client.call(op, who, req, requestID)
	result := callResult{WantError: req.wantError, Op: op.key(), Summary: op.Summary, Phase: phaseNames[phaseOf(op)], Variant: variant, Identity: who.name,
		Millis: float64(time.Since(started).Microseconds()) / 1000, Statements: s.counter.take(requestID)}
	if err != nil {
		result.Code, result.Message = -1, err.Error()
	} else {
		result.Status, result.Code, result.Message, result.Reason = res.Status, res.Code, res.Message, res.Reason
		result.OK = res.Status >= 200 && res.Status < 400 && res.Code == consts.CodeSuccess
		if result.OK {
			s.h.collect(op.Path, res.Data)
			if err = runAfterSuccess(op.key()); err != nil {
				result.OK, result.Message = false, err.Error()
			}
		}
	}
	if !result.OK {
		// 请求中有密码、验证码、一次性许可和密钥，诊断报告只记录字段名。
		result.Fields = slices.Sorted(maps.Keys(req.body))
		result.Fields = append(result.Fields, slices.Sorted(maps.Keys(req.query))...)
	}
	s.results = append(s.results, result)
	return res
}

// rateLimitKeys 是限流计数在 Redis 里的键：巡检一秒内调几十个接口，每次调用前清掉，不让限流挡住后面的接口。
const rateLimitKeys = "vogo:ratelimit:*"

func clearRateLimits() {
	ctx := context.Background()
	cursor := "0"
	for {
		reply, err := g.Redis().Do(ctx, "SCAN", cursor, "MATCH", rateLimitKeys, "COUNT", 1000)
		if err != nil {
			return
		}
		parts := reply.Vars()
		if len(parts) != 2 {
			return
		}
		cursor = parts[0].String()
		if keys := parts[1].Interfaces(); len(keys) > 0 {
			_, _ = g.Redis().Do(ctx, "DEL", keys...)
		}
		if cursor == "0" {
			return
		}
	}
}

// statementCounter 按请求编号数数据库语句。它和采集 SQL 的记录器各自挂在 sqlobserve 上，不包装记录器：
// 记录器按调用栈判断语句是谁发的，包一层这里（测试文件）的函数，巡检发出的业务语句就会被当成测试语句。
type statementCounter struct {
	mu     sync.Mutex
	counts map[string]int
}

func installStatementCounter(t *testing.T) *statementCounter {
	c := &statementCounter{counts: map[string]int{}}
	remove := sqlobserve.Add(func(ctx context.Context, _ string, _ []any) {
		if id, ok := ctx.Value(consts.CtxKeyTraceId).(string); ok && strings.HasPrefix(id, requestIDPrefix) {
			c.mu.Lock()
			c.counts[id]++
			c.mu.Unlock()
		}
	})
	t.Cleanup(remove)
	return c
}

func (c *statementCounter) take(id string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := c.counts[id]
	delete(c.counts, id)
	return n
}

// 复用已通过校验和授权的请求，仅替换主键。不存在的记录不能被插入或当作更新成功。
func (s *sweep) checkMissingUpdate(t *testing.T, op *operation, who identity, req request) {
	t.Helper()
	req.body = maps.Clone(req.body)
	req.body["id"] = "9000000000999999999"
	if op.key() == "POST /admin/platform/tenant/update" {
		req.body["id"] = "vgnone99"
	}
	clearRateLimits()
	requestID := fmt.Sprintf("%s%d", requestIDPrefix, s.seq.Add(1))
	res, err := s.env.client.call(op, who, req, requestID)
	s.counter.take(requestID)
	if err != nil || res.Status >= 500 || res.Code == consts.CodeSuccess || res.Code == consts.CodeNotLoggedIn {
		t.Errorf("%s 修改不存在的记录未返回业务错误: status=%d code=%d err=%v", op.key(), res.Status, res.Code, err)
	}
}
