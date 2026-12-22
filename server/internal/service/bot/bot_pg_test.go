package bot

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/library/ratelimit"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

const (
	testOwner    = "bot-test"
	testConfigID = 7
	feishuHook   = "https://open.feishu.cn/open-apis/bot/v2/hook/fixture"
)

// testConfigs 充当一个模块自己的配置表：租户 → 配置。
var testConfigs sync.Map

func init() {
	RegisterOwner(testOwner, Owner{
		Load: func(_ context.Context, _ gdb.TX, tenant string, id int64) (botplatform.Config, bool, error) {
			value, ok := testConfigs.Load(tenant)
			if !ok || id != testConfigID {
				return botplatform.Config{}, false, nil
			}
			return value.(botplatform.Config), true, nil
		},
		Authorize: func(context.Context) error { return nil },
	})
}

type fakeClient struct {
	mu      sync.Mutex
	results []botplatform.Result
	sent    []botplatform.Target
	keys    []string
	users   map[string]string
	misses  int
	lookups int
	lookErr error
}

func (f *fakeClient) Send(_ context.Context, _ botplatform.Config, target botplatform.Target, _ botplatform.Message, key string) botplatform.Result {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent, f.keys = append(f.sent, target), append(f.keys, key)
	if len(f.results) == 0 {
		return botplatform.Result{Status: StatusSent}
	}
	result := f.results[0]
	f.results = f.results[1:]
	return result
}

func (f *fakeClient) FindUser(_ context.Context, _ botplatform.Config, phone, _ string) (string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups++
	if f.lookErr != nil {
		return "", 0, f.lookErr
	}
	if id := f.users[phone]; id != "" {
		return id, 0, nil
	}
	return "", f.misses, botplatform.ErrUserNotFound
}

func (f *fakeClient) Check(context.Context, botplatform.Config) error { return nil }
func (f *fakeClient) ListGroups(context.Context, botplatform.Config) ([]botplatform.Group, error) {
	return nil, nil
}
func (f *fakeClient) CreateGroup(_ context.Context, _ botplatform.Config, name string, users []string) (botplatform.Group, error) {
	return botplatform.Group{ID: "chat-" + strconv.Itoa(len(users)), Name: name}, nil
}
func (f *fakeClient) WaitForGroupCode(ctx context.Context, _ botplatform.Config, code string, connected func()) (botplatform.BoundGroup, error) {
	connected()
	if code == "" {
		return botplatform.BoundGroup{}, errors.New("missing code")
	}
	return botplatform.BoundGroup{Group: botplatform.Group{ID: "cid-1", Name: "运维群"}, Sender: "张三"}, ctx.Err()
}

func allowAll(context.Context, string) ratelimit.Decision { return ratelimit.Decision{Allowed: true} }

type scenario struct {
	tenant  bizfixture.CommittedTenant
	client  *fakeClient
	service *Service
	ref     ConfigRef
}

func newScenario(t *testing.T, config botplatform.Config) *scenario {
	t.Helper()
	pgtest.RequireDB(t)
	tenant := bizfixture.NewCommittedTenant(t)
	t.Cleanup(func() {
		testConfigs.Delete(tenant.ID)
		for _, table := range []string{"shared.bot_message", "shared.bot_user_link"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM "+table+" WHERE tenant_id=$1", tenant.ID); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	testConfigs.Store(tenant.ID, config)
	client := &fakeClient{users: map[string]string{}, misses: 1}
	return &scenario{tenant: tenant, client: client, service: newService(client, allowAll, time.Now), ref: ConfigRef{Owner: testOwner, ID: testConfigID}}
}

func (s *scenario) ctx() context.Context {
	return bizctx.WithValues(context.Background(), bizctx.Values{TenantID: s.tenant.ID, UserID: s.tenant.Actor})
}

func (s *scenario) destinations(t *testing.T, users ...int64) []Destination {
	t.Helper()
	var result []Destination
	if err := tenancy.WithTenantContext(s.ctx(), s.tenant.ID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		result, err = DestinationsTx(ctx, tx, s.tenant.ID, s.ref, users)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return result
}

func (s *scenario) setContact(t *testing.T, phone, email string) {
	t.Helper()
	s.tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: s.tenant.ID, Id: s.tenant.Actor}).Data(do.AdminUser{Phone: phone, Email: email}).Update()
		return err
	})
}

func (s *scenario) enqueue(t *testing.T, key string, destinations []Destination) {
	t.Helper()
	s.tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		return EnqueueTx(ctx, tx, s.tenant.ID, s.ref, destinations, Message{Title: "待办", Content: "请审批", OccurredAt: time.Now()}, Source{Kind: "test", Key: key})
	})
}

