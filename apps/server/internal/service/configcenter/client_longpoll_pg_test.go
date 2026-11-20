package configcenter

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/bizctx"
	"vogo/internal/dao"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemservice "vogo/internal/service/system"
	"vogo/internal/tenancy"
	"vogo/internal/testutil/pgtest"
	"vogo/utility"
)

// clientSubscriptionFixture 是一套已提交的订阅夹具：长轮询在自己的租户事务里查库，变更观察者用独立连接扫描，
// 都看不到测试事务里未提交的数据。
type clientSubscriptionFixture struct {
	ctx         context.Context
	tenantID    string
	appID       int64
	environment int64
	cluster     int64
	namespace   int64
	tokenID     int64
	latest      int64
	identity    model.ConfigCenterClientIdentity
}

// clientSubscriptionTables 按清理顺序列出夹具写入的表，结束时按租户硬删除。
var clientSubscriptionTables = []string{
	"config_release_message", "config_namespace", "config_cluster", "config_environment", "config_app",
	"open_api_token", "open_api_registration", "open_api_group", "admin_role",
}

func newClientSubscriptionFixture(t *testing.T) clientSubscriptionFixture {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := restore(); err != nil {
			t.Error(err)
		}
	})
	fx := clientSubscriptionFixture{
		tenantID: "cfg_poll_" + strconv.FormatInt(utility.GenID(), 10),
		appID:    utility.GenID(), environment: utility.GenID(), cluster: utility.GenID(), namespace: utility.GenID(),
		tokenID: utility.GenID(), latest: utility.GenID(),
	}
	fx.ctx = bizctx.WithValues(context.Background(), bizctx.Values{TenantID: fx.tenantID})
	if _, err := g.DB().Exec(fx.ctx, `INSERT INTO public.tenant (id, name) VALUES ($1, $2)`, fx.tenantID, "config long poll regression"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanupErr := tenancy.Service().WithTenantContext(context.Background(), fx.tenantID, func(ctx context.Context, tx gdb.TX) error {
			for _, table := range clientSubscriptionTables {
				if _, err := tx.Model(table).Ctx(ctx).Unscoped().Where("tenant_id", fx.tenantID).Delete(); err != nil {
					return err
				}
			}
			return nil
		})
		if cleanupErr != nil {
			t.Error(cleanupErr)
		}
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM public.tenant WHERE id=$1", fx.tenantID); err != nil {
			t.Error(err)
		}
	})
	role, group, registration := utility.GenID(), utility.GenID(), utility.GenID()
	key := "poll-" + strconv.FormatInt(fx.tokenID, 10)
	rows := []clientFixtureRow{
		{dao.ConfigApp.Table(), do.ConfigApp{Id: fx.appID, TenantId: fx.tenantID, AppId: "poll-test", Name: "poll test", Status: 1}},
		{dao.ConfigEnvironment.Table(), do.ConfigEnvironment{Id: fx.environment, TenantId: fx.tenantID, AppId: fx.appID, Code: "DEV", Name: "dev", Status: 1}},
		{dao.ConfigCluster.Table(), do.ConfigCluster{Id: fx.cluster, TenantId: fx.tenantID, EnvironmentId: fx.environment, Code: "default", Name: "default", Status: 1}},
		{dao.ConfigNamespace.Table(), do.ConfigNamespace{Id: fx.namespace, TenantId: fx.tenantID, AppId: fx.appID, ClusterId: fx.cluster, Name: "application", Format: "properties", Status: 1}},
		fx.releaseMessage(fx.latest),
		{dao.AdminRole.Table(), do.AdminRole{Id: role, TenantId: fx.tenantID, Name: "poll test", Code: key, Status: 1, ApiPermissions: gjson.New([]string{systemservice.OpenAPIConfigSubscribe})}},
		{dao.OpenApiGroup.Table(), do.OpenApiGroup{Id: group, TenantId: fx.tenantID, Code: key, Name: "poll test", Status: 1}},
		{dao.OpenApiRegistration.Table(), do.OpenApiRegistration{Id: registration, TenantId: fx.tenantID, Code: systemservice.OpenAPIConfigSubscribe, Name: "Subscribe", GroupId: group, Status: 1, AuthMode: "token", PublicKey: key}},
		{dao.OpenApiToken.Table(), do.OpenApiToken{Id: fx.tokenID, TenantId: fx.tenantID, TokenKey: key, Name: "poll test", SecretHash: "unusable-test-hash", RoleId: role, Status: 1,
			ConfigAppId: fx.appID, ConfigEnvironmentId: fx.environment, NamespaceScopes: gjson.New([]string{"application"})}},
	}
	if err := tenancy.Service().WithTenantContext(fx.ctx, fx.tenantID, func(ctx context.Context, tx gdb.TX) error {
		return insertClientFixtures(ctx, tx, rows)
	}); err != nil {
		t.Fatal(err)
	}
	fx.identity = model.ConfigCenterClientIdentity{
		TenantId: fx.tenantID, AppId: fx.appID, AppCode: "poll-test", EnvironmentId: fx.environment, KeyId: key, Scopes: []string{"application"},
		ManagedAccess: &model.OpenAPIAccess{TenantId: fx.tenantID, TokenId: fx.tokenID, Key: key, Code: systemservice.OpenAPIConfigSubscribe},
	}
	return fx
}

