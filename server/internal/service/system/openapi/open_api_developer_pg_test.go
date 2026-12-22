package openapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/i18n"
	"vogo/internal/library/ratelimit"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	"vogo/internal/model/do"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

// enableDeveloperPortal 打开夹具租户的开发者门户。
func enableDeveloperPortal(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
	_, err := dao.SysConfig.Ctx(ctx).TX(tx).Data(do.SysConfig{Id: snowflake.GenID(), TenantId: f.tenant, GroupName: systemconfig.OpenAPIGroup,
		Name: "portal", Key: systemconfig.OpenAPIDeveloperPortalEnabledKey, Value: "true", Status: 1}).Insert()
	return err
}

// newDeveloperCaller 建一个邮箱已验证的会员，返回开发者中心的调用人。
func newDeveloperCaller(ctx context.Context, tx gdb.TX, f *managedAPIFixture) (model.OpenAPIDeveloperCaller, error) {
	member := snowflake.GenID()
	if _, err := dao.TenantMember.Ctx(ctx).TX(tx).Data(do.TenantMember{Id: member, TenantId: f.tenant, UserId: fmt.Sprintf("m%09d", member%1e9),
		Username: fmt.Sprintf("dev_%d", member), Email: "partner@example.com", EmailVerifiedAt: gtime.Now(), Status: 1, LocalLoginEnabled: false}).Insert(); err != nil {
		return model.OpenAPIDeveloperCaller{}, err
	}
	return model.OpenAPIDeveloperCaller{TenantId: f.tenant, MemberId: member, Email: "partner@example.com", EmailVerified: true}, nil
}

// captureMails 把通知邮件换成记录，测试结束后恢复。
func captureMails(t *testing.T) func() []string {
	t.Helper()
	var mu sync.Mutex
	sent := []string{}
	previous := sendMail
	sendMail = func(_ context.Context, receiver, subjectKey, _ string, _ i18n.Params) error {
		mu.Lock()
		defer mu.Unlock()
		sent = append(sent, receiver+"|"+subjectKey)
		return nil
	}
	t.Cleanup(func() { sendMail = previous })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string{}, sent...)
	}
}

