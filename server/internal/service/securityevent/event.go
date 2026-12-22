// Package securityevent 为不同业务入口保存脱敏的账号安全记录。
package securityevent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/utility/viewtime"
)

const (
	// 抽屉里的安全记录只是摘要，完整审计在操作日志：每个账号保留最近 50 条，最后一次写入 30 天后过期。
	securityEventLimit = 50
	securityEventTTL   = 30 * 24 * time.Hour
)

func Mask(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if i := strings.LastIndexByte(raw, '@'); i >= 0 {
		if i < 2 {
			return "***" + raw[i:]
		}
		return string([]rune(raw)[0]) + "***" + raw[i:]
	}
	runes := []rune(raw)
	if len(runes) <= 4 {
		return "***"
	}
	return "***" + string(runes[len(runes)-4:])
}

func eventKey(realm, tenant string, id int64) string {
	return fmt.Sprintf("vogo:security:events:%s:%s:%d", realm, tenant, id)
}

// Record 保存抽屉里的安全记录摘要。操作已经完成，摘要写不进去不改变结果，只记警告日志；收件信息入缓存之前脱敏。
func Record(ctx context.Context, realm, tenant string, id int64, action, dest, actor string, ok bool) {
	e := model.SecurityEvent{Action: action, Destination: Mask(dest), Actor: actor, CreatedAt: viewtime.Format(gtime.Now()), Result: "success"}
	if !ok {
		e.Result = "failed"
	}
	data, err := json.Marshal(e)
	if err == nil {
		_, err = g.Redis().Do(ctx, "EVAL", `redis.call("LPUSH",KEYS[1],ARGV[1]);redis.call("LTRIM",KEYS[1],0,ARGV[2]-1);return redis.call("EXPIRE",KEYS[1],ARGV[3])`,
			1, eventKey(realm, tenant, id), string(data), securityEventLimit, int64(securityEventTTL/time.Second))
	}
	if err != nil {
		g.Log().Warningf(ctx, "写入账号安全记录失败 tenantId=%s accountId=%d action=%s error=%s", tenant, id, action, safelog.DiagnosticError(err))
	}
}

func List(ctx context.Context, realm, tenant string, id int64, phone, mail bool) []model.SecurityEvent {
	var out []model.SecurityEvent
	list, err := g.Redis().Do(ctx, "LRANGE", eventKey(realm, tenant, id), 0, securityEventLimit-1)
	if err != nil {
		// 摘要读不到时抽屉照常打开，完整记录仍可在操作日志查到。
		g.Log().Warningf(ctx, "读取账号安全记录失败 tenantId=%s accountId=%d error=%s", tenant, id, safelog.DiagnosticError(err))
		return out
	}
	for _, raw := range list.Strings() {
		var item model.SecurityEvent
		if err := json.Unmarshal([]byte(raw), &item); err != nil {
			g.Log().Warningf(ctx, "跳过无法解析的账号安全记录 tenantId=%s accountId=%d error=%s", tenant, id, safelog.DiagnosticError(err))
			continue
		}
		if strings.Contains(item.Destination, "@") && !mail || !strings.Contains(item.Destination, "@") && !phone {
			item.Destination = ""
		}
		out = append(out, item)
	}
	return out
}
