package flowcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/envelope"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	fm "vogo/internal/model/flowcenter"
	"vogo/internal/service/bot"
	systemconfig "vogo/internal/service/system/config"
	"vogo/utility/snowflake"
)

// 私信末尾带「查看流程」链接，打开的是这个流程。地址先用系统配置里填的，没填时用租户域名，都没有时不带链接、照常发。
func TestFlowBotMessagesLinkToTheFlowPostgres(t *testing.T) {
	withFixture(t, func(ctx context.Context, tx gdb.TX, f fixture) error {
		definition, e := publishSteps(ctx, f, nil, []fm.Step{approvalBy("approve", f.reviewer)})
		if e != nil {
			return e
		}
		if e = New().SaveBot(ctx, consts.StatusEnabled, flowBotConfig()); e != nil {
			return e
		}
		expect := func(step, origin string) error {
			instance, e := startWith(ctx, definition, map[string]any{})
			if e != nil {
				return e
			}
			rows, e := flowMessagesTx(ctx, tx)
			if e != nil || len(rows) == 0 {
				return fmt.Errorf("%s: %d messages %v", step, len(rows), e)
			}
			last := rows[len(rows)-1]
			payload, e := envelope.DecryptJSONObject(ctx, last.TenantId, last.Id, bot.PayloadPurpose, last.Payload.Map())
			if e != nil {
				return e
			}
			url, text := payload["linkUrl"], payload["linkText"]
			if origin == "" {
				if url != nil || text != nil {
					return fmt.Errorf("%s: link = %v %v, want none", step, text, url)
				}
			} else if url != fmt.Sprintf("%s/admin/inbox?flow=%d", origin, instance) || text != "查看流程" {
				return fmt.Errorf("%s: link = %v %v, want %s", step, text, url, origin)
			}
			if setting, e := New().Bot(ctx); e != nil || setting.AdminOrigin != origin {
				return fmt.Errorf("%s: bot page shows %q %v, want %q", step, setting.AdminOrigin, e, origin)
			}
			return nil
		}
		if e = expect("no address", ""); e != nil {
			return e
		}
		if _, e = pgmodel.PublicTX(ctx, tx, dao.Tenant).Where(do.Tenant{Id: "default"}).Data(do.Tenant{Domain: "flow.example.com"}).Update(); e != nil {
			return e
		}
		if e = expect("tenant domain", "https://flow.example.com"); e != nil {
			return e
		}
		if _, e = dao.SysConfig.Ctx(ctx).TX(tx).Data(do.SysConfig{Id: snowflake.GenID(), TenantId: "default", GroupName: "basic", Name: systemconfig.AdminOriginKey, Key: systemconfig.AdminOriginKey, Value: "https://admin.example.com:8443/"}).Insert(); e != nil {
			return e
		}
		return expect("configured address", "https://admin.example.com:8443")
	})
}