// 开发者流程：门户关闭时拒绝；邮箱已验证、同意当前协议才能成为开发者；只能申请开放给开发者的接口；
// 申请通知审批人，审批后邮件通知开发者；开发者签发 Token 必须设到期时间且不超过上限；开发者之间互相看不到。
func TestDeveloperPortalFlowPostgres(t *testing.T) {
	mails := captureMails(t)
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		caller, err := newDeveloperCaller(ctx, tx, f)
		if err != nil {
			return err
		}
		if _, err := New().DeveloperProfile(ctx, caller); err == nil {
			return errors.New("the developer center answered while the portal was disabled")
		}
		if err := enableDeveloperPortal(ctx, tx, f); err != nil {
			return err
		}
		profile, err := New().DeveloperProfile(ctx, caller)
		if err != nil {
			return err
		}
		if profile.Exists || profile.CurrentAgreementVersion == "" || profile.MaxTokenDays != 3650 {
			return fmt.Errorf("unexpected new profile: %+v", profile)
		}
		save := model.OpenAPIDeveloperProfileInput{DisplayName: "Partner", Agreed: true, AgreementVersion: "outdated"}
		if err := New().SaveDeveloperProfile(ctx, caller, save); err == nil {
			return errors.New("an outdated agreement version was accepted")
		}
		unverified := caller
		unverified.EmailVerified = false
		save.AgreementVersion = profile.CurrentAgreementVersion
		if err := New().SaveDeveloperProfile(ctx, unverified, save); err == nil {
			return errors.New("a member without a verified email became a developer")
		}
		if err := New().SaveDeveloperProfile(ctx, caller, save); err != nil {
			return err
		}
		apply := model.OpenAPIDeveloperAppInput{Name: "Partner app", ApiCodes: []string{OpenAPIJobTrigger}, Reason: "trigger reconciliation"}
		setVisible := func(visible bool) error {
			_, err := dao.OpenApiRegistration.Ctx(ctx).TX(tx).Where(do.OpenApiRegistration{TenantId: f.tenant, Id: f.registration}).Data(do.OpenApiRegistration{DeveloperVisible: visible}).Update()
			return err
		}
		if err := setVisible(false); err != nil {
			return err
		}
		if _, err := New().CreateDeveloperApp(ctx, caller, apply); err == nil {
			return errors.New("a developer applied for an API that is not open to developers")
		}
		if err := setVisible(true); err != nil {
			return err
		}
		appID, err := New().CreateDeveloperApp(ctx, caller, apply)
		if err != nil {
			return err
		}
		notices, err := dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: f.tenant}).WhereLike("source_key", "open-api-review:%").Count()
		if err != nil || notices != 1 {
			return fmt.Errorf("the reviewer was not notified: count=%d err=%v", notices, err)
		}
		// 别的开发者看不到这个应用。
		other, err := newDeveloperCaller(ctx, tx, f)
		if err != nil {
			return err
		}
		if err := New().SaveDeveloperProfile(ctx, other, model.OpenAPIDeveloperProfileInput{DisplayName: "Other", Agreed: true, AgreementVersion: profile.CurrentAgreementVersion}); err != nil {
			return err
		}
		// 审批人按开发者名称筛应用时用的选项，搜索不区分大小写。
		options, err := New().Options(ctx, "developer", "partner")
		if err != nil || len(options) != 1 || options[0].Name != "Partner" {
			return fmt.Errorf("developer options = %+v (err=%v), want only Partner", options, err)
		}
		if _, err := New().DeveloperApp(ctx, other, appID); err == nil {
			return errors.New("a developer read another developer's app")
		}
		if err := New().DeleteDeveloperApp(ctx, other, appID); err == nil {
			return errors.New("a developer deleted another developer's app")
		}
		// 审批结果邮件在请求事务提交后才发。
		reviewCtx, committed := tenancy.WithAfterCommitHooks(ctx)
		if err := New().ReviewApp(reviewCtx, model.OpenAPIAppReviewInput{Id: appID, Approve: true, OpenAPIAppGrant: model.OpenAPIAppGrant{ApiCodes: []string{OpenAPIJobTrigger}, OpenAPIScope: f.scope}}); err != nil {
			return err
		}
		if got := mails(); len(got) != 0 {
			return fmt.Errorf("mails sent before the review committed: %v", got)
		}
		committed(reviewCtx)
		if err := waitForMails(mails, 1); err != nil {
			return err
		}
		future := time.Now().Add(24 * time.Hour).Format(time.RFC3339)
		if _, _, err := New().CreateDeveloperToken(ctx, caller, model.OpenAPITokenCreateInput{AppId: appID, Name: "Forever"}); err == nil {
			return errors.New("a developer token without expiry was issued")
		}
		tooLong := time.Now().AddDate(11, 0, 0).Format(time.RFC3339)
		if _, _, err := New().CreateDeveloperToken(ctx, caller, model.OpenAPITokenCreateInput{AppId: appID, Name: "Too long", ExpiresAt: tooLong}); err == nil {
			return errors.New("a developer token beyond the maximum lifetime was issued")
		}
		tokenID, plain, err := New().CreateDeveloperToken(ctx, caller, model.OpenAPITokenCreateInput{AppId: appID, Name: "Partner", ExpiresAt: future})
		if err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, plain, ""); err != nil {
			return fmt.Errorf("the developer's token was rejected: %w", err)
		}
		if _, err := New().RotateDeveloperToken(ctx, other, model.OpenAPITokenRotateInput{Id: tokenID, Grace: "none", ExpiresAt: future}); err == nil {
			return errors.New("a developer rotated another developer's token")
		}
		if _, err := New().RotateDeveloperToken(ctx, caller, model.OpenAPITokenRotateInput{Id: tokenID, Grace: "30d", ExpiresAt: future}); err != nil {
			return err
		}
		if err := New().RequestDeveloperAppAPIs(ctx, caller, model.OpenAPIDeveloperRequestInput{Id: appID, ApiCodes: []string{OpenAPIJobTrigger}}); err == nil {
			return errors.New("a request without a new API was accepted")
		}
		apps, err := New().DeveloperApps(ctx, caller)
		if err != nil || len(apps) != 1 || apps[0].ActiveTokens != 2 {
			return fmt.Errorf("developer apps = %+v (err=%v), want one app with two active tokens", apps, err)
		}
		if got := mails(); got[0] != "partner@example.com|openapi.mail_approved_subject" {
			return fmt.Errorf("approval mail = %v", got)
		}
		return nil
	})
}

