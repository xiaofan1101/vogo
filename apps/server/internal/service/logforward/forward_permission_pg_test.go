package logforward

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/inputerror"
	forward "vogo/internal/library/logforward"
	"vogo/internal/library/notification"
	"vogo/internal/library/operlog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// tenantForwardUser 在租户里建一个账号：角色持有 codes 里的按钮权限，数据范围是 dataScope（1 全部、2 本部门）。
func tenantForwardUser(t *testing.T, tenant string, codes []string, dataScope int) context.Context {
	t.Helper()
	ctx := context.Background()
	userID, roleID := snowflake.GenID(), snowflake.GenID()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := g.DB().Exec(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO shared.admin_user (id,tenant_id,username,password,real_name,status) VALUES ($1,$2,$3,'unusable-test-hash','外发权限',1)`,
		userID, tenant, fmt.Sprintf("forward_perm_%d", userID))
	exec(`INSERT INTO shared.admin_role (id,tenant_id,name,code,data_scope,status) VALUES ($1,$2,'外发权限角色',$3,$4,1)`,
		roleID, tenant, fmt.Sprintf("forward_role_%d", roleID), dataScope)
	exec(`INSERT INTO shared.admin_user_role (id,tenant_id,user_id,role_id) VALUES ($1,$2,$3,$4)`, snowflake.GenID(), tenant, userID, roleID)
	for _, code := range codes {
		// 同一租户里一个按钮权限码只能有一个按钮，已经建过的直接复用。
		existing, err := g.DB().GetValue(ctx, "SELECT id FROM shared.admin_menu WHERE tenant_id=$1 AND auth_code=$2", tenant, code)
		if err != nil {
			t.Fatal(err)
		}
		menuID := existing.Int64()
		if menuID == 0 {
			menuID = snowflake.GenID()
			exec(`INSERT INTO shared.admin_menu (id,tenant_id,pid,level,tree_path,name,title,type,auth_code,status) VALUES ($1,$2,0,1,'0/',$3,'外发权限按钮',3,$4,1)`,
				menuID, tenant, fmt.Sprintf("ForwardPermButton%d", menuID), code)
		}
		exec(`INSERT INTO shared.admin_role_menu (id,tenant_id,role_id,menu_id) VALUES ($1,$2,$3,$4)`, snowflake.GenID(), tenant, roleID, menuID)
	}
	request, _ := operlog.WithRecorder(bizctx.WithValues(ctx, bizctx.Values{TenantID: tenant, UserID: userID, Username: "forward"}), 0)
	return request
}

// 租户目标只能外发操作人自己能看的日志：只有外发管理权限、看不到操作日志的人建不了外发操作日志的目标；
// 能看但数据范围只到本部门的也不行（外发的是全租户的日志）；能看且数据范围是全部数据才能建。
func TestTenantTargetRequiresLogViewPermissionAndFullDataScopePostgres(t *testing.T) {
	configureDB(t)
	tenant := pgtest.NewTenant(t)
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE tenant_id=$1", tenant)
	})
	input := model.LogForwardTargetCreateInput{Name: fmt.Sprintf("租户目标%d", snowflake.GenID()), Kind: "http", LogTypes: []string{string(forward.Operation)},
		Settings: forward.Settings{URL: "https://203.0.113.10/ingest"}}
	errorKey := func(err error) string {
		message, _ := inputerror.Message(err)
		return message.Key
	}

	if _, err := New().Create(tenantForwardUser(t, tenant, nil, 1), input); errorKey(err) != "logforward.log_type_forbidden" {
		t.Fatalf("without the operation log view permission = %v, want logforward.log_type_forbidden", err)
	}
	if _, err := New().Create(tenantForwardUser(t, tenant, []string{"security:oper-log:list"}, 2), input); errorKey(err) != "logforward.full_data_scope_required" {
		t.Fatalf("with a department data scope = %v, want logforward.full_data_scope_required", err)
	}
	if _, err := New().Create(tenantForwardUser(t, tenant, []string{"security:oper-log:list"}, 1), input); err != nil {
		t.Fatalf("with the view permission and all data: %v", err)
	}
}

// 平台目标停用时，第一次收到站内信的租户管理员另外收到一封邮件和一条短信；再停用一次不重复发。
func TestPlatformTargetNoticeAlsoSendsEmailAndSMSPostgres(t *testing.T) {
	configureDB(t)
	tenant := pgtest.NewTenant(t)
	admin := insertTenantAdmin(t, tenant)
	if _, err := g.DB().Exec(context.Background(), "UPDATE shared.admin_user SET email='forward-admin@example.com', phone='13800138000' WHERE tenant_id=$1 AND id=$2", tenant, admin); err != nil {
		t.Fatal(err)
	}
	var (
		mu     sync.Mutex
		emails []string
		texts  []model.SmsSendInput
	)
	previousLoad, previousEmail, previousSMS := loadNoticeChannels, sendNoticeEmail, sendNoticeSMS
	loadNoticeChannels = func(context.Context) (noticeOutboundChannels, error) {
		return noticeOutboundChannels{Email: &model.NotificationChannelInput{}, SMS: &model.NotificationChannelInput{}, SMSTemplateId: 9}, nil
	}
	sendNoticeEmail = func(_ context.Context, _ notification.SMTPConfig, receiver, _, _ string) error {
		mu.Lock()
		defer mu.Unlock()
		emails = append(emails, receiver)
		return nil
	}
	sendNoticeSMS = func(_ context.Context, input *model.SmsSendInput, _ *model.NotificationChannelInput) (*model.SmsSendOutput, error) {
		mu.Lock()
		defer mu.Unlock()
		texts = append(texts, *input)
		return &model.SmsSendOutput{}, nil
	}
	t.Cleanup(func() { loadNoticeChannels, sendNoticeEmail, sendNoticeSMS = previousLoad, previousEmail, previousSMS })

	ctx := platformRequest()
	id, err := New().Create(ctx, model.LogForwardTargetCreateInput{Name: fmt.Sprintf("站外通知%d", snowflake.GenID()), Kind: "http", Enabled: true,
		LogTypes: []string{"operation"}, TenantScope: ScopeInclude, ScopeTenantIds: []string{tenant}, Settings: forward.Settings{URL: "http://127.0.0.1:9/ingest"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE id=$1", id)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_cursor WHERE target_id=$1", id)
	})
	if _, err := g.DB().Exec(ctx, `INSERT INTO shared.log_forward_cursor (target_id,tenant_id,log_type,last_time,last_id) VALUES ($1,$2,'operation',NOW(),42)`, id, tenant); err != nil {
		t.Fatal(err)
	}
	// 和接口一样在请求事务里停用：停用通知是提交后动作，它给每个租户发邮件短信时又登记一个提交后动作。
	for range 2 {
		requestCtx, runAfterCommit := tenancy.WithAfterCommitHooks(ctx)
		if err := New().BatchSetEnabled(requestCtx, []int64{id}, false); err != nil {
			t.Fatal(err)
		}
		runAfterCommit(requestCtx)
	}
	waitNoticeOutbound(t)
	mu.Lock()
	defer mu.Unlock()
	if len(emails) != 1 || emails[0] != "forward-admin@example.com" {
		t.Fatalf("emails = %v, want one to the tenant admin", emails)
	}
	if len(texts) != 1 || texts[0].Phone != "13800138000" || texts[0].TemplateId != 9 || texts[0].Variables["tenant_name"] == "" {
		t.Fatalf("sms = %+v, want one to the tenant admin with the tenant name", texts)
	}
}

// 进度只在还是读出时的位置才推进：正常推进成功；读出之后「重新发送」把进度调回去了，这一批发完不能把调回的进度冲掉。
func TestAdvanceCursorKeepsARewindDoneMeanwhilePostgres(t *testing.T) {
	configureDB(t)
	tenant := pgtest.NewTenant(t)
	target := entity.LogForwardTarget{Id: snowflake.GenID(), TenantId: tenant, EffectiveFrom: gtime.New(time.Now().Add(-time.Hour))}
	key := activeKey{tenantID: tenant, logType: forward.Operation}
	ctx := context.Background()
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_cursor WHERE target_id=$1", target.Id)
	})
	position := func() cursorPosition {
		t.Helper()
		var got cursorPosition
		if err := tenancy.WithNewTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			var err error
			got, err = loadPosition(ctx, tx, target, key)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	advance := func(from, to cursorPosition) {
		t.Helper()
		if err := tenancy.WithNewTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
			return advanceCursorTx(ctx, tx, target, key, from, to)
		}); err != nil {
			t.Fatal(err)
		}
	}
	first := cursorPosition{Time: time.Now().Add(-10 * time.Minute).Round(time.Microsecond).Add(123 * time.Microsecond), ID: 41}
	advance(position(), first)
	read := position()
	if !read.Saved || !read.Time.Equal(first.Time) || read.ID != first.ID {
		t.Fatalf("first advance stored %+v, want %+v", read, first)
	}
	second := cursorPosition{Time: first.Time.Add(time.Second), ID: 42}
	advance(read, second)
	if got := position(); !got.Time.Equal(second.Time) || got.ID != second.ID {
		t.Fatalf("advance from the stored position = %+v, want %+v", got, second)
	}
	rewound := cursorPosition{Time: first.Time.Add(-time.Hour), ID: 0}
	stale := position()
	advance(stale, rewound)
	advance(stale, cursorPosition{Time: second.Time.Add(time.Second), ID: 43})
	if got := position(); !got.Time.Equal(rewound.Time) || got.ID != rewound.ID {
		t.Fatalf("a batch read before the rewind overwrote it: %+v, want %+v", got, rewound)
	}
}

// 读取上限不越过还没提交的写事务：一个写事务开着时，上限停在它开始之前；它结束后上限回到「现在减几秒」。
func TestSettledUpperWaitsForOpenWriteTransactionsPostgres(t *testing.T) {
	configureDB(t)
	ctx := context.Background()
	upper := func() time.Time {
		t.Helper()
		var got time.Time
		if err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
			var err error
			got, err = settledUpperTx(ctx, tx)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return got
	}
	writer, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Exec("SELECT txid_current()"); err != nil {
		t.Fatal(err)
	}
	started, err := writer.GetValue("SELECT clock_timestamp()")
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(3 * settleDelay)
	if got := upper(); !got.Before(started.Time()) {
		t.Fatalf("upper %v must stay before the open write transaction started at %v", got, started.Time())
	}
	if err := writer.Rollback(); err != nil {
		t.Fatal(err)
	}
	if got := upper(); !got.After(started.Time()) {
		t.Fatalf("after the write transaction ended upper %v must move past %v", got, started.Time())
	}
}

// 平台目标要改发送进度（重新发送、重新启用、删除）时，覆盖的租户有在维护中的就拒绝并说明，不在请求里等恢复事务的锁；
// 维护解除后照常可以。
func TestPlatformCursorChangesWaitForTenantMaintenancePostgres(t *testing.T) {
	configureDB(t)
	tenant := pgtest.NewTenant(t)
	ctx := platformRequest()
	id, err := New().Create(ctx, model.LogForwardTargetCreateInput{Name: fmt.Sprintf("维护租户%d", snowflake.GenID()), Kind: "http", Enabled: true,
		LogTypes: []string{"operation"}, TenantScope: ScopeInclude, ScopeTenantIds: []string{tenant}, Settings: forward.Settings{URL: "http://127.0.0.1:9/ingest"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenant)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_target WHERE id=$1", id)
		_, _ = g.DB().Exec(context.Background(), "DELETE FROM shared.log_forward_cursor WHERE target_id=$1", id)
	})
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id, started_by_name) VALUES ($1, 'admin')`, tenant); err != nil {
		t.Fatal(err)
	}
	resend := model.LogForwardResendInput{Id: id, From: time.Now().Add(-time.Hour).Format(time.RFC3339)}
	err = New().Resend(ctx, resend)
	if message, _ := inputerror.Message(err); message.Key != "logforward.tenants_in_maintenance" {
		t.Fatalf("resending while a covered tenant is under maintenance = %v, want logforward.tenants_in_maintenance", err)
	}
	if _, err := g.DB().Exec(ctx, "DELETE FROM public.tenant_maintenance WHERE tenant_id=$1", tenant); err != nil {
		t.Fatal(err)
	}
	if err := New().Resend(ctx, resend); err != nil {
		t.Fatalf("resending after the maintenance ended: %v", err)
	}
}
