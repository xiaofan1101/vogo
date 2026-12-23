package monitor

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/utility/snowflake"
)

// durationAlert 是一条时长类规则和它的租户、运行环境；冷却 10 分钟，离线阈值 180 秒。
type durationAlert struct {
	t           *testing.T
	tenant      monitorAlertTenant
	rule        int64
	environment int64
	start       time.Time
}

const durationCooldown = 10 * time.Minute

func newDurationAlert(t *testing.T, metric string, threshold float64) *durationAlert {
	t.Helper()
	f := &durationAlert{t: t, tenant: newMonitorAlertTenant(t), environment: snowflake.GenID(), start: time.Now().UTC().Truncate(time.Second)}
	t.Cleanup(func() {
		for _, table := range []string{"job_execution_attempt", "job_execution", "agent_node", "agent_configuration", "agent_runtime_environment"} {
			if _, err := g.DB().Exec(context.Background(), "DELETE FROM shared."+table+" WHERE tenant_id=$1", f.tenant.id); err != nil {
				t.Error(err)
			}
		}
	})
	f.exec(`INSERT INTO shared.agent_runtime_environment(id,tenant_id,code,name) VALUES($1,$2,'prod','生产')`, f.environment, f.tenant.id)
	input := monitorAlertRuleInput("时长 "+metric, "inbox", fmt.Sprint(f.tenant.user))
	input.Metric, input.Comparator, input.Threshold, input.CooldownSeconds = metric, ">=", threshold, int(durationCooldown.Seconds())
	var err error
	if f.rule, err = Default().AlertRuleCreate(f.tenant.ctx, input); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *durationAlert) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := g.DB().Exec(context.Background(), query, args...); err != nil {
		f.t.Fatal(err)
	}
}

// at 是起点之后若干分钟的时刻。
func (f *durationAlert) at(minutes float64) time.Time {
	return f.start.Add(time.Duration(minutes * float64(time.Minute)))
}

// evaluate 从第 from 分钟到第 to 分钟，每分钟评估一次。
func (f *durationAlert) evaluate(from, to int) {
	f.t.Helper()
	for minute := from; minute <= to; minute++ {
		evaluateRuleAt(f.t, f.tenant.id, f.rule, f.at(float64(minute)))
	}
}

// node 建一个最后一次心跳在第 lastSeen 分钟的节点。
func (f *durationAlert) node(name, status string, lastSeen float64) int64 {
	f.t.Helper()
	id := snowflake.GenID()
	f.exec(`INSERT INTO shared.agent_node(id,tenant_id,runtime_environment_id,machine_id,agent_type,agent_id,name,token_id,secret_hash,status,last_seen_at)
		VALUES($1,$2,$3,$4,'task',$4,$5,$4,$6,$7,$8)`, id, f.tenant.id, f.environment, fmt.Sprintf("m-%d", id), name, fmt.Sprintf("%064d", id), status, f.at(lastSeen))
	return id
}

func (f *durationAlert) heartbeat(node int64, minute float64) {
	f.t.Helper()
	f.exec("UPDATE shared.agent_node SET last_seen_at=$3 WHERE tenant_id=$1 AND id=$2", f.tenant.id, node, f.at(minute))
}

// deliver 把排队的投递当成已经发出。
func (f *durationAlert) deliver() {
	f.t.Helper()
	f.exec("UPDATE shared.monitor_alert_delivery SET status='sent' WHERE tenant_id=$1 AND status='queued'", f.tenant.id)
}

func (f *durationAlert) count(kind, status string) int {
	f.t.Helper()
	value, err := g.DB().GetValue(context.Background(), "SELECT count(*) FROM shared.monitor_alert_delivery WHERE tenant_id=$1 AND kind=$2 AND status=$3", f.tenant.id, kind, status)
	if err != nil {
		f.t.Fatal(err)
	}
	return value.Int()
}

// expect 检查一共排过几条告警、几条恢复（不论发没发出）。
func (f *durationAlert) expect(when string, firing, resolved int) {
	f.t.Helper()
	gotFiring := f.count("firing", "queued") + f.count("firing", "sent")
	gotResolved := f.count("resolved", "queued") + f.count("resolved", "sent")
	if gotFiring != firing || gotResolved != resolved {
		f.t.Fatalf("%s: %d firing and %d resolved deliveries, want %d and %d", when, gotFiring, gotResolved, firing, resolved)
	}
}

