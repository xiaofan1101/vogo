package jobcenter

import (
	"strings"
	"time"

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
			return inputError("Cron 表达式无效")
		}
		return nil
	case "fixed_interval", "fixed_delay":
		if spec.IntervalSeconds < 1 {
			return inputError("调度间隔必须大于 0 秒")
		}
		return nil
	case "none":
		return nil
	default:
		return inputErrorf("不支持的调度类型: %s", spec.Type)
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
			return time.Time{}, inputError("Cron 表达式无效")
		}
		return schedule.Next(after.In(location)), nil
	case "fixed_interval", "fixed_delay":
		return after.Add(time.Duration(spec.IntervalSeconds) * time.Second), nil
	case "none":
		return time.Time{}, nil
	default:
		return time.Time{}, inputErrorf("不支持的调度类型: %s", spec.Type)
	}
}

func NextAfterCompletion(spec ScheduleSpec, completedAt time.Time) (time.Time, error) {
	if strings.TrimSpace(spec.Type) != "fixed_delay" {
		return time.Time{}, inputError("仅固定延时调度按完成时间计算")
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
		return nil, time.Time{}, inputErrorf("不支持的过期策略: %s", policy)
	}

	next := first
	for advanced := 0; !next.After(now); advanced++ {
		if advanced >= maxMisfireAdvance {
			return nil, time.Time{}, businessError("过期调度次数过多，无法在安全上限内推进")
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
		return nil, time.Time{}, inputErrorf("不支持的过期策略: %s", policy)
	}
	if catchUpLimit < 1 {
		catchUpLimit = 1
	}
	due := []time.Time{first}
	next := first
	for advanced := 0; !next.After(now); advanced++ {
		if advanced >= maxMisfireAdvance {
			return nil, time.Time{}, businessError("过期调度次数过多，无法在安全上限内推进")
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
		return nil, inputErrorf("无效时区: %s", name)
	}
	return location, nil
}
