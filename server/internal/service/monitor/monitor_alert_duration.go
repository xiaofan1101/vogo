package monitor

import (
	"context"
	"strconv"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/library/i18n"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/jobcenter"
)

// 两个时长指标：Agent 离线多久、任务排队多久。窗口对它们不起作用。
const (
	monitorAgentOfflineMetric = "agent.offline_seconds"
	monitorJobQueueMetric     = "job.queue_wait_seconds"
)

const (
	// monitorObservationGap 是两次评估最多相隔多久还算连续。评估每分钟一次，漏掉三次说明停机、租户维护或规则停用过。
	// 取得太小，评估偶尔变慢就会不停地重新计时，告警发不出来。
	monitorObservationGap = 3 * time.Minute
	// maxListedOfflineAgents 是通知里最多写几个离线的 Agent，只为控制长度，其余只计数。
	maxListedOfflineAgents = 10
	// monitorDetailInstanceKey、monitorDetailNotifiedKey 是告警事件 detail 里的键：命中的节点；各 Agent 上次触发通知的时间。
	monitorDetailInstanceKey = "instance_id"
	monitorDetailNotifiedKey = "notified"
)

func isMonitorDurationMetric(metric string) bool {
	return metric == monitorAgentOfflineMetric || metric == monitorJobQueueMetric
}

// monitorObservedSince 返回规则的观察起点：从这时起一直在连续评估。停机、租户维护、规则停用期间 Agent 的心跳进不来、
// 任务也不派发，结束后第一次评估时看起来都过了很久；时长不早于观察起点算起，就不会误报。
func monitorObservedSince(rule entity.MonitorAlertRule, now time.Time) time.Time {
	if rule.ObservedSince == nil || rule.LastEvaluatedAt == nil || now.Sub(rule.LastEvaluatedAt.Time) > monitorObservationGap {
		return now
	}
	return rule.ObservedSince.Time
}

// monitorDuration 是从 since 到 now 的时长，不早于规则的观察起点算起。
func monitorDuration(rule entity.MonitorAlertRule, since, now time.Time) time.Duration {
	if rule.ObservedSince != nil && rule.ObservedSince.Time.After(since) {
		since = rule.ObservedSince.Time
	}
	return max(now.Sub(since), 0)
}

func monitorDurationMatches(rule entity.MonitorAlertRule, duration time.Duration) bool {
	return compareMonitorAlertValue(duration.Seconds(), rule.Threshold, rule.Comparator)
}

// agentOfflineObservationsTx 取离线最久的 Agent 的离线秒数，没有离线的时候是 0（不是没有数据，否则事件关不掉）。
// 刚重设过观察起点、实际早已达到阈值的 Agent 还在，算没有数据：既不告警，也不能当成恢复。
func agentOfflineObservationsTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, now time.Time) ([]monitorAlertObservation, error) {
	offline, err := jobcenter.Default().OfflineAgentsTx(ctx, tx, rule.TenantId, now)
	if err != nil {
		return nil, err
	}
	observation := monitorAlertObservation{}
	listed := i18n.List{}
	undecided := false
	for _, agent := range offline {
		duration := monitorDuration(rule, agent.LastSeenAt.Time, now)
		observation.Value = max(observation.Value, duration.Seconds())
		if !monitorDurationMatches(rule, duration) {
			undecided = undecided || monitorDurationMatches(rule, now.Sub(agent.LastSeenAt.Time))
			continue
		}
		observation.Agents = append(observation.Agents, agent)
		if len(listed) < maxListedOfflineAgents {
			listed = append(listed, i18n.M("monitor.offline_agent", i18n.Params{"name": agent.Name, "environment": agent.EnvironmentName, "minutes": wholeMinutes(duration)}))
		}
	}
	if undecided && len(observation.Agents) == 0 {
		return nil, nil
	}
	if count := len(observation.Agents); count > len(listed) {
		observation.Summary = i18n.M("monitor.alert_summary_agents_offline_more", i18n.Params{"count": count, "listed": len(listed), "agents": listed})
	} else if count > 0 {
		observation.Summary = i18n.M("monitor.alert_summary_agents_offline", i18n.Params{"count": count, "agents": listed})
	}
	return []monitorAlertObservation{observation}, nil
}

