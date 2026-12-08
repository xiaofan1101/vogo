package jobcenter

import (
	"strings"
	"time"
	"vogo/internal/library/i18n"

	"github.com/robfig/cron/v3"
)

const maxMisfireAdvance = 100000

var cronParser = cron.NewParser(
	cron.Second |
		cron.Minute |
		cron.Hour |
		cron.Dom |
		cron.Month |
		cron.Dow |
		cron.Descriptor,
)

type ScheduleSpec struct {
	Type            string
	CronExpression  string
	IntervalSeconds int64
	Timezone        string
}

func ValidateSchedule(spec ScheduleSpec) error {
	switch strings.TrimSpace(spec.Type) {
	case "cron":
		if _, err := scheduleLocation(spec.Timezone); err != nil {
			return err
		}
		if _, err := cronParser.Parse(strings.TrimSpace(spec.CronExpression)); err != nil {
			return inputError("job.cron_expression_invalid")
		}
		return nil
	case "fixed_interval", "fixed_delay":
		if spec.IntervalSeconds < 1 {
			return inputError("job.interval_must_be_positive")
		}
		return nil
	case "none":
		return nil
	default:
		return inputError("job.schedule_type_unsupported", i18n.Params{"type": spec.Type})
	}
}

// validateScheduleMinInterval 要求自动调度相邻两次触发至少间隔 minScheduleIntervalSeconds。
// 保存和启用任务时检查；调度扫描不重复检查，避免一条历史数据让整个租户的调度失败。
func validateScheduleMinInterval(spec ScheduleSpec) error {
	minimum := time.Duration(minScheduleIntervalSeconds) * time.Second
	switch strings.TrimSpace(spec.Type) {
	case "fixed_interval", "fixed_delay":
		if time.Duration(spec.IntervalSeconds)*time.Second < minimum {
			return inputError("job.interval_too_short", i18n.Params{"min": minScheduleIntervalSeconds})
		}
	case "cron":
		schedule, err := cronParser.Parse(strings.TrimSpace(spec.CronExpression))
		if err != nil {
			return inputError("job.cron_expression_invalid")
		}
		if cronMinimumInterval(schedule) < minimum {
			return inputError("job.cron_interval_too_short", i18n.Params{"min": minScheduleIntervalSeconds})
		}
	}
	return nil
}

// cronMinimumInterval 返回 Cron 相邻两次触发间隔的保守下界。分钟及以上字段的最小步长是 60 秒，
// 只有秒字段包含多个取值时才可能更短；跨分钟的间隔按相邻分钟都会触发计算。
func cronMinimumInterval(schedule cron.Schedule) time.Duration {
	switch typed := schedule.(type) {
	case cron.ConstantDelaySchedule:
		return typed.Delay
	case *cron.SpecSchedule:
		seconds := make([]int, 0, 60)
		for second := 0; second < 60; second++ {
			if typed.Second&(uint64(1)<<uint(second)) != 0 {
				seconds = append(seconds, second)
			}
		}
		if len(seconds) <= 1 {
			return time.Minute
		}
		gap := 60 - seconds[len(seconds)-1] + seconds[0]
		for index := 1; index < len(seconds); index++ {
			gap = min(gap, seconds[index]-seconds[index-1])
		}
		return time.Duration(gap) * time.Second
	default:
		return 0
	}
}

func NextScheduledAt(spec ScheduleSpec, after time.Time) (time.Time, error) {
	if err := ValidateSchedule(spec); err != nil {
		return time.Time{}, err
	}
	switch strings.TrimSpace(spec.Type) {
	case "cron":
		location, err := scheduleLocation(spec.Timezone)
		if err != nil {
			return time.Time{}, err
		}
		schedule, err := cronParser.Parse(strings.TrimSpace(spec.CronExpression))
		if err != nil {
			return time.Time{}, inputError("job.cron_expression_invalid")
		}
		return schedule.Next(after.In(location)), nil
	case "fixed_interval", "fixed_delay":
		return after.Add(time.Duration(spec.IntervalSeconds) * time.Second), nil
	case "none":
		return time.Time{}, nil
	default:
		return time.Time{}, inputError("job.schedule_type_unsupported", i18n.Params{"type": spec.Type})
	}
}

func NextAfterCompletion(spec ScheduleSpec, completedAt time.Time) (time.Time, error) {
	if strings.TrimSpace(spec.Type) != "fixed_delay" {
		return time.Time{}, inputError("job.completion_schedule_fixed_delay_only")
	}
	return NextScheduledAt(spec, completedAt)
}

func PlanMisfire(spec ScheduleSpec, policy string, first, now time.Time, catchUpLimit int) ([]time.Time, time.Time, error) {
	if err := ValidateSchedule(spec); err != nil {
		return nil, time.Time{}, err
	}
	if first.IsZero() || first.After(now) {
		return []time.Time{}, first, nil
	}
	if catchUpLimit < 1 {
		catchUpLimit = 1
	}

	due := make([]time.Time, 0, catchUpLimit)
	switch strings.TrimSpace(policy) {
	case "", "fire_once":
		due = append(due, now)
	case "ignore":
	case "catch_up":
	default:
		return nil, time.Time{}, inputError("job.misfire_policy_unsupported", i18n.Params{"policy": policy})
	}

	next := first
	for advanced := 0; !next.After(now); advanced++ {
		if advanced >= maxMisfireAdvance {
			// 落后太多（例如租户停用多日后续费）时不再逐次推进，直接从当前时间算下一次触发；
			// 补跑最多 catchUpLimit 次，前面已经收集够了。
			jumped, err := NextScheduledAt(spec, now)
			if err != nil {
				return nil, time.Time{}, err
			}
			return due, jumped, nil
		}
		if strings.TrimSpace(policy) == "catch_up" && len(due) < catchUpLimit {
			due = append(due, next)
		}
		var err error
		next, err = NextScheduledAt(spec, next)
		if err != nil {
			return nil, time.Time{}, err
		}
		if next.IsZero() {
			return due, next, nil
		}
	}
	return due, next, nil
}

// PlanScheduledTick treats delay within grace as a normal scheduler tick. Only
// schedules older than the grace window are subject to the configured misfire policy.
func PlanScheduledTick(spec ScheduleSpec, policy string, first, now time.Time, grace time.Duration, catchUpLimit int) ([]time.Time, time.Time, error) {
	if first.IsZero() || first.After(now) || now.Sub(first) > grace {
		return PlanMisfire(spec, policy, first, now, catchUpLimit)
	}
	if err := ValidateSchedule(spec); err != nil {
		return nil, time.Time{}, err
	}
	policy = strings.TrimSpace(policy)
	if policy == "" {
		policy = "fire_once"
	}
	if policy != "ignore" && policy != "fire_once" && policy != "catch_up" {
		return nil, time.Time{}, inputError("job.misfire_policy_unsupported", i18n.Params{"policy": policy})
	}
	if catchUpLimit < 1 {
		catchUpLimit = 1
	}
	due := []time.Time{first}
	next := first
	for advanced := 0; !next.After(now); advanced++ {
		if advanced >= maxMisfireAdvance {
			return nil, time.Time{}, businessError("job.misfire_too_many")
		}
		var err error
		next, err = NextScheduledAt(spec, next)
		if err != nil {
			return nil, time.Time{}, err
		}
		if !next.After(now) && policy == "catch_up" && len(due) < catchUpLimit {
			due = append(due, next)
		}
	}
	return due, next, nil
}

func scheduleLocation(name string) (*time.Location, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Asia/Shanghai"
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return nil, inputError("job.timezone_invalid", i18n.Params{"timezone": name})
	}
	return location, nil
}