func (s *scenario) messages(t *testing.T) []entity.BotMessage {
	t.Helper()
	var rows []entity.BotMessage
	if err := tenancy.WithTenantContext(s.ctx(), s.tenant.ID, func(ctx context.Context, tx gdb.TX) error {
		return dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: s.tenant.ID}).Order("id").Scan(&rows)
	}); err != nil {
		t.Fatal(err)
	}
	return rows
}

func (s *scenario) makeDue(t *testing.T) {
	t.Helper()
	s.tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: s.tenant.ID}).Data(do.BotMessage{ScheduledAt: gtime.New(time.Now().Add(-time.Second))}).Update()
		return err
	})
}

func bothConfig() botplatform.Config {
	return botplatform.Config{Platform: botplatform.Feishu, Webhook: botplatform.WebhookConfig{Enabled: true, URL: feishuHook},
		App: botplatform.AppConfig{Enabled: true, AppID: "cli_a", Secret: "s", Groups: []botplatform.Group{{ID: "oc_1", Name: "运维群"}}}}
}

func TestEveryEnabledDestinationIsUsedPostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	destinations := s.destinations(t, s.tenant.Actor, 999999)
	if len(destinations) != 3 || destinations[0].Kind != "webhook" || destinations[1].Name != "运维群" || destinations[2].UserID != s.tenant.Actor {
		t.Fatalf("%+v", destinations)
	}
	config := bothConfig()
	config.App.Enabled = false
	testConfigs.Store(s.tenant.ID, config)
	if destinations = s.destinations(t, s.tenant.Actor); len(destinations) != 1 || destinations[0].Kind != "webhook" {
		t.Fatalf("disabled app is still used: %+v", destinations)
	}
	testConfigs.Delete(s.tenant.ID)
	if destinations = s.destinations(t, s.tenant.Actor); len(destinations) != 0 {
		t.Fatalf("missing configuration has destinations: %+v", destinations)
	}
}

// 排队以后配置换了群、停用或删除：消息不能改发到别的群。
func TestQueuedMessagesNeverMoveToAnotherGroupPostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	group := s.destinations(t)[1]
	config := bothConfig()
	config.App.Groups = []botplatform.Group{{ID: "oc_2", Name: "运维群"}}
	testConfigs.Store(s.tenant.ID, config)
	result, err := s.service.Send(s.ctx(), s.tenant.ID, s.ref, group, Message{Title: "t", Content: "c"}, "k")
	if err != nil || result.Status != StatusCancelled || result.Reason.Key != "bot.reason_target_removed" {
		t.Fatalf("%+v %v", result, err)
	}
	testConfigs.Delete(s.tenant.ID)
	if result, err = s.service.Send(s.ctx(), s.tenant.ID, s.ref, group, Message{Title: "t", Content: "c"}, "k"); err != nil || result.Status != StatusFailed || result.Reason.Key != "bot.reason_config_disabled" {
		t.Fatalf("%+v %v", result, err)
	}
	if len(s.client.sent) != 0 {
		t.Fatalf("message was sent: %+v", s.client.sent)
	}
}

func TestPrivateMessagesFindTheUserOncePostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	s.setContact(t, "13800138000", "")
	s.client.users["13800138000"] = "ou_1"
	person := s.destinations(t, s.tenant.Actor)[2]
	send := func() Result {
		t.Helper()
		result, err := s.service.Send(s.ctx(), s.tenant.ID, s.ref, person, Message{Title: "t", Content: "c"}, "k")
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	send()
	send()
	if s.client.lookups != 1 || s.client.sent[0].ID != "ou_1" || s.client.sent[1].ID != "ou_1" {
		t.Fatalf("lookups=%d sent=%+v", s.client.lookups, s.client.sent)
	}
	// 平台说这个人不可用：作废保存的编号，下次重新查。
	s.client.results = []botplatform.Result{{Status: StatusFailed, InvalidUser: true}}
	send()
	send()
	if s.client.lookups != 2 {
		t.Fatalf("invalid link was kept, lookups=%d", s.client.lookups)
	}
	// 改了手机号要重新查；没找到的 24 小时内不再查。
	s.setContact(t, "13900139000", "")
	for range 2 {
		if result := send(); result.Status != StatusFailed || result.Reason.Key != "bot.reason_user_not_found" {
			t.Fatalf("%+v", result)
		}
	}
	if s.client.lookups != 3 {
		t.Fatalf("missing user was asked again, lookups=%d", s.client.lookups)
	}
	// 管理员点「重新查找」后立刻重查。
	s.client.users["13900139000"] = "ou_2"
	if err := s.service.ResetLookups(s.ctx(), ToolInput{Ref: s.ref, Config: botplatform.Config{Platform: botplatform.Feishu, App: botplatform.AppConfig{AppID: "cli_a"}}}); err != nil {
		t.Fatal(err)
	}
	if result := send(); result.Status != StatusSent || s.client.sent[len(s.client.sent)-1].ID != "ou_2" {
		t.Fatalf("%+v", result)
	}
}

func TestLookupOutageIsNotRememberedPostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	s.setContact(t, "13800138000", "")
	person := s.destinations(t, s.tenant.Actor)[2]
	s.client.lookErr = errors.New("database is down")
	if _, err := s.service.Send(s.ctx(), s.tenant.ID, s.ref, person, Message{Title: "t", Content: "c"}, "k"); err == nil {
		t.Fatal("outage was swallowed")
	}
	s.client.lookErr = nil
	s.client.users["13800138000"] = "ou_1"
	if result, err := s.service.Send(s.ctx(), s.tenant.ID, s.ref, person, Message{Title: "t", Content: "c"}, "k"); err != nil || result.Status != StatusSent {
		t.Fatalf("%+v %v", result, err)
	}
}

// 企业微信查找失败满 20 次后停止查找，避免接口被停一天。
func TestWeComLookupFailuresAreCappedPostgres(t *testing.T) {
	s := newScenario(t, botplatform.Config{Platform: botplatform.WeCom, App: botplatform.AppConfig{Enabled: true, CorpID: "ww1", AgentID: "1", Secret: "s"}})
	s.setContact(t, "13800138000", "a@example.com")
	s.tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.BotUserLink.Ctx(ctx).TX(tx).Data(do.BotUserLink{Id: snowflake.GenID(), TenantId: s.tenant.ID, Platform: botplatform.WeCom, Scope: "ww1",
			UserId: 1, ContactHash: "x", MissCount: weComMissLimit - 1, CheckedAt: gtime.Now()}).Insert()
		return err
	})
	person := s.destinations(t, s.tenant.Actor)[0]
	first, err := s.service.Send(s.ctx(), s.tenant.ID, s.ref, person, Message{Title: "t", Content: "c"}, "k")
	if err != nil || first.Reason.Key != "bot.reason_user_not_found" || s.client.lookups != 1 {
		t.Fatalf("%+v %v lookups=%d", first, err, s.client.lookups)
	}
	s.setContact(t, "13900139000", "a@example.com")
	second, err := s.service.Send(s.ctx(), s.tenant.ID, s.ref, person, Message{Title: "t", Content: "c"}, "k")
	if err != nil || second.Reason.Key != "bot.reason_lookup_exhausted" || s.client.lookups != 1 {
		t.Fatalf("%+v %v lookups=%d", second, err, s.client.lookups)
	}
}

func TestLinkedIdentityIsUsedWithoutAskingThePlatformPostgres(t *testing.T) {
	config := bothConfig()
	config.App.IdentitySourceID = 55
	s := newScenario(t, config)
	s.tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.AdminExternalIdentity.Ctx(ctx).TX(tx).Data(do.AdminExternalIdentity{Id: snowflake.GenID(), TenantId: s.tenant.ID, SourceId: 55,
			ExternalId: "ou_identity", UserId: s.tenant.Actor, Username: "u", Status: "active"}).Insert()
		return err
	})
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.admin_external_identity WHERE tenant_id=$1", s.tenant.ID)
	})
	person := s.destinations(t, s.tenant.Actor)[2]
	if result, err := s.service.Send(s.ctx(), s.tenant.ID, s.ref, person, Message{Title: "t", Content: "c"}, "k"); err != nil || result.Status != StatusSent {
		t.Fatalf("%+v %v", result, err)
	}
	if s.client.lookups != 0 || s.client.sent[0].ID != "ou_identity" {
		t.Fatalf("lookups=%d sent=%+v", s.client.lookups, s.client.sent)
	}
}

func TestQueueSendsEachEventOncePostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	destinations := s.destinations(t)
	s.enqueue(t, "event-1", append(destinations, destinations[0]))
	s.enqueue(t, "event-1", destinations)
	if err := s.service.drain(s.ctx(), s.tenant.ID); err != nil {
		t.Fatal(err)
	}
	rows := s.messages(t)
	if len(rows) != 2 || len(s.client.sent) != 2 {
		t.Fatalf("rows=%d sent=%d", len(rows), len(s.client.sent))
	}
	for _, row := range rows {
		if row.Status != StatusSent || row.Attempts != 1 || row.SentAt == nil || row.Payload.Contains("content") {
			t.Fatalf("%+v", row)
		}
	}
}