// jobQueueObservationsTx 取等待最久的排队任务已经等了多少秒，没有排队时是 0；刚重设过观察起点时同 agentOfflineObservationsTx。
// 达到阈值的任务里有没有 Agent 能接的，摘要优先写它们：等空闲名额的迟早会执行，没有 Agent 能接的要人处理。
// 摘要不写任务名称：告警接收人不受任务的数据范围限制。
func jobQueueObservationsTx(ctx context.Context, tx gdb.TX, rule entity.MonitorAlertRule, now time.Time) ([]monitorAlertObservation, error) {
	waits, err := jobcenter.Default().QueueWaitsTx(ctx, tx, rule.TenantId, now)
	if err != nil {
		return nil, err
	}
	if len(waits) == 0 {
		return []monitorAlertObservation{{}}, nil
	}
	// 按等待时间排过序，第一个等得最久。
	longest := monitorDuration(rule, waits[0].Since.Time, now)
	if !monitorDurationMatches(rule, longest) && monitorDurationMatches(rule, now.Sub(waits[0].Since.Time)) {
		return nil, nil
	}
	summaryKey, described := "monitor.alert_summary_queue_wait", waits[0]
	stuck := 0
	for _, wait := range waits {
		if wait.HasAgent || !monitorDurationMatches(rule, monitorDuration(rule, wait.Since.Time, now)) {
			continue
		}
		if stuck == 0 {
			summaryKey, described = "monitor.alert_summary_queue_stuck", wait
		}
		stuck++
	}
	return []monitorAlertObservation{{Value: longest.Seconds(), Summary: i18n.M(summaryKey, i18n.Params{
		"count": len(waits), "stuck": stuck, "environment": described.EnvironmentName,
		"minutes": wholeMinutes(monitorDuration(rule, described.Since.Time, now)),
	})}}, nil
}

// wholeMinutes 是给人看的整分钟数，不足 1 分钟算 1。
func wholeMinutes(duration time.Duration) int {
	return max(int(duration/time.Minute), 1)
}

// notifiedAgents 读出事件里各 Agent 上次触发通知的时间，键是节点编号。
func notifiedAgents(detail *gjson.Json) map[string]time.Time {
	notified := make(map[string]time.Time)
	if detail == nil {
		return notified
	}
	for id, value := range detail.Get(monitorDetailNotifiedKey).MapStrStr() {
		if at, err := time.Parse(time.RFC3339Nano, value); err == nil {
			notified[id] = at
		}
	}
	return notified
}

// hasNewlyOfflineAgent 判断有没有要马上通知的 Agent：还没通知过，或者上次通知已经过了冷却时间。
// 反复掉线的 Agent 在一个冷却时间内只触发一次。一直离线的不会走到后一种：规则到了冷却时间就重复通知，会更新它的时间。
func hasNewlyOfflineAgent(agents []jobmodel.OfflineAgent, notified map[string]time.Time, cooldown time.Duration, now time.Time) bool {
	for _, agent := range agents {
		if at, known := notified[strconv.FormatInt(agent.Id, 10)]; !known || now.Sub(at) >= cooldown {
			return true
		}
	}
	return false
}

// nextNotifiedAgents 返回要存回事件的通知时间：这次要通知时，列出的 Agent 都记为现在；过了冷却时间的旧记录不再保留。
func nextNotifiedAgents(agents []jobmodel.OfflineAgent, notified map[string]time.Time, due bool, cooldown time.Duration, now time.Time) map[string]time.Time {
	next := make(map[string]time.Time, len(notified)+len(agents))
	for id, at := range notified {
		if now.Sub(at) < cooldown {
			next[id] = at
		}
	}
	if due {
		for _, agent := range agents {
			next[strconv.FormatInt(agent.Id, 10)] = now
		}
	}
	return next
}
