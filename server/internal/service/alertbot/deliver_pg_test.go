package alertbot

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/botplatform"
	"vogo/internal/library/tenancy"
	"vogo/internal/model/do"
	"vogo/internal/service/bot"
	"vogo/internal/test/bizfixture"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// recordingPlatform 记下发给平台的内容，不连外网。
type recordingPlatform struct {
	targets  []botplatform.Target
	messages []botplatform.Message
}

func (p *recordingPlatform) Send(_ context.Context, _ botplatform.Config, target botplatform.Target, message botplatform.Message, _ string) botplatform.Result {
	p.targets, p.messages = append(p.targets, target), append(p.messages, message)
	return botplatform.Result{Status: botplatform.StatusSent}
}
func (p *recordingPlatform) Check(context.Context, botplatform.Config) error { return nil }
func (p *recordingPlatform) ListGroups(context.Context, botplatform.Config) ([]botplatform.Group, error) {
	return nil, nil
}
func (p *recordingPlatform) CreateGroup(context.Context, botplatform.Config, string, []string) (botplatform.Group, error) {
	return botplatform.Group{}, nil
}
func (p *recordingPlatform) FindUser(context.Context, botplatform.Config, string, string) (string, int, error) {
	return "", 0, botplatform.ErrUserNotFound
}
func (p *recordingPlatform) WaitForGroupCode(ctx context.Context, _ botplatform.Config, _ string, _ func()) (botplatform.BoundGroup, error) {
	return botplatform.BoundGroup{}, ctx.Err()
}

// 从规则展开的接收方一路发到平台：配置现读现解密；去掉群后取消，停用后失败，都不会发出去。
func TestAlertsReachThePlatformPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	tenant := bizfixture.NewCommittedTenant(t)
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared.alert_bot WHERE tenant_id=$1", tenant.ID); err != nil {
			t.Error(err)
		}
	})
	platform := &recordingPlatform{}
	bot.UseClientForTest(platform)
	id := snowflake.GenID()
	save := func(status int, config botplatform.Config) {
		t.Helper()
		tenant.Commit(t, func(ctx context.Context, tx gdb.TX) error {
			settings, err := bot.EncryptConfig(ctx, tenant.ID, id, settingsPurpose, config)
			if err != nil {
				return err
			}
			if _, err = dao.AlertBot.Ctx(ctx).TX(tx).Where(do.AlertBot{TenantId: tenant.ID, Id: id}).Delete(); err != nil {
				return err
			}
			_, err = dao.AlertBot.Ctx(ctx).TX(tx).Data(do.AlertBot{Id: id, TenantId: tenant.ID, Name: "运维", Platform: config.Platform, Status: status, Settings: settings}).Insert()
			return err
		})
	}
	save(consts.StatusEnabled, feishuApp("oc_1"))
	var planned []Planned
	if err := tenancy.WithTenantContext(tenant.ActorContext(), tenant.ID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		planned, err = PlanTx(ctx, tx, tenant.ID, Selection{BotIDs: []int64{id}})
		return err
	}); err != nil || len(planned) != 1 {
		t.Fatalf("%+v %v", planned, err)
	}
	send := func() error {
		return Deliver(tenant.ActorContext(), tenant.ID, planned[0].Receiver, bot.Message{Title: "CPU 告警", Content: "当前 95%", OccurredAt: time.Now()}, "k", time.Now())
	}
	if err := send(); err != nil {
		t.Fatal(err)
	}
	if len(platform.targets) != 1 || platform.targets[0].ID != "oc_1" || platform.messages[0].Title != "CPU 告警" {
		t.Fatalf("%+v %+v", platform.targets, platform.messages)
	}
	save(consts.StatusEnabled, feishuApp("oc_2"))
	if _, cancelled := Outcome(send()); cancelled == nil {
		t.Fatal("alert for a removed group was not cancelled")
	}
	save(consts.StatusDisabled, feishuApp("oc_1"))
	if err := send(); err == nil {
		t.Fatal("disabled bot reported success")
	}
	if len(platform.targets) != 1 {
		t.Fatalf("unexpected messages %+v", platform.targets)
	}
}