func TestRateLimitDoesNotUseUpAttemptsPostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	s.enqueue(t, "event", s.destinations(t)[:1])
	limited := true
	s.service.allow = func(context.Context, string) ratelimit.Decision {
		return ratelimit.Decision{Allowed: !limited, RetryAfter: 40 * time.Second}
	}
	for range maxAttempts + 2 {
		if err := s.service.drain(s.ctx(), s.tenant.ID); err != nil {
			t.Fatal(err)
		}
		row := s.messages(t)[0]
		if row.Status != statusQueued || row.Attempts != 0 || time.Until(row.ScheduledAt.Time) < 30*time.Second {
			t.Fatalf("%+v", row)
		}
		s.makeDue(t)
	}
	limited = false
	if err := s.service.drain(s.ctx(), s.tenant.ID); err != nil {
		t.Fatal(err)
	}
	if row := s.messages(t)[0]; row.Status != StatusSent || row.Attempts != 1 {
		t.Fatalf("%+v", row)
	}
}

func TestFailuresStopAfterFiveAttemptsPostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	s.enqueue(t, "event", s.destinations(t)[:1])
	for range maxAttempts + 1 {
		s.client.results = append(s.client.results, botplatform.Result{Status: StatusUnknown, Reason: i18n.M("bot.reason_unconfirmed")})
	}
	for range maxAttempts + 1 {
		if err := s.service.drain(s.ctx(), s.tenant.ID); err != nil {
			t.Fatal(err)
		}
		s.makeDue(t)
	}
	row := s.messages(t)[0]
	if row.Status != StatusFailed || row.Attempts != maxAttempts || len(s.client.sent) != maxAttempts || row.Error != "bot.reason_unconfirmed" {
		t.Fatalf("%+v sent=%d", row, len(s.client.sent))
	}
	// 重试同一条投递时标识不变，飞书据此去重。
	for _, key := range s.client.keys {
		if key != s.client.keys[0] || len(key) > 50 {
			t.Fatalf("send keys %v", s.client.keys)
		}
	}
}

// 平台要求跳转时再发也一样会失败，第一次就停下，不占满 5 次。
func TestRedirectedMessageIsNotRetriedPostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	s.enqueue(t, "event", s.destinations(t)[:1])
	s.client.results = []botplatform.Result{{Status: StatusFailed, Reason: i18n.M("bot.reason_redirected", i18n.Params{"status": 302}), Permanent: true}}
	for range 2 {
		if err := s.service.drain(s.ctx(), s.tenant.ID); err != nil {
			t.Fatal(err)
		}
		s.makeDue(t)
	}
	if row := s.messages(t)[0]; row.Status != StatusFailed || row.Attempts != 1 || len(s.client.sent) != 1 || row.Error != "bot.reason_redirected" {
		t.Fatalf("%+v sent=%d", row, len(s.client.sent))
	}
}

func TestConcurrentWorkersDoNotSendTwicePostgres(t *testing.T) {
	s := newScenario(t, bothConfig())
	for index := range 10 {
		s.enqueue(t, "event-"+strconv.Itoa(index), s.destinations(t))
	}
	var wait sync.WaitGroup
	for range 4 {
		wait.Go(func() {
			if err := s.service.drain(s.ctx(), s.tenant.ID); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
	if len(s.client.sent) != 20 {
		t.Fatalf("sent %d of 20", len(s.client.sent))
	}
}

func TestBindingAGroupPostgres(t *testing.T) {
	s := newScenario(t, botplatform.Config{Platform: botplatform.DingTalk, App: botplatform.AppConfig{Enabled: true, AppID: "dingkey", RobotCode: "dingkey", Secret: "s"}})
	input := ToolInput{Ref: s.ref, Config: botplatform.Config{Platform: botplatform.DingTalk, App: botplatform.AppConfig{AppID: "dingkey", RobotCode: "dingkey"}}}
	state, err := s.service.StartBind(s.ctx(), input)
	if err != nil || len(state.Code) != 6 {
		t.Fatalf("%+v %v", state, err)
	}
	var current BindState
	for range 50 {
		if current, err = s.service.Bind(s.ctx(), state.ID); err != nil {
			t.Fatal(err)
		}
		if current.Status == BindFound {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if current.Status != BindFound || current.GroupID != "cid-1" || current.Sender != "张三" || current.Code != "" {
		t.Fatalf("%+v", current)
	}
	other := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: s.tenant.ID, UserID: s.tenant.Actor + 1})
	if seen, err := s.service.Bind(other, state.ID); err != nil || seen.Status != BindExpired {
		t.Fatalf("another user can read the binding: %+v %v", seen, err)
	}
	if err = s.service.CancelBind(s.ctx(), state.ID); err != nil {
		t.Fatal(err)
	}
	if current, _ = s.service.Bind(s.ctx(), state.ID); current.Status != BindExpired {
		t.Fatalf("%+v", current)
	}
}
