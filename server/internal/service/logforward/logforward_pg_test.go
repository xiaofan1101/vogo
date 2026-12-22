package logforward

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	forward "vogo/internal/library/logforward"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

func configureDB(t *testing.T) {
	t.Helper()
	if os.Getenv(pgtest.RunDBTestsEnv) != "1" {
		t.Skip("requires isolated PostgreSQL")
	}
	restore, err := pgtest.ConfigureGoFrameDefaultFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = restore() })
}

func platformRequest() context.Context {
	ctx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: 1, Username: "admin"}), 0)
	return ctx
}

// 保存外发目标：密钥加密保存、页面只看到「已设置」；不填新密钥时沿用；日志种类等外发设置变化时版本加 1；
// 服务运行日志只有平台目标能外发。
func TestTargetSaveEncryptsTheSecretAndTracksRevisionsPostgres(t *testing.T) {
	configureDB(t)
	tenant := pgtest.NewTenant(t)
	ctx := platformRequest()
	name := fmt.Sprintf("目标%d", snowflake.GenID())
	input := model.LogForwardTargetCreateInput{Name: name, Kind: "http", LogTypes: []string{"operation"}, TenantScope: ScopeInclude,
		ScopeTenantIds: []string{tenant}, IncludeBodies: true, Settings: forward.Settings{URL: "http://127.0.0.1:9/ingest", HeaderName: "X-Token"}, Secret: "s3cret-value"}
	id, err := New().Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE id=$1", id)
	})
	row, err := g.DB().GetOne(ctx, "SELECT secret_ciphertext, revision FROM shared.log_forward_target WHERE id=$1", id)
	if err != nil {
		t.Fatal(err)
	}
	cipher := row["secret_ciphertext"].String()
	if cipher == "" || strings.Contains(cipher, "s3cret-value") || row["revision"].Int() != 1 {
		t.Fatalf("stored target = %v, want an encrypted secret and revision 1", row.Map())
	}
	list, err := New().List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range list {
		if item.Id == id {
			found = item.SecretSet && item.Settings.HeaderName == "X-Token"
		}
	}
	if !found {
		t.Fatal("the list must show the target with its secret marked as set")
	}

	input.Secret, input.KeepSecret = "", true
	input.LogTypes = []string{"operation", "admin_login"}
	if _, err := New().Update(ctx, model.LogForwardTargetUpdateInput{Id: id, LogForwardTargetCreateInput: input}); err != nil {
		t.Fatal(err)
	}
	row, _ = g.DB().GetOne(ctx, "SELECT secret_ciphertext, revision FROM shared.log_forward_target WHERE id=$1", id)
	if row["secret_ciphertext"].String() != cipher || row["revision"].Int() != 2 {
		t.Fatalf("after editing log types = %v, want the same secret and revision 2", row.Map())
	}

	tenantCtx, _ := operlog.WithRecorder(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenant, UserID: 1}), 0)
	_, err = New().Create(tenantCtx, model.LogForwardTargetCreateInput{Name: "运行日志", Kind: "http", LogTypes: []string{"runtime"},
		Settings: forward.Settings{URL: "https://logs.example.com"}})
	if message, ok := inputerror.Message(err); !ok || message.Key != "logforward.runtime_platform_only" {
		t.Fatalf("a tenant target with runtime logs = %v, want logforward.runtime_platform_only", err)
	}
}

type sink struct {
	mu     sync.Mutex
	ids    []string
	failed bool
}

func (s *sink) handler(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	body, _ := io.ReadAll(r.Body)
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	for scanner.Scan() {
		var event map[string]any
		if json.Unmarshal(scanner.Bytes(), &event) == nil {
			s.ids = append(s.ids, fmt.Sprint(event["id"]))
		}
	}
}

func (s *sink) received() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.ids...)
}