func (f *durationAlert) summary() string {
	f.t.Helper()
	row, err := g.DB().GetOne(context.Background(), "SELECT summary,text_params FROM shared.monitor_alert_incident WHERE tenant_id=$1 AND rule_id=$2 ORDER BY id DESC LIMIT 1", f.tenant.id, f.rule)
	if err != nil {
		f.t.Fatal(err)
	}
	return i18n.Text(i18n.ZhCN, row["summary"].String(), i18n.DecodeParams(row["text_params"].String()))
}

// 一个 Agent 失联：满 180 秒后的第一次检查通知一次，冷却时间内不重复，过了冷却再通知；冷却期间又有一个失联，
// 不等冷却马上通知并列出两个；全部恢复后通知一次恢复。
func TestAgentOfflineAlertLifecyclePostgres(t *testing.T) {
	f := newDurationAlert(t, monitorAgentOfflineMetric, 180)
	first, second := f.node("agent-a", "online", 0), f.node("agent-b", "online", 0)
	alive := func(minute int, nodes ...int64) {
		for _, node := range nodes {
			f.heartbeat(node, float64(minute))
		}
	}
	for minute := range 3 {
		alive(minute, first, second)
		f.evaluate(minute, minute)
	}
	// agent-a 从第 2 分钟起没有心跳。
	for minute := 3; minute <= 4; minute++ {
		alive(minute, second)
		f.evaluate(minute, minute)
	}
	f.expect("失联不到 180 秒", 0, 0)
	alive(5, second)
	f.evaluate(5, 5)
	f.expect("失联满 180 秒", 1, 0)
	if got := f.summary(); got != "1 个 Agent 离线：agent-a（生产，3 分钟）" {
		t.Fatalf("summary = %q", got)
	}
	f.deliver()

	// agent-b 从第 5 分钟起也没有心跳，第 8 分钟满 180 秒。
	f.evaluate(6, 7)
	f.expect("冷却时间内没有新的失联", 1, 0)
	f.evaluate(8, 8)
	f.expect("又一个失联", 2, 0)
	if got := f.summary(); got != "2 个 Agent 离线：agent-a（生产，6 分钟）；agent-b（生产，3 分钟）" {
		t.Fatalf("summary = %q", got)
	}
	f.deliver()
	f.evaluate(9, 17)
	f.expect("第二次通知后的冷却时间内", 2, 0)
	f.evaluate(18, 18)
	f.expect("过了冷却时间", 3, 0)
	f.deliver()

	alive(19, first)
	f.evaluate(19, 19)
	f.expect("只恢复了一个", 3, 0)
	alive(20, first, second)
	f.evaluate(20, 20)
	f.expect("全部恢复", 3, 1)
	alive(21, first, second)
	f.evaluate(21, 21)
	f.expect("恢复后不再重复", 3, 1)
	if _, status, _ := ruleIncident(t, f.tenant.id, f.rule); status != "resolved" {
		t.Fatalf("incident = %s, want resolved", status)
	}
}

// 有意停下的和从没连上过的不算离线；一个都没有时也不算没有数据，否则事件关不掉。
func TestAgentOfflineAlertSkipsNodesStoppedOnPurposePostgres(t *testing.T) {
	f := newDurationAlert(t, monitorAgentOfflineMetric, 180)
	f.node("disabled", "disabled", -60)
	f.node("revoked", "revoked", -60)
	f.node("pending", "pending", -60)
	drained := f.node("drained", "offline", -60)
	f.exec("UPDATE shared.agent_node SET drain_requested=true WHERE tenant_id=$1 AND id=$2", f.tenant.id, drained)
	deleted := f.node("deleted", "offline", -60)
	f.exec("UPDATE shared.agent_node SET deleted_at=NOW() WHERE tenant_id=$1 AND id=$2", f.tenant.id, deleted)
	never := f.node("never-connected", "offline", -60)
	f.exec("UPDATE shared.agent_node SET last_seen_at=NULL WHERE tenant_id=$1 AND id=$2", f.tenant.id, never)
	closed := snowflake.GenID()
	f.exec(`INSERT INTO shared.agent_runtime_environment(id,tenant_id,code,name,status) VALUES($1,$2,'closed','已停用','disabled')`, closed, f.tenant.id)
	f.exec("UPDATE shared.agent_node SET runtime_environment_id=$3 WHERE tenant_id=$1 AND id=$2", f.tenant.id, f.node("closed-environment", "offline", -60), closed)

	f.evaluate(0, 6)
	f.expect("只有有意停下的节点", 0, 0)

	// 进程自己停机时报的排空不是管理员要求的，一直不回来要告警；停用它之后事件关闭。
	crashed := f.node("crashed", "draining", -60)
	f.evaluate(7, 7)
	f.expect("真的失联", 1, 0)
	f.deliver()
	f.exec("UPDATE shared.agent_node SET status='disabled' WHERE tenant_id=$1 AND id=$2", f.tenant.id, crashed)
	f.evaluate(8, 8)
	f.expect("停用后关闭", 1, 1)
}

