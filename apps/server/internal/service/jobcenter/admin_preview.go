package jobcenter

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
)

func (s *Service) PreviewCron(ctx context.Context, expression, timezone string) ([]string, error) {
	if strings.TrimSpace(timezone) == "" {
		timezone = defaultJobTimezone(ctx)
	}
	return previewCron(ScheduleSpec{Type: "cron", CronExpression: expression, Timezone: timezone}, time.Now())
}

func previewCron(spec ScheduleSpec, after time.Time) ([]string, error) {
	if err := validateScheduleMinInterval(spec); err != nil {
		return nil, err
	}
	times := make([]string, 0, 5)
	for range 5 {
		next, err := NextScheduledAt(spec, after)
		if err != nil {
			return nil, err
		}
		if next.IsZero() {
			return nil, inputError("job.cron_expression_invalid")
		}
		times = append(times, next.Format(time.RFC3339))
		after = next
	}
	return times, nil
}

// MatchAgents 与认领时共用脚本参数匹配条件。仅统计在线节点，不预占并发额度或槽位。
func (s *Service) MatchAgents(ctx context.Context, input jobmodel.AgentMatchInput) (int, error) {
	if err := ensureScriptJobPermission(ctx, input.HandlerType); err != nil {
		return 0, err
	}
	if err := validateJobAgentSelector(input.AgentSelector); err != nil {
		return 0, err
	}
	if input.AgentSelector == nil {
		input.AgentSelector = map[string]string{}
	}
	params := map[string]any{}
	if isScriptHandler(input.HandlerType) {
		params["script"] = input.Script
		if err := validateHandlerParams(input.HandlerType, params, input.ParamNames); err != nil {
			return 0, err
		}
		if len(input.ParamNames) > 0 {
			params["secretParams"] = input.ParamNames
		}
	}
	tenantID := tenantIdFromContext(ctx)
	var matched int
	err := s.transaction(ctx, func(txCtx context.Context, tx gdb.TX) error {
		if _, err := loadTaskConfigurationTx(txCtx, tx, tenantID, input.EnvironmentId, false); err != nil {
			return err
		}
		script, args := scriptAgentCondition("n", input.HandlerType, gjson.New(params))
		var err error
		matched, err = dao.AgentNode.Ctx(txCtx).TX(tx).As("n").
			Where(do.AgentNode{TenantId: tenantID, RuntimeEnvironmentId: input.EnvironmentId, AgentType: taskAgentType, Status: "online"}).
			WhereGTE("n.last_seen_at", s.agentOnlineSince(time.Now())).
			Where("n.capabilities @> jsonb_build_array(CAST(? AS text))", input.HandlerType).
			Where("n.labels @> ?::jsonb", gjson.New(input.AgentSelector).MustToJsonString()).
			Where(script, args...).Count()
		return err
	})
	return matched, err
}