// 推送程序只发生效时间之后、已经有结果、2 秒前写入的日志；发成功才推进进度，同一条只发一次；目标出错时进度不动、开始退避。
func TestForwarderSendsEachFinishedLogOncePostgres(t *testing.T) {
	configureDB(t)
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.sys_log WHERE tenant_id=$1", tenant)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.log_forward_cursor WHERE tenant_id=$1", tenant)
	})
	receiver := &sink{}
	server := httptest.NewServer(http.HandlerFunc(receiver.handler))
	t.Cleanup(server.Close)

	now := time.Now()
	target := entity.LogForwardTarget{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, Name: "sink", Kind: "http", Enabled: true,
		LogTypes: gjson.New([]string{"operation"}), TenantScope: ScopeInclude, ScopeTenantIds: gjson.New([]string{tenant}),
		Settings: gjson.New(forward.Settings{URL: server.URL}), Revision: 1, EffectiveFrom: gtime.New(now.Add(-time.Minute)), UpdatedAt: gtime.New(now)}
	insert := func(finishedAgo time.Duration, finished bool) int64 {
		id := snowflake.GenID()
		var finishedAt any
		if finished {
			finishedAt = now.Add(-finishedAgo)
		}
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.sys_log (id,tenant_id,title,method,url,status,finished_at,created_at)
			VALUES ($1,$2,'operlog.title','POST','/api/v1/admin/role/edit',1,$3,$4)`, id, tenant, finishedAt, now.Add(-finishedAgo)); err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := insert(2*time.Minute, true)
	first, second := insert(20*time.Second, true), insert(10*time.Second, true)
	pending := insert(10*time.Second, false)
	_ = before
	_ = pending

	f := &forwarder{active: map[activeKey]time.Time{}, backoff: map[int64]backoffState{}, senders: map[int64]cachedSender{}, notified: map[string]bool{}, targets: []entity.LogForwardTarget{target}}
	key := activeKey{tenant, forward.Operation}
	backlog := func() int {
		var count int
		err := tenancy.WithNewTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			after, err := loadPosition(ctx, tx, target, key)
			if err != nil {
				return err
			}
			count, err = countBacklog(ctx, tx, forward.Operation, tenant, after, backlogLimit)
			return err
		})
		if err != nil {
			t.Fatalf("count backlog: %v", err)
		}
		return count
	}
	if got := backlog(); got != 2 {
		t.Fatalf("backlog before the first pass is %d, want the two finished logs", got)
	}
	if sent := f.forwardKey(ctx, key, tenancy.MaintenanceTenants{}); sent != 2 {
		t.Fatalf("first pass sent %d, want the two finished logs after the effective time", sent)
	}
	want := []string{fmt.Sprintf("operation:%s:%d", tenant, first), fmt.Sprintf("operation:%s:%d", tenant, second)}
	if got := receiver.received(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("received %v, want %v in order", got, want)
	}
	if sent := f.forwardKey(ctx, key, tenancy.MaintenanceTenants{}); sent != 0 {
		t.Fatalf("second pass sent %d, want nothing new", sent)
	}

	third := insert(5*time.Second, true)
	receiver.mu.Lock()
	receiver.failed = true
	receiver.mu.Unlock()
	if sent := f.forwardKey(ctx, key, tenancy.MaintenanceTenants{}); sent != 0 || !f.backingOff(target.Id) {
		t.Fatalf("a failing target sent %d, backing off %v", sent, f.backingOff(target.Id))
	}
	if got := backlog(); got != 1 {
		t.Fatalf("backlog while the target fails is %d, want the unsent log", got)
	}
	receiver.mu.Lock()
	receiver.failed = false
	receiver.mu.Unlock()
	f.backoff = map[int64]backoffState{}
	if sent := f.forwardKey(ctx, key, tenancy.MaintenanceTenants{}); sent != 1 {
		t.Fatalf("after recovery sent %d, want the log that failed before", sent)
	}
	if got := receiver.received(); got[len(got)-1] != fmt.Sprintf("operation:%s:%d", tenant, third) {
		t.Fatalf("received %v, want the third log last", got)
	}
}

// 从某个时间重新发送：只把所选日志种类的进度退回到该时间；进度本来就更早（还有没发出的）时不动，
// 不跳过积压；没选的种类和目标的开始外发时间都不变。
func TestResendRewindsOnlyTheChosenTypesPostgres(t *testing.T) {
	configureDB(t)
	tenant := pgtest.NewTenant(t)
	ctx := platformRequest()
	id, err := New().Create(ctx, model.LogForwardTargetCreateInput{Name: fmt.Sprintf("重发%d", snowflake.GenID()), Kind: "http", Enabled: true,
		LogTypes: []string{"operation", "admin_login"}, TenantScope: ScopeInclude, ScopeTenantIds: []string{tenant},
		Settings: forward.Settings{URL: "http://127.0.0.1:9/ingest"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE id=$1", id)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_cursor WHERE target_id=$1", id)
	})
	effective := func() time.Time {
		row, err := g.DB().GetOne(ctx, "SELECT effective_from FROM shared.log_forward_target WHERE id=$1", id)
		if err != nil {
			t.Fatal(err)
		}
		return row["effective_from"].Time()
	}
	cursor := func(logType string) time.Time {
		row, err := g.DB().GetOne(ctx, "SELECT last_time FROM shared.log_forward_cursor WHERE target_id=$1 AND tenant_id=$2 AND log_type=$3", id, tenant, logType)
		if err != nil {
			t.Fatal(err)
		}
		return row["last_time"].Time()
	}
	startedAt := effective()
	sentUpTo := time.Now().Add(-10 * time.Second).Truncate(time.Millisecond)
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.log_forward_cursor (target_id,tenant_id,log_type,last_time,last_id) VALUES ($1,$2,'operation',$3,42)`,
		id, tenant, sentUpTo); err != nil {
		t.Fatal(err)
	}

	from := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := New().Resend(ctx, model.LogForwardResendInput{Id: id, From: from.Format(time.RFC3339), LogTypes: []string{"operation"}}); err != nil {
		t.Fatal(err)
	}
	if got := cursor("operation"); !got.Equal(from) {
		t.Fatalf("operation progress after the resend = %v, want %v", got, from)
	}
	if got := cursor("admin_login"); !got.IsZero() {
		t.Fatalf("admin_login was not chosen but its progress became %v", got)
	}
	if got := effective(); !got.Equal(startedAt) {
		t.Fatalf("the target's start time changed from %v to %v", startedAt, got)
	}

	// 进度已经比所选时间早：保持不动，免得跳过中间还没发出的日志。
	later := time.Now().Add(-30 * time.Minute).Truncate(time.Second)
	if err := New().Resend(ctx, model.LogForwardResendInput{Id: id, From: later.Format(time.RFC3339)}); err != nil {
		t.Fatal(err)
	}
	if got := cursor("operation"); !got.Equal(from) {
		t.Fatalf("a later resend moved the operation progress to %v, want it kept at %v", got, from)
	}
	if got := cursor("admin_login"); got.IsZero() || got.After(startedAt) {
		t.Fatalf("admin_login progress after resending all types = %v, want no later than the start time %v", got, startedAt)
	}
}