// 很多 Agent 同时失联只发一条，写总数和离线最久的 10 个。
func TestManyOfflineAgentsMakeOneNotificationPostgres(t *testing.T) {
	f := newDurationAlert(t, monitorAgentOfflineMetric, 180)
	for index := range 12 {
		f.node(fmt.Sprintf("agent-%02d", index), "offline", float64(index-60))
	}

	f.evaluate(0, 3)

	f.expect("12 个同时失联", 1, 0)
	summary := f.summary()
	if !strings.HasPrefix(summary, "12 个 Agent 离线，最久的 10 个：agent-00（") || !strings.Contains(summary, "agent-09") || strings.Contains(summary, "agent-10") {
		t.Fatalf("summary = %q", summary)
	}
}

// 停机、租户维护期间不评估，Agent 的心跳也进不来。结束后全部重新计时，不误报；本来就在告警的不能当成恢复。
func TestAgentOfflineAlertRestartsTheClockAfterAGapPostgres(t *testing.T) {
	f := newDurationAlert(t, monitorAgentOfflineMetric, 180)
	dead, healthy := f.node("dead", "offline", -60), f.node("healthy", "online", 3)
	f.evaluate(0, 3)
	f.expect("dead 一直离线", 1, 0)
	f.deliver()

	f.evaluate(123, 125)
	f.expect("停机 2 小时后刚恢复检查", 1, 0)
	if _, status, _ := ruleIncident(t, f.tenant.id, f.rule); status != "firing" {
		t.Fatalf("incident = %s, want firing: the dead agent did not recover", status)
	}
	f.heartbeat(healthy, 125.5)
	f.evaluate(126, 126)
	f.expect("dead 重新满 180 秒，过了冷却时间", 2, 0)
	if summary := f.summary(); strings.Contains(summary, "healthy") {
		t.Fatalf("an agent that reconnected in time was reported: %q", summary)
	}
	f.deliver()
	f.heartbeat(dead, 127)
	f.heartbeat(healthy, 127)
	f.evaluate(127, 127)
	f.expect("真的恢复", 2, 1)
}

// 反复掉线的 Agent 在一个冷却时间内只触发一次马上通知。
func TestFlappingAgentIsThrottled(t *testing.T) {
	start := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	flapping, steady := jobmodel.OfflineAgent{Id: 1}, jobmodel.OfflineAgent{Id: 2}
	both, onlySteady := []jobmodel.OfflineAgent{flapping, steady}, []jobmodel.OfflineAgent{steady}

	notified := nextNotifiedAgents(both, nil, true, durationCooldown, start)
	notified = nextNotifiedAgents(onlySteady, notified, false, durationCooldown, start.Add(2*time.Minute))
	if hasNewlyOfflineAgent(both, notified, durationCooldown, start.Add(5*time.Minute)) {
		t.Fatal("an agent that dropped again inside the cooldown triggered another notification")
	}
	// 到了冷却时间只剩 steady 离线，重复通知一次；之后 flapping 再掉线算新的。
	notified = nextNotifiedAgents(onlySteady, notified, true, durationCooldown, start.Add(durationCooldown))
	if len(notified) != 1 {
		t.Fatalf("expired records were kept: %v", notified)
	}
	if !hasNewlyOfflineAgent(both, notified, durationCooldown, start.Add(durationCooldown+time.Minute)) {
		t.Fatal("an agent that dropped after the cooldown was not reported")
	}
}

func (f *durationAlert) queuedAttempt(availableAt float64) int64 {
	f.t.Helper()
	execution, attempt := snowflake.GenID(), snowflake.GenID()
	f.exec(`INSERT INTO shared.job_execution(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,definition_snapshot)
		VALUES($1,$2,$3,$4,'secret-job','机密任务','manual',$5,'queued','{"handlerType":"http"}')`, execution, f.tenant.id, execution+1, f.environment, fmt.Sprint(execution))
	f.exec(`INSERT INTO shared.job_execution_attempt(id,tenant_id,execution_id,shard_id,attempt_no,status,available_at)
		VALUES($1,$2,$3,$4,1,'queued',$5)`, attempt, f.tenant.id, execution, execution+2, f.at(availableAt))
	return attempt
}