// 待审批期间再申请别的接口，前一次申请的要留着；同一份申请重复提交不改内容，也不再给审批人发站内信。
func TestDeveloperRequestsAccumulateUntilReviewedPostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		if err := enableDeveloperPortal(ctx, tx, f); err != nil {
			return err
		}
		member, _, app, err := insertDeveloperAppTx(ctx, tx, f, []string{"earlier.request"})
		if err != nil {
			return err
		}
		caller := model.OpenAPIDeveloperCaller{TenantId: f.tenant, MemberId: member, EmailVerified: true}
		request := model.OpenAPIDeveloperRequestInput{Id: app, ApiCodes: []string{OpenAPIJobTrigger}, Reason: "also trigger"}
		if err := New().RequestDeveloperAppAPIs(ctx, caller, request); err != nil {
			return err
		}
		if err := New().RequestDeveloperAppAPIs(ctx, caller, request); err == nil || !strings.Contains(err.Error(), "没有要申请的新接口") {
			return fmt.Errorf("repeating a pending request must be rejected, got %v", err)
		}
		pending, err := dao.OpenApiApp.Ctx(ctx).TX(tx).Where(do.OpenApiApp{TenantId: f.tenant, Id: app}).Value("pending_api_codes")
		if err != nil {
			return err
		}
		if got := pending.Strings(); !slices.Equal(got, []string{"earlier.request", OpenAPIJobTrigger}) {
			return fmt.Errorf("pending APIs = %v, want the earlier request kept", got)
		}
		if got, err := reviewNoticeCount(ctx, tx, f); err != nil || got != 1 {
			return fmt.Errorf("review notices = %d (err=%v), want one for the only new request", got, err)
		}
		return nil
	})
}

// waitForMails 等后台发信的协程把邮件交给 sendMail。
func waitForMails(mails func() []string, want int) error {
	deadline := time.Now().Add(2 * time.Second)
	for len(mails()) < want {
		if time.Now().After(deadline) {
			return fmt.Errorf("want %d mails, got %v", want, mails())
		}
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

// 调用日志写入器：按批写入、计入用量；缓冲满时丢弃并计数。
func TestCallLogWriterRecordsLogsAndUsagePostgres(t *testing.T) {
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
			return err
		}
		before, err := dao.OpenApiCallLog.Ctx(ctx).TX(tx).Where(do.OpenApiCallLog{TenantId: f.tenant}).Count()
		if err != nil {
			return err
		}
		now := time.Now()
		records := []CallRecord{
			{TenantId: f.tenant, AppId: f.client, ApiCode: OpenAPIJobTrigger, Result: CallResultOK, HTTPStatus: 200, DurationMs: 10, At: now, TraceId: "trace-ok"},
			{TenantId: f.tenant, AppId: f.client, ApiCode: OpenAPIJobTrigger, Result: CallResultDenied, Reason: string(ReasonIPNotAllowed), HTTPStatus: 403, DurationMs: 2, At: now},
		}
		if err := writeTenantCallsTx(ctx, tx, f.tenant, records); err != nil {
			return err
		}
		after, err := dao.OpenApiCallLog.Ctx(ctx).TX(tx).Where(do.OpenApiCallLog{TenantId: f.tenant}).Count()
		if err != nil || after-before != 2 {
			return fmt.Errorf("want 2 new call logs, got %d (err=%v)", after-before, err)
		}
		logs, err := callLogs(ctx, f.tenant, model.OpenAPICallLogListInput{Page: 1, PageSize: 20, Reason: string(ReasonIPNotAllowed)})
		if err != nil || len(logs.Items) != 1 || logs.Items[0].AppName != "Test app" {
			return fmt.Errorf("call log filter by reason = %+v (err=%v)", logs, err)
		}
		day := now.UTC().Format(time.DateOnly)
		usageRows, err := usage(ctx, f.tenant, f.client, nil, day, day)
		if err != nil {
			return err
		}
		totals := map[string]int64{}
		for _, row := range usageRows {
			totals[row.ApiCode] += row.Total
		}
		if totals[OpenAPIJobTrigger] != 2 {
			return fmt.Errorf("usage totals = %v", totals)
		}
		// 同一天再写一批，用量累加。
		if err := writeTenantCallsTx(ctx, tx, f.tenant, records[:1]); err != nil {
			return err
		}
		usageRows, err = usage(ctx, f.tenant, f.client, nil, day, day)
		if err != nil {
			return err
		}
		for _, row := range usageRows {
			if row.ApiCode == OpenAPIJobTrigger && (row.Total != 3 || row.Ok != 2 || row.Denied != 1) {
				return fmt.Errorf("usage was not accumulated: %+v", row)
			}
		}
		return nil
	})
	writer := newCallLogWriter(1, writeCallBatch)
	if !writer.Record(CallRecord{TenantId: "t", ApiCode: OpenAPIJobTrigger}) || writer.Record(CallRecord{TenantId: "t", ApiCode: OpenAPIJobTrigger}) || writer.dropped.Load() != 1 {
		t.Fatal("a full buffer must drop new records and count them")
	}
	if writer.Record(CallRecord{ApiCode: OpenAPIJobTrigger}) {
		t.Fatal("a call without a tenant must not be recorded")
	}
}