// insertTenantAdmin 给已提交的测试租户建一个内置的租户管理员角色和一个启用的管理员账号，返回账号编号；数据随租户分区删除。
func insertTenantAdmin(t *testing.T, tenant string) int64 {
	t.Helper()
	ctx := context.Background()
	role, user := snowflake.GenID(), snowflake.GenID()
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO shared.admin_role (id, tenant_id, name, code, data_scope, status, is_builtin) VALUES ($1, $2, '租户管理员', $3, 1, 1, true)", []any{role, tenant, consts.RoleCodeTenantAdmin}},
		{"INSERT INTO shared.admin_user (id, tenant_id, username, password, real_name, status) VALUES ($1, $2, $3, 'unusable-test-hash', '外发通知', 1)", []any{user, tenant, fmt.Sprintf("forward_admin_%d", user)}},
		{"INSERT INTO shared.admin_user_role (id, tenant_id, user_id, role_id) VALUES ($1, $2, $3, $4)", []any{snowflake.GenID(), tenant, user, role}},
	} {
		if _, err := g.DB().Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	return user
}

// 启用中的平台外发目标停用或删除时，只通知已经在外发（有发送进度）的租户的管理员，没开始外发的租户不打扰；停用后设置
// 版本加 1，重复停用不变；重新启用时版本再加 1，清掉发送进度从现在开始发，不补发停用期间的日志。删除时同样通知并清掉进度。
// 防的是租户的日志悄悄停止外发却没人知道，或者重新启用后把停用期间的日志一股脑补发出去。
func TestDisablingAPlatformTargetNotifiesForwardingTenantsPostgres(t *testing.T) {
	configureDB(t)
	forwarding, idle := pgtest.NewTenant(t), pgtest.NewTenant(t)
	admins := map[string]int64{forwarding: insertTenantAdmin(t, forwarding), idle: insertTenantAdmin(t, idle)}
	ctx := platformRequest()
	id, err := New().Create(ctx, model.LogForwardTargetCreateInput{Name: fmt.Sprintf("停用通知%d", snowflake.GenID()), Kind: "http", Enabled: true,
		LogTypes: []string{"operation"}, TenantScope: ScopeInclude, ScopeTenantIds: []string{forwarding, idle},
		Settings: forward.Settings{URL: "http://127.0.0.1:9/ingest"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE id=$1", id)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_cursor WHERE target_id=$1", id)
	})
	insertCursor := func() {
		t.Helper()
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.log_forward_cursor (target_id,tenant_id,log_type,last_time,last_id) VALUES ($1,$2,'operation',NOW(),42)`, id, forwarding); err != nil {
			t.Fatal(err)
		}
	}
	state := func() (enabled bool, revision, cursors int) {
		t.Helper()
		row, err := g.DB().GetOne(ctx, `SELECT t.enabled, t.revision, (SELECT COUNT(*) FROM shared.log_forward_cursor c WHERE c.target_id = t.id) AS cursors
			FROM shared.log_forward_target t WHERE t.id=$1`, id)
		if err != nil {
			t.Fatal(err)
		}
		return row["enabled"].Bool(), row["revision"].Int(), row["cursors"].Int()
	}
	notified := func(event string) map[string]bool {
		t.Helper()
		result := map[string]bool{}
		for tenant, admin := range admins {
			count, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.admin_notice WHERE tenant_id=$1 AND source_kind='system' AND source_key LIKE $2",
				tenant, fmt.Sprintf("%s%d:%%:%s:%d", noticeKeyPrefix, id, event, admin))
			if err != nil {
				t.Fatal(err)
			}
			result[tenant] = count.Int() > 0
		}
		return result
	}

	insertCursor()
	_, revision, _ := state()
	for range 2 {
		if err := New().BatchSetEnabled(ctx, []int64{id}, false); err != nil {
			t.Fatal(err)
		}
	}
	if enabled, got, _ := state(); enabled || got != revision+1 {
		t.Fatalf("after disabling twice enabled=%v revision=%d, want disabled at revision %d", enabled, got, revision+1)
	}
	if got := notified("disabled"); !got[forwarding] || got[idle] {
		t.Fatalf("disable notices = %v, want only the forwarding tenant %s", got, forwarding)
	}

	if err := New().BatchSetEnabled(ctx, []int64{id}, true); err != nil {
		t.Fatal(err)
	}
	if enabled, got, cursors := state(); !enabled || got != revision+2 || cursors != 0 {
		t.Fatalf("after enabling again enabled=%v revision=%d cursors=%d, want enabled at revision %d without old progress", enabled, got, cursors, revision+2)
	}

	insertCursor()
	if err := New().Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	if got := notified("deleted"); !got[forwarding] || got[idle] {
		t.Fatalf("delete notices = %v, want only the forwarding tenant %s", got, forwarding)
	}
	cursors, err := g.DB().GetValue(ctx, "SELECT COUNT(*) FROM shared.log_forward_cursor WHERE target_id=$1", id)
	if err != nil || cursors.Int() != 0 {
		t.Fatalf("deleting the target left %d cursors (err=%v)", cursors.Int(), err)
	}
}