// 任务排队过久：等着重试的不算；通知写明原因，不写任务名称；不再排队后通知恢复。
func TestJobQueueWaitAlertPostgres(t *testing.T) {
	f := newDurationAlert(t, monitorJobQueueMetric, 600)
	f.evaluate(0, 0)
	f.expect("没有排队", 0, 0)
	oldest := f.queuedAttempt(0)
	stuck := f.queuedAttempt(5)
	f.queuedAttempt(60)
	f.evaluate(1, 9)
	f.expect("排队不到 600 秒", 0, 0)
	f.evaluate(10, 10)
	f.expect("排队满 600 秒", 1, 0)
	if got := f.summary(); got != "2 个任务在排队，其中 1 个没有能接的在线 Agent，最久的已等 10 分钟（运行环境 生产）" {
		t.Fatalf("summary = %q", got)
	}
	f.deliver()

	// 有 Agent 能接最久的那个了，另一个要的标签没有 Agent 有：优先写没有 Agent 能接的，不写在等名额。
	f.exec(`INSERT INTO shared.agent_configuration(id,tenant_id,runtime_environment_id,agent_type) VALUES($1,$2,$3,'task')`, snowflake.GenID(), f.tenant.id, f.environment)
	node := f.node("busy", "online", 11)
	f.exec(`UPDATE shared.agent_node SET capabilities='["http"]' WHERE tenant_id=$1 AND id=$2`, f.tenant.id, node)
	f.exec(`UPDATE shared.job_execution e SET definition_snapshot='{"handlerType":"http","agentSelector":{"gpu":"yes"}}' FROM shared.job_execution_attempt a
		WHERE e.tenant_id=$1 AND a.tenant_id=e.tenant_id AND a.execution_id=e.id AND a.id=$2`, f.tenant.id, stuck)
	f.evaluate(11, 11)
	if got := f.summary(); got != "2 个任务在排队，最久的已等 11 分钟（运行环境 生产）：有能接的 Agent，在等空闲名额或前一次执行结束" {
		t.Fatalf("a task that has not reached the threshold took over the summary: %q", got)
	}
	for minute := 12; minute <= 15; minute++ {
		f.heartbeat(node, float64(minute))
		f.evaluate(minute, minute)
	}
	if got := f.summary(); got != "2 个任务在排队，其中 1 个没有能接的在线 Agent，最久的已等 10 分钟（运行环境 生产）" {
		t.Fatalf("summary = %q", got)
	}

	f.exec("UPDATE shared.job_execution_attempt SET status='running' WHERE tenant_id=$1 AND id=$2", f.tenant.id, oldest)
	f.exec("UPDATE shared.job_execution_attempt SET status='cancelled' WHERE tenant_id=$1 AND id=$2", f.tenant.id, stuck)
	f.evaluate(16, 16)
	f.expect("都不再排队", 1, 1)
}

// 告警还没发出去就恢复了：取消排队的告警，也不发恢复。静默期内恢复、管理员手动解决的都不发。
func TestRecoveryIsOnlyAnnouncedAfterAnAlertWasSentPostgres(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(f *durationAlert)
		want    int
	}{
		{"告警已发出", func(f *durationAlert) { f.deliver() }, 1},
		{"告警还在排队", func(*durationAlert) {}, 0},
		{"静默期内", func(f *durationAlert) {
			f.deliver()
			f.exec("UPDATE shared.monitor_alert_rule SET silenced_until=$2 WHERE tenant_id=$1", f.tenant.id, f.at(60))
		}, 0},
		{"管理员已手动解决", func(f *durationAlert) {
			f.deliver()
			id, _, _ := ruleIncident(f.t, f.tenant.id, f.rule)
			if err := Default().AlertIncidentResolve(f.tenant.ctx, id); err != nil {
				f.t.Fatal(err)
			}
		}, 0},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			f := newDurationAlert(t, monitorAgentOfflineMetric, 180)
			node := f.node("agent", "offline", -60)
			f.evaluate(0, 3)
			f.expect("离线", 1, 0)

			item.prepare(f)
			f.heartbeat(node, 4)
			f.evaluate(4, 4)

			if got := f.count("resolved", "queued"); got != item.want {
				t.Fatalf("resolved deliveries = %d, want %d", got, item.want)
			}
			if queued := f.count("firing", "queued"); queued != 0 {
				t.Fatalf("%d alerts are still queued after the recovery", queued)
			}
		})
	}
}