// 按应用的每分钟额度和每日配额：超出返回 429 和对应原因，被拒的请求不计数。
func TestAppLimitsRejectBeyondTheMinuteRateAndDailyQuotaPostgres(t *testing.T) {
	previous := appLimiter
	appLimiter = ratelimit.NewLimiter(func() (ratelimit.Store, error) { return nil, errors.New("use local counters") })
	t.Cleanup(func() { appLimiter = previous })
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.createClient(ctx); err != nil {
			return err
		}
		if err := updateApp(ctx, tx, f, do.OpenApiApp{RateLimitPerMinute: 1}); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); expectReason(err, ReasonRateLimited) != nil {
			return fmt.Errorf("minute rate: %w", expectReason(err, ReasonRateLimited))
		}
		if err := updateApp(ctx, tx, f, do.OpenApiApp{RateLimitPerMinute: AppRateLimitMax, DailyQuota: 2}); err != nil {
			return err
		}
		// 每分钟额度换成上限后放行；每日配额 2：前面放行过 1 次，再放行 1 次后用完。
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); err != nil {
			return err
		}
		if _, err := AuthorizeManagedOpenAPI(ctx, OpenAPIJobTrigger, f.plain, ""); expectReason(err, ReasonQuotaExceeded) != nil {
			return fmt.Errorf("daily quota: %w", expectReason(err, ReasonQuotaExceeded))
		}
		return nil
	})
}

// 到期提醒：30 天内到期的 Token 发一封，同一档不重发；进入 7 天内再发一封。
func TestExpiringTokenRemindersPostgres(t *testing.T) {
	mails := captureMails(t)
	withManagedAPIFixture(t, func(ctx context.Context, tx gdb.TX, f *managedAPIFixture) error {
		if err := f.register(ctx); err != nil {
			return err
		}
		var err error
		if f.client, err = New().CreateApp(ctx, model.OpenAPIAppCreateInput{Name: "Reminder app", ContactEmail: "ops@example.com", OpenAPIAppGrant: f.grant()}); err != nil {
			return err
		}
		soon := time.Now().Add(20 * 24 * time.Hour).Format(time.RFC3339)
		if f.token, _, err = New().CreateAppToken(ctx, model.OpenAPITokenCreateInput{AppId: f.client, Name: "Soon", ExpiresAt: soon}); err != nil {
			return err
		}
		due, err := expiringTokensTx(ctx, tx, f.tenant, time.Now())
		if err != nil || len(due) != 1 || due[0].threshold != expiryRemind30 || due[0].receiver != "ops@example.com" {
			return fmt.Errorf("30-day reminder = %+v (err=%v)", due, err)
		}
		// 发出 30 天这一档的提醒并记下，同一档不重发。
		if err := notifyTenantExpiringTokens(ctx, f.tenant); err != nil {
			return err
		}
		if got := mails(); len(got) != 1 || got[0] != "ops@example.com|openapi.mail_expiry_subject" {
			return fmt.Errorf("expiry mails = %v", got)
		}
		if due, err = expiringTokensTx(ctx, tx, f.tenant, time.Now()); err != nil || len(due) != 0 {
			return fmt.Errorf("the 30-day reminder repeated: %+v (err=%v)", due, err)
		}
		due, err = expiringTokensTx(ctx, tx, f.tenant, time.Now().Add(15*24*time.Hour))
		if err != nil || len(due) != 1 || due[0].threshold != expiryRemind7 || !strings.Contains(due[0].appName, "Reminder") {
			return fmt.Errorf("7-day reminder = %+v (err=%v)", due, err)
		}
		return nil
	})
}
