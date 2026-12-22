package flowcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/botplatform"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	fm "vogo/internal/model/flowcenter"
)

func flowBotConfig() botplatform.Config {
	return botplatform.Config{Platform: botplatform.Feishu, App: botplatform.AppConfig{AppID: "cli_flow", Secret: "s"}}
}

func flowMessagesTx(ctx context.Context, tx gdb.TX) ([]entity.BotMessage, error) {
	var rows []entity.BotMessage
	err := optional(dao.BotMessage.Ctx(ctx).TX(tx).Where(do.BotMessage{TenantId: "default", SourceKind: botOwner}).Order("id").Scan(&rows))
	return rows, err
}

func flowInboxTx(ctx context.Context, tx gdb.TX, instance int64) (int, error) {
	return dao.AdminNotice.Ctx(ctx).TX(tx).Where(do.AdminNotice{TenantId: "default"}).WhereLike("source_key", fmt.Sprintf("flow:%d:%%", instance)).Count()
}

// 启用流程机器人后，待办私信审批人、结果私信发起人，与站内信一一对应；停用后未发的取消，新的不再写。
func TestFlowRemindersAlsoReachTheBotPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, validConfig().Fields, []fm.Step{approvalBy("approve", f.reviewer)})
		if e != nil {
			return e
		}
		if _, e = startFixture(ctx, definition); e != nil {
			return e
		}
		if rows, e := flowMessagesTx(ctx, tx); e != nil || len(rows) != 0 {
			return fmt.Errorf("messages without a bot: %d %v", len(rows), e)
		}
		if e = New().SaveBot(ctx, consts.StatusEnabled, flowBotConfig()); e != nil {
			return e
		}
		instance, e := startFixture(ctx, definition)
		if e != nil {
			return e
		}
		in, e := actAs(ctx, instance, f.reviewer, "approve")
		if e != nil {
			return e
		}
		if e = New().Act(bizctx.WithValues(ctx, bizctx.Values{UserID: f.reviewer}), in); e != nil {
			return e
		}
		rows, e := flowMessagesTx(ctx, tx)
		if e != nil {
			return e
		}
		inbox, e := flowInboxTx(ctx, tx, instance)
		if e != nil {
			return e
		}
		if len(rows) != 2 || inbox != 2 {
			return fmt.Errorf("bot messages %d, inbox %d, want 2 and 2", len(rows), inbox)
		}
		for _, row := range rows {
			if row.TargetKind != botplatform.TargetUser || row.Status != "queued" || row.ReceiverName == "" || row.Title == "" {
				return fmt.Errorf("%+v", row)
			}
		}
		if e = New().SaveBot(ctx, consts.StatusDisabled, flowBotConfig()); e != nil {
			return e
		}
		if _, e = startFixture(ctx, definition); e != nil {
			return e
		}
		if rows, e = flowMessagesTx(ctx, tx); e != nil || len(rows) != 2 || rows[0].Status != "cancelled" || rows[1].Status != "cancelled" {
			return fmt.Errorf("after disabling: %d %v", len(rows), e)
		}
		return nil
	})
}

// 流程机器人的配置读不出来时，流程照常发起，站内信照常有。
func TestBrokenFlowBotDoesNotStopTheFlowPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		if e := New().SaveBot(ctx, consts.StatusEnabled, flowBotConfig()); e != nil {
			return e
		}
		if _, e := dao.FlowBot.Ctx(ctx).TX(tx).Where(do.FlowBot{TenantId: "default"}).Data(do.FlowBot{Settings: gjson.New(map[string]any{"broken": true})}).Update(); e != nil {
			return e
		}
		definition, e := publishSteps(ctx, f, validConfig().Fields, []fm.Step{approvalBy("approve", f.reviewer)})
		if e != nil {
			return e
		}
		instance, e := startFixture(ctx, definition)
		if e != nil {
			return e
		}
		if inbox, e := flowInboxTx(ctx, tx, instance); e != nil || inbox != 1 {
			return fmt.Errorf("inbox %d %v", inbox, e)
		}
		return nil
	})
}

func TestFlowBotSettingsPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, _ gdb.TX, f fixture) error {
		if e := New().SaveBot(ctx, consts.StatusEnabled, botplatform.Config{Platform: botplatform.Telegram, App: botplatform.AppConfig{Secret: "1:a"}}); e == nil {
			return fmt.Errorf("telegram cannot send private messages")
		}
		if e := New().SaveBot(ctx, consts.StatusEnabled, flowBotConfig()); e != nil {
			return e
		}
		keep := flowBotConfig()
		keep.App.Secret = ""
		if e := New().SaveBot(ctx, consts.StatusEnabled, keep); e != nil {
			return e
		}
		setting, e := New().Bot(ctx)
		if e != nil || setting.Status != consts.StatusEnabled || setting.Config == nil || !setting.Config.App.HasSecret {
			return fmt.Errorf("%+v %v", setting, e)
		}
		// 换平台时不能沿用旧应用的密钥。
		keep.Platform = botplatform.Lark
		if e = New().SaveBot(ctx, consts.StatusEnabled, keep); e == nil {
			return fmt.Errorf("old secret was reused on another platform")
		}
		if e = New().SaveBot(bizctx.WithValues(ctx, bizctx.Values{UserID: f.outsider}), consts.StatusEnabled, flowBotConfig()); e == nil {
			return fmt.Errorf("saved without permission")
		}
		return nil
	})
}

// 审批人关了「待办任务」：流程机器人不再私信他，站内信照样收到；另外两个开关关着、或从没设置过时照常私信。
func TestFlowBotFollowsTheTodoTaskSwitchPostgres(t *testing.T) {
	for _, tc := range []struct {
		name         string
		preferences  map[string]bool
		wantMessages int
	}{
		{"on", map[string]bool{"todoTask": true, "systemMessage": false, "accountSecurity": false}, 1},
		{"never set", map[string]bool{}, 1},
		{"off", map[string]bool{"todoTask": false}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
				if _, e := dao.AdminUser.Ctx(ctx).TX(tx).Where(do.AdminUser{TenantId: "default", Id: f.reviewer}).
					Data(do.AdminUser{NotificationPreferences: gjson.New(tc.preferences)}).Update(); e != nil {
					return e
				}
				if e := New().SaveBot(ctx, consts.StatusEnabled, flowBotConfig()); e != nil {
					return e
				}
				definition, e := publishSteps(ctx, f, validConfig().Fields, []fm.Step{approvalBy("approve", f.reviewer)})
				if e != nil {
					return e
				}
				instance, e := startFixture(ctx, definition)
				if e != nil {
					return e
				}
				rows, e := flowMessagesTx(ctx, tx)
				if e != nil {
					return e
				}
				inbox, e := flowInboxTx(ctx, tx, instance)
				if e != nil {
					return e
				}
				if len(rows) != tc.wantMessages || inbox != 1 {
					return fmt.Errorf("bot messages %d, inbox %d, want %d and 1", len(rows), inbox, tc.wantMessages)
				}
				return nil
			})
		})
	}
}