func (fx clientSubscriptionFixture) releaseMessage(id int64) clientFixtureRow {
	return clientFixtureRow{dao.ConfigReleaseMessage.Table(), do.ConfigReleaseMessage{
		Id: id, TenantId: fx.tenantID, AppId: fx.appID, EnvironmentId: fx.environment, ClusterId: fx.cluster,
		NamespaceId: fx.namespace, NamespaceName: "application", ReleaseId: utility.GenID(),
	}}
}

// update 在独立的已提交事务里改数据，模拟另一个后端进程或后台操作。
func (fx clientSubscriptionFixture) update(t *testing.T, write func(ctx context.Context, tx gdb.TX) error) {
	t.Helper()
	if err := tenancy.Service().WithTenantContext(fx.ctx, fx.tenantID, write); err != nil {
		t.Error(err)
	}
}

func (fx clientSubscriptionFixture) subscriptions(notificationID int64) []model.ConfigCenterClientNotification {
	return []model.ConfigCenterClientNotification{{NamespaceName: "application", NotificationId: notificationID}}
}

// 空闲长轮询不能按固定间隔反复开租户事务查库：等待期间的查询数不能随等待时长增长，
// 否则持有订阅地址或 Token 的人挂上大量长连接就能打满数据库。
func TestClientNotificationsIdleWaitDoesNotPollDatabasePostgres(t *testing.T) {
	fx := newClientSubscriptionFixture(t)
	// 先跑一次立即返回的请求，预热表结构缓存，同时得到一次完整检查的语句数。
	if _, _, err := ConfigCenter().ClientNotifications(fx.ctx, fx.identity, "poll-test", "", "", fx.subscriptions(-1)); err != nil {
		t.Fatal(err)
	}
	var changed []model.ConfigCenterClientNotification
	immediate, err := gdb.CatchSQL(fx.ctx, func(ctx context.Context) error {
		var pollErr error
		changed, _, pollErr = ConfigCenter().ClientNotifications(ctx, fx.identity, "poll-test", "", "", fx.subscriptions(-1))
		return pollErr
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0].NotificationId != fx.latest {
		t.Fatalf("stale subscription must return the latest notification immediately, got %+v", changed)
	}

	const idleWait = 3 * time.Second
	idle, err := gdb.CatchSQL(fx.ctx, func(ctx context.Context) error {
		waitCtx, cancel := context.WithTimeout(ctx, idleWait)
		defer cancel()
		_, _, pollErr := ConfigCenter().ClientNotifications(waitCtx, fx.identity, "poll-test", "", "", fx.subscriptions(fx.latest))
		return pollErr
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("idle long poll should wait until the caller deadline, got %v", err)
	}
	if len(immediate) == 0 {
		t.Fatal("no SQL statement was captured")
	}
	if len(idle) > len(immediate)+2 {
		t.Fatalf("idle long poll ran %d statements in %s, a single check runs %d:\n%s", len(idle), idleWait, len(immediate), strings.Join(idle, "\n"))
	}
}

// useClientLongPollHub 换上测试用的登记表，结束时恢复。
func useClientLongPollHub(t *testing.T, hub *clientLongPollHub) {
	t.Helper()
	previous := clientLongPolls
	clientLongPolls = hub
	t.Cleanup(func() { clientLongPolls = previous })
}

// waitForWaitingClientLongPolls 等到租户里有 want 条长轮询占用名额，且变更观察者已经启动。
func waitForWaitingClientLongPolls(hub *clientLongPollHub, tenantID string, want int) bool {
	return waitForCondition(5*time.Second, func() bool {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		tenant := hub.tenants[tenantID]
		return tenant != nil && tenant.active == want && tenant.watch != nil
	})
}

func clientLongPollHubIsEmpty(hub *clientLongPollHub) bool {
	return waitForCondition(5*time.Second, func() bool {
		total, tenants, credentials := clientLongPollCounts(hub)
		return total == 0 && tenants == 0 && credentials == 0
	})
}

type clientPollResult struct {
	changed   []model.ConfigCenterClientNotification
	hasChange bool
	err       error
}

func startClientPoll(ctx context.Context, fx clientSubscriptionFixture, notifications []model.ConfigCenterClientNotification) <-chan clientPollResult {
	result := make(chan clientPollResult, 1)
	go func() {
		changed, hasChange, err := ConfigCenter().ClientNotifications(ctx, fx.identity, "poll-test", "", "", notifications)
		result <- clientPollResult{changed, hasChange, err}
	}()
	return result
}

// 另一个后端进程写入的发布通知也要唤醒本进程的长轮询；同租户的等待者共用一个观察者，查询次数不随等待者数量增长。
func TestClientNotificationsWakeAllWaitersOnReleaseFromAnotherProcessPostgres(t *testing.T) {
	fx := newClientSubscriptionFixture(t)
	const scanInterval = 50 * time.Millisecond
	var scans atomic.Int32
	scan := func(ctx context.Context, tenantID string) (map[int64]int64, error) {
		scans.Add(1)
		return scanTenantLatestReleaseMessages(ctx, tenantID)
	}
	hub := newClientLongPollHub(clientLongPollLimits{credential: clientLongPollCredentialLimit, tenant: clientLongPollTenantLimit, process: clientLongPollProcessLimit},
		scanInterval, clientPermissionRecheckInterval, scan, refreshClientSubscriptionAccess)
	useClientLongPollHub(t, hub)

	const waiters = 8
	ctx, cancel := context.WithTimeout(fx.ctx, 10*time.Second)
	defer cancel()
	results := make([]<-chan clientPollResult, 0, waiters)
	for range waiters {
		results = append(results, startClientPoll(ctx, fx, fx.subscriptions(fx.latest)))
	}
	if !waitForWaitingClientLongPolls(hub, fx.tenantID, waiters) {
		t.Fatal("long polls did not start waiting")
	}
	const idle = 500 * time.Millisecond
	before := scans.Load()
	time.Sleep(idle)
	if got, limit := scans.Load()-before, int32(idle/scanInterval)+3; got > limit {
		t.Errorf("%d idle waiters caused %d release scans in %s, want at most %d", waiters, got, idle, limit)
	}

	next := utility.GenID()
	fx.update(t, func(ctx context.Context, tx gdb.TX) error {
		return insertClientFixtures(ctx, tx, []clientFixtureRow{fx.releaseMessage(next)})
	})
	for _, result := range results {
		got := <-result
		if got.err != nil || !got.hasChange || len(got.changed) != 1 || got.changed[0].NotificationId != next {
			t.Errorf("waiter result = %+v, want application=%d", got, next)
		}
	}
	if !clientLongPollHubIsEmpty(hub) {
		t.Error("long poll slots leaked after notifications were delivered")
	}
}

// 超出凭据上限的长轮询立即被拒绝；断开、到期、出错的长轮询都要归还名额。
func TestClientNotificationsRejectExcessPollsAndReturnSlotsPostgres(t *testing.T) {
	fx := newClientSubscriptionFixture(t)
	hub := newClientLongPollHub(clientLongPollLimits{credential: 2, tenant: 10, process: 10},
		50*time.Millisecond, clientPermissionRecheckInterval, scanTenantLatestReleaseMessages, refreshClientSubscriptionAccess)
	useClientLongPollHub(t, hub)

	firstCtx, cancelFirst := context.WithCancel(fx.ctx)
	defer cancelFirst()
	secondCtx, cancelSecond := context.WithCancel(fx.ctx)
	defer cancelSecond()
	first := startClientPoll(firstCtx, fx, fx.subscriptions(fx.latest))
	second := startClientPoll(secondCtx, fx, fx.subscriptions(fx.latest))
	if !waitForWaitingClientLongPolls(hub, fx.tenantID, 2) {
		t.Fatal("long polls did not start waiting")
	}

	started := time.Now()
	_, _, err := ConfigCenter().ClientNotifications(fx.ctx, fx.identity, "poll-test", "", "", fx.subscriptions(fx.latest))
	if !isTooManyLongPolls(err) {
		t.Errorf("a third long poll on the same credential must be rejected, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Errorf("rejected long poll waited %s instead of failing immediately", elapsed)
	}

	cancelFirst()
	if got := <-first; !errors.Is(got.err, context.Canceled) {
		t.Errorf("disconnected long poll returned %+v", got)
	}
	shortCtx, cancelShort := context.WithTimeout(fx.ctx, 200*time.Millisecond)
	defer cancelShort()
	if _, _, err := ConfigCenter().ClientNotifications(shortCtx, fx.identity, "poll-test", "", "", fx.subscriptions(fx.latest)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a released slot must admit a new long poll until its deadline, got %v", err)
	}
	missing := []model.ConfigCenterClientNotification{{NamespaceName: "missing", NotificationId: -1}}
	if _, _, err := ConfigCenter().ClientNotifications(fx.ctx, fx.identity, "poll-test", "", "", missing); err == nil || !strings.Contains(err.Error(), "令牌无权订阅") {
		t.Errorf("namespace outside the token scope must fail, got %v", err)
	}
	if total, _, _ := clientLongPollCounts(hub); total != 1 {
		t.Errorf("expired and failed long polls leaked slots, total=%d want 1", total)
	}

	cancelSecond()
	if got := <-second; !errors.Is(got.err, context.Canceled) {
		t.Errorf("disconnected long poll returned %+v", got)
	}
	if !clientLongPollHubIsEmpty(hub) {
		total, tenants, credentials := clientLongPollCounts(hub)
		t.Errorf("long poll slots leaked: total=%d tenants=%d credentials=%d", total, tenants, credentials)
	}
}

// 等待期间停用 Token，长轮询要在授权复核时断开并归还名额，不能一直挂到超时。
func TestClientNotificationsDropWaitersAfterTokenRevokedPostgres(t *testing.T) {
	fx := newClientSubscriptionFixture(t)
	hub := newClientLongPollHub(clientLongPollLimits{credential: 10, tenant: 10, process: 10},
		50*time.Millisecond, 100*time.Millisecond, scanTenantLatestReleaseMessages, refreshClientSubscriptionAccess)
	useClientLongPollHub(t, hub)

	const waiters = 3
	ctx, cancel := context.WithTimeout(fx.ctx, 10*time.Second)
	defer cancel()
	results := make([]<-chan clientPollResult, 0, waiters)
	for range waiters {
		results = append(results, startClientPoll(ctx, fx, fx.subscriptions(fx.latest)))
	}
	if !waitForWaitingClientLongPolls(hub, fx.tenantID, waiters) {
		t.Fatal("long polls did not start waiting")
	}
	fx.update(t, func(ctx context.Context, tx gdb.TX) error {
		_, err := dao.OpenApiToken.Ctx(ctx).TX(tx).Where(do.OpenApiToken{TenantId: fx.tenantID, Id: fx.tokenID}).Data(do.OpenApiToken{Status: 2}).Update()
		return err
	})
	for _, result := range results {
		got := <-result
		if got.err == nil || errors.Is(got.err, context.DeadlineExceeded) {
			t.Errorf("revoked token kept its long poll: %+v", got)
		}
	}
	if !clientLongPollHubIsEmpty(hub) {
		t.Error("revoked long polls leaked slots")
	}
}
