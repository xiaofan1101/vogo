package alertbot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/i18n"
	"vogo/internal/library/notification"
	"vogo/internal/model/do"
	"vogo/internal/service/bot"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

func feishuApp(groups ...string) botplatform.Config {
	config := botplatform.Config{Platform: botplatform.Feishu, App: botplatform.AppConfig{Enabled: true, AppID: "cli_fixture", Secret: "app-secret"}}
	for _, group := range groups {
		config.App.Groups = append(config.App.Groups, botplatform.Group{ID: group, Name: "群 " + group})
	}
	return config
}

func feishuHook() botplatform.Config {
	return botplatform.Config{Platform: botplatform.Feishu, Webhook: botplatform.WebhookConfig{Enabled: true, URL: "https://open.feishu.cn/open-apis/bot/v2/hook/hook-secret"}}
}

func mustCreate(ctx context.Context, name string, config botplatform.Config) (int64, error) {
	return Create(ctx, Input{Name: name, Status: consts.StatusEnabled, Config: config})
}

func TestSecretsAreKeptAndNeverReturnedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		name := fmt.Sprintf("告警 %d", f.User)
		id, err := mustCreate(ctx, name, feishuApp("oc_1"))
		if err != nil {
			return err
		}
		changed := feishuApp("oc_1", "oc_2")
		changed.App.Secret = ""
		if err = Update(ctx, Input{ID: id, Name: name, Status: consts.StatusEnabled, Config: changed}); err != nil {
			return err
		}
		stored, enabled, err := loadTx(ctx, tx, consts.DefaultTenantId, id)
		if err != nil || !enabled || stored.App.Secret != "app-secret" || len(stored.App.Groups) != 2 {
			return fmt.Errorf("stored %+v enabled=%v err=%v", stored, enabled, err)
		}
		items, err := List(ctx)
		if err != nil {
			return err
		}
		if text := fmt.Sprintf("%+v", items); strings.Contains(text, "app-secret") {
			return errors.New("list disclosed the app secret")
		}
		if _, err = mustCreate(ctx, name, feishuHook()); bizfixture.ExpectClientError(err, "alert_bot.name_exists") != nil {
			return fmt.Errorf("duplicate name: %v", err)
		}
		return nil
	})
}

func TestManagementNeedsPermissionPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, _ gdb.TX, f bizfixture.Fixture) error {
		other := bizctx.WithValues(ctx, bizctx.Values{TenantID: consts.DefaultTenantId, UserID: f.User})
		if _, err := mustCreate(other, "x", feishuHook()); err == nil {
			return errors.New("created without permission")
		}
		if err := Delete(other, []int64{1}); err == nil {
			return errors.New("deleted without permission")
		}
		return nil
	})
}

func TestPlanSendsOnceToASharedGroupPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		first, err := mustCreate(ctx, fmt.Sprintf("甲 %d", f.User), feishuApp("oc_1", "oc_2"))
		if err != nil {
			return err
		}
		second, err := mustCreate(ctx, fmt.Sprintf("乙 %d", f.User), feishuApp("oc_2", "oc_3"))
		if err != nil {
			return err
		}
		hook, err := mustCreate(ctx, fmt.Sprintf("丙 %d", f.User), feishuHook())
		if err != nil {
			return err
		}
		selection, err := ValidateSelectionTx(ctx, tx, consts.DefaultTenantId, Selection{BotIDs: []int64{first, second, hook, first}, UserIDs: []int64{f.User}})
		if err != nil {
			return err
		}
		planned, err := PlanTx(ctx, tx, consts.DefaultTenantId, selection)
		if err != nil {
			return err
		}
		// 三个群、一条群机器人地址、一个人；同一个应用的同一个群、同一个人都只发一次。
		if len(planned) != 5 {
			return fmt.Errorf("planned %+v", planned)
		}
		for _, target := range planned {
			if !IsReceiver(target.Receiver) || strings.Contains(target.Receiver, "hook-secret") {
				return fmt.Errorf("receiver %q", target.Receiver)
			}
		}
		// 停用的仍写投递，由发送时记失败，不悄悄少一处。
		if err = SetStatus(ctx, []int64{hook}, consts.StatusDisabled); err != nil {
			return err
		}
		if planned, err = PlanTx(ctx, tx, consts.DefaultTenantId, Selection{BotIDs: []int64{hook}}); err != nil || len(planned) != 1 {
			return fmt.Errorf("disabled bot planned %+v %v", planned, err)
		}
		return nil
	})
}

func TestSelectionRulesPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		hook, err := mustCreate(ctx, fmt.Sprintf("地址 %d", f.User), feishuHook())
		if err != nil {
			return err
		}
		app, err := mustCreate(ctx, fmt.Sprintf("应用 %d", f.User), feishuApp())
		if err != nil {
			return err
		}
		for key, selection := range map[string]Selection{
			"alert_bot.required":             {UserIDs: []int64{f.User}},
			"alert_bot.not_found":            {BotIDs: []int64{hook, 987654321}},
			"alert_bot.private_requires_app": {BotIDs: []int64{hook}, UserIDs: []int64{f.User}},
			"alert_bot.user_unavailable":     {BotIDs: []int64{app}, UserIDs: []int64{987654321}},
		} {
			if _, err = ValidateSelectionTx(ctx, tx, consts.DefaultTenantId, selection); bizfixture.ExpectClientError(err, key) != nil {
				return fmt.Errorf("%s: %v", key, err)
			}
		}
		many := Selection{BotIDs: []int64{app}}
		for id := range int64(maxSelection) {
			many.UserIDs = append(many.UserIDs, id+1)
		}
		_, err = ValidateSelectionTx(ctx, tx, consts.DefaultTenantId, many)
		return bizfixture.ExpectClientError(err, "alert_bot.selection_too_many")
	})
}

func TestBotInUseCannotBeDeletedPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		id, err := mustCreate(ctx, fmt.Sprintf("在用 %d", f.User), feishuHook())
		if err != nil {
			return err
		}
		if _, err = dao.JobAlertRule.Ctx(ctx).TX(tx).Data(do.JobAlertRule{Id: snowflake.GenID(), TenantId: consts.DefaultTenantId, Name: "夜间任务", Channel: Channel,
			BotIds: IDsJSON([]int64{id})}).Insert(); err != nil {
			return err
		}
		if err = bizfixture.ExpectClientError(Delete(ctx, []int64{id}), "alert_bot.in_use"); err != nil {
			return err
		}
		if _, err = dao.JobAlertRule.Ctx(ctx).TX(tx).Where(do.JobAlertRule{TenantId: consts.DefaultTenantId, Name: "夜间任务"}).Data(do.JobAlertRule{BotIds: IDsJSON(nil)}).Update(); err != nil {
			return err
		}
		return Delete(ctx, []int64{id})
	})
}

func TestDeliverOutcomes(t *testing.T) {
	receiver := encodeReceiver(7, bot.Destination{Kind: botplatform.TargetGroup, Key: "group:abc"})
	respond := func(result bot.Result) sender {
		return func(_ context.Context, _ string, ref bot.ConfigRef, destination bot.Destination, _ bot.Message, _ string) (bot.Result, error) {
			if ref != (bot.ConfigRef{Owner: owner, ID: 7}) || destination.Key != "group:abc" {
				t.Fatalf("%+v %+v", ref, destination)
			}
			return result, nil
		}
	}
	run := func(result bot.Result, age time.Duration) error {
		return deliver(context.Background(), respond(result), "t", receiver, bot.Message{}, "k", time.Now().Add(-age))
	}
	if err := run(bot.Result{Status: bot.StatusSent}, 0); err != nil {
		t.Fatal(err)
	}
	limited := bot.Result{Status: bot.StatusRetry, RetryAfter: time.Minute}
	if postponed, cancelled := Outcome(run(limited, 0)); postponed == nil || cancelled != nil || time.Until(postponed.At) < 50*time.Second {
		t.Fatalf("%+v %+v", postponed, cancelled)
	}
	// 排队超过 15 分钟仍被限速就取消，不无限推迟。
	if postponed, cancelled := Outcome(run(limited, bot.AlertExpiry)); postponed != nil || cancelled == nil || cancelled.Reason.Key != "alert_bot.rate_limit_expired" {
		t.Fatalf("%+v %+v", postponed, cancelled)
	}
	if _, cancelled := Outcome(run(bot.Result{Status: bot.StatusCancelled, Reason: i18n.M("bot.reason_target_removed")}, 0)); cancelled == nil {
		t.Fatal("removed destination is not cancelled")
	}
	failure := run(bot.Result{Status: bot.StatusFailed, Reason: i18n.M("bot.reason_not_in_group")}, 0)
	if postponed, cancelled := Outcome(failure); failure == nil || postponed != nil || cancelled != nil {
		t.Fatalf("%v", failure)
	}
	if notification.IsPermanentDelivery(failure) {
		t.Fatal("an ordinary failure must still be retried")
	}
	if redirected := run(bot.Result{Status: bot.StatusFailed, Reason: i18n.M("bot.reason_redirected", i18n.Params{"status": 302}), Permanent: true}, 0); !notification.IsPermanentDelivery(redirected) {
		t.Fatalf("a redirected message must not be retried: %v", redirected)
	}
	if deliver(context.Background(), respond(limited), "t", "https://example.com", bot.Message{}, "k", time.Now()) == nil {
		t.Fatal("accepted a receiver of another channel")
	}
}