// 恢复通知送到收件箱时，正文写持续时间和恢复前的摘要。
func TestRecoveryNoticeReachesTheInboxPostgres(t *testing.T) {
	f := newDurationAlert(t, monitorAgentOfflineMetric, 180)
	node := f.node("agent", "offline", -60)
	f.evaluate(0, 3)
	f.deliver()
	f.evaluate(4, 9)
	f.heartbeat(node, 10)
	f.evaluate(10, 10)
	f.expect("恢复", 1, 1)

	if err := processTenantAlertDeliveries(context.Background(), f.tenant.id, time.Now, deliverMonitorAlert); err != nil {
		t.Fatal(err)
	}

	row, err := g.DB().GetOne(context.Background(), "SELECT title,content,text_params FROM shared.admin_notice WHERE tenant_id=$1 AND title=$2", f.tenant.id, monitorAlertResolvedTitleKey)
	if err != nil || row.IsEmpty() {
		t.Fatalf("no recovery notice in the inbox: %v", err)
	}
	content := i18n.Text(i18n.ZhCN, row["content"].String(), i18n.DecodeParams(row["text_params"].String()))
	if !strings.HasPrefix(content, "已恢复，持续了 7 分钟。恢复前：1 个 Agent 离线：agent（生产，") {
		t.Fatalf("content = %q", content)
	}
}

// 触发告警的 Server 节点停止上报时指标也会不再命中，这不是恢复：关闭事件，写明原因，不通知恢复。
func TestVanishedServerNodeIsNotARecoveryPostgres(t *testing.T) {
	f := newDurationAlert(t, monitorAgentOfflineMetric, 180)
	f.exec("UPDATE shared.monitor_alert_rule SET metric='host.cpu_percent', threshold=90, window_minutes=5 WHERE tenant_id=$1", f.tenant.id)
	hosts := testHostNodes(t, "vanish", 2)
	insertNodeSamples(t, []nodeSample{{hosts[0], 0, f.at(0), true, 99, 1}, {hosts[1], 1, f.at(0), true, 10, 1}, {hosts[1], 1, f.at(7), true, 10, 1}})
	f.evaluate(1, 1)
	f.expect("CPU 超过阈值", 1, 0)
	f.deliver()

	f.evaluate(8, 8)

	f.expect("那台停止上报", 1, 0)
	if _, status, _ := ruleIncident(t, f.tenant.id, f.rule); status != "resolved" {
		t.Fatalf("incident = %s, want resolved", status)
	}
	if got := f.summary(); !strings.HasPrefix(got, "节点 "+hosts[0]+" 已停止上报，告警已关闭。") {
		t.Fatalf("summary = %q", got)
	}
}

// 没有离线、没有排队时值是 0：「小于」或阈值 0 会一直命中，保存时就拦下。
func TestDurationRulesOnlyAcceptGreaterThanAPositiveThresholdPostgres(t *testing.T) {
	tenant := newMonitorAlertTenant(t)
	for _, item := range []struct {
		comparator string
		threshold  float64
		ok         bool
	}{{">", 180, true}, {">=", 1, true}, {">=", 0, false}, {">", -1, false}, {"<", 180, false}, {"=", 180, false}, {"!=", 180, false}} {
		input := monitorAlertRuleInput(fmt.Sprintf("时长 %s %v", item.comparator, item.threshold), "inbox", fmt.Sprint(tenant.user))
		input.Metric, input.Comparator, input.Threshold = monitorJobQueueMetric, item.comparator, item.threshold

		_, err := Default().AlertRuleCreate(tenant.ctx, input)

		if message, _ := inputerror.Message(err); (err == nil) != item.ok || (!item.ok && message.Key != "monitor.duration_rule_invalid") {
			t.Errorf("%s %v: %v", item.comparator, item.threshold, err)
		}
	}
}

func TestObservedSinceRestartsAfterAMissedStretch(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	since := now.Add(-time.Hour)
	rule := func(lastEvaluated time.Duration) entity.MonitorAlertRule {
		return entity.MonitorAlertRule{ObservedSince: gtime.NewFromTime(since), LastEvaluatedAt: gtime.NewFromTime(now.Add(-lastEvaluated))}
	}
	if got := monitorObservedSince(rule(3*time.Minute), now); !got.Equal(since) {
		t.Errorf("a 3-minute gap restarted the clock at %s", got)
	}
	if got := monitorObservedSince(rule(3*time.Minute+time.Second), now); !got.Equal(now) {
		t.Errorf("a longer gap kept the clock at %s", got)
	}
	if got := monitorObservedSince(entity.MonitorAlertRule{}, now); !got.Equal(now) {
		t.Errorf("a new rule started the clock at %s", got)
	}
}
