package encryption

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/glog"

	"vogo/internal/consts"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/servernode"
	"vogo/internal/library/tenancy"
	systemconfig "vogo/internal/service/system/config"
	systemguard "vogo/internal/service/system/guard"
)

func TestProbeClusterGateAndReadinessPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	available := envelope.UseProbeKeyForTest(t)
	ok := envelope.Probe(ctx)
	if ok.Status != "ok" {
		t.Fatal(ok)
	}
	oldLocal, oldPeers := lastProbe.Load(), readinessPeers.Load()
	t.Cleanup(func() { lastProbe.Store(oldLocal); readinessPeers.Store(oldPeers) })
	id := servernode.Identity{NodeID: 1018, InstanceID: "probe-local"}
	servernode.Set(id)
	onlineServerNode(t, int(id.NodeID), id.InstanceID)
	onlineServerNode(t, 1019, "probe-peer")
	// 启动和保存配置后的触发均应立即写本实例的节点行，不必等到下一分钟。
	select {
	case <-probeRequested:
	default:
	}
	worker, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); runProbes(worker) }()
	stop := func() { cancel(); <-done }
	defer stop()
	awaitStatus := func(want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			nodes, err := servernode.OnlineNodes(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range nodes {
				if n.IsCurrent() && n.ProbeState(ok.Ref) == want {
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for local report %s", want)
	}
	awaitStatus("ok")
	available(false)
	probeRequested <- struct{}{}
	awaitStatus("fail")
	available(true)
	probeRequested <- struct{}{}
	awaitStatus("ok")
	stop()
	update := func(p envelope.ProbeResult, live bool) {
		t.Helper()
		lease := time.Now().Add(time.Minute)
		if !live {
			lease = time.Now().Add(-time.Minute)
		}
		_, err := g.DB().Exec(ctx, "UPDATE public.server_node SET master_key_probe=$1::jsonb,master_key_probed_at=$2,lease_until=$3 WHERE node_id=1019", mustJSON(t, p), p.At, lease)
		if err != nil {
			t.Fatal(err)
		}
		refreshReadinessPeers(ctx)
	}
	gate := func(allow bool) {
		t.Helper()
		err := systemconfig.CheckMfaRequirement(ctx)
		if allow {
			if err != nil {
				t.Fatal(err)
			}
			return
		}
		if m, ok := inputerror.Message(err); !ok || m.Key != "auth.mfa_not_supported" {
			t.Fatalf("did not block MFA: %v", err)
		}
	}
	gate(false) // 刚刚上线，未上报。
	failed := ok
	failed.Status, failed.Check, failed.Reason = "fail", "unwrap", "kms_denied"
	lastProbe.Store(&failed)
	update(failed, true)
	gate(false)
	if err := MasterKeyReadiness(ctx); err != nil {
		t.Fatal("all nodes unavailable must not drain the cluster")
	}
	update(ok, true)
	gate(true)
	if MasterKeyReadiness(ctx) == nil {
		t.Fatal("another instance can serve requests")
	}
	rememberProbe(ctx, envelope.ProbeResult{Status: "fail", Check: "config", Reason: "config_unreadable", At: time.Now()}, nil)
	if MasterKeyReadiness(ctx) == nil {
		t.Fatal("config failure on a previously healthy node should drain")
	}
	stale := ok
	stale.At = time.Now().Add(-131 * time.Second)
	lastProbe.Store(&stale)
	if MasterKeyReadiness(ctx) == nil {
		t.Fatal("local report expired")
	}
	update(stale, true)
	gate(false)
	if MasterKeyReadiness(ctx) != nil {
		t.Fatal("expired peer was trusted")
	}
	other := ok
	other.Ref = "unknown"
	update(other, true)
	gate(false)
	update(failed, false)
	gate(true)
	if MasterKeyReadiness(ctx) != nil {
		t.Fatal("offline peer was trusted")
	}
	if _, err := g.DB().Exec(ctx, "UPDATE public.server_node SET instance_id='replacement' WHERE node_id=1018"); err != nil {
		t.Fatal(err)
	}
	if err := servernode.ReportMasterKeyProbe(ctx, failed); err == nil {
		t.Fatal("stale writer must not report as replacement")
	}
}

func TestProbeAlertsOnceAndRecoversPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	var admins []int64
	if err := tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		admins, err = systemguard.TenantAdminUserIdsTx(ctx, tx, consts.DefaultTenantId)
		return err
	}); err != nil || len(admins) == 0 {
		t.Fatalf("no platform administrators: %v", err)
	}
	var logs bytes.Buffer
	old := g.Log().GetConfig()
	g.Log().SetHandlers(glog.HandlerJson)
	g.Log().SetWriter(&logs)
	t.Cleanup(func() { g.Log().SetWriter(old.Writer); g.Log().SetHandlers(old.Handlers...) })
	start := time.Now().UTC()
	pattern := fmt.Sprintf("encryption:probe:%%:%d:%%", start.UnixNano())
	t.Cleanup(func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.admin_notice_recipient WHERE tenant_id='default' AND notice_id IN (SELECT id FROM shared.admin_notice WHERE tenant_id='default' AND source_key LIKE $1)", pattern)
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.admin_notice WHERE tenant_id='default' AND source_key LIKE $1", pattern)
	})
	id := servernode.Identity{NodeID: 1020, InstanceID: "probe-test"}
	a := probeIncident{}
	for i, want := range []int{0, 1, 1, 1, 2} {
		p := envelope.ProbeResult{Status: "fail", Check: "signing", Reason: "signing_unreadable", Ref: "private-ref", At: start.Add(time.Duration(i) * time.Minute)}
		if i >= 3 {
			p.Status = "ok"
			p.Check = ""
			p.Reason = ""
		}
		a.observe(ctx, id, p)
		if i == 2 {
			if err := notifyProbe(ctx, id, start, p.At, "signing", "fail"); err != nil {
				t.Fatal(err)
			}
		}
		rows, err := g.DB().GetAll(ctx, "SELECT r.user_id,n.title,n.text_params FROM shared.admin_notice n JOIN shared.admin_notice_recipient r ON n.tenant_id=r.tenant_id AND n.id=r.notice_id WHERE n.tenant_id='default' AND n.source_key LIKE $1", pattern)
		if err != nil || len(rows) != len(admins)*want {
			t.Fatalf("step %d recipients=%d want=%d err=%v", i, len(rows), len(admins)*want, err)
		}
		seen := map[int64]map[string]bool{}
		for _, r := range rows {
			uid := r["user_id"].Int64()
			if seen[uid] == nil {
				seen[uid] = map[string]bool{}
			}
			seen[uid][r["title"].String()] = true
			if strings.Contains(r["text_params"].String(), "private-ref") {
				t.Fatal("notice includes ref")
			}
		}
		for _, uid := range admins {
			if len(seen[uid]) != want {
				t.Fatal("missing notice")
			}
		}
	}
	var events []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(logs.Bytes()), []byte("\n")) {
		var entry map[string]any
		if err := json.Unmarshal(line, &entry); err != nil {
			t.Fatal(err)
		}
		if entry["event"] == "encryption.probe" {
			events = append(events, entry)
		}
	}
	if len(events) != 4 || strings.Contains(logs.String(), "private-ref") {
		t.Fatalf("unexpected probe events: %d", len(events))
	}
	for i, e := range events {
		status, reason, count := "fail", "signing_unreadable", i+1
		if i == 3 {
			status, reason, count = "ok", "recovered", 2
		}
		if e["status"] != status || e["check"] != "signing" || e["reason"] != reason || e["node"] != float64(id.NodeID) || e["consecutive"] != float64(count) {
			t.Fatalf("incorrect log fields for event %d", i)
		}
	}
}

func TestProbeMessages(t *testing.T) {
	for _, check := range envelope.ProbeChecks() {
		if !i18n.Has("encryption.probe_" + check) {
			t.Errorf("missing translation for check %s", check)
		}
	}
	for _, reason := range envelope.ProbeReasons() {
		if !i18n.Has("encryption.probe_reason_" + reason) {
			t.Errorf("missing translation for reason %s", reason)
		}
	}
}

// 站内信和监控是独立渠道。即使数据库不可用，仍应有一次恢复事件。
func TestProbeRecoveryLogSurvivesNoticeFailurePostgres(t *testing.T) {
	configureDB(t)
	ctx, cancel := context.WithCancel(platformRequest())
	cancel() // 让通知事务失败，不能写入站内信。
	var logs bytes.Buffer
	old := g.Log().GetConfig()
	g.Log().SetHandlers(glog.HandlerJson)
	g.Log().SetWriter(&logs)
	t.Cleanup(func() { g.Log().SetWriter(old.Writer); g.Log().SetHandlers(old.Handlers...) })
	var incident probeIncident
	id := servernode.Identity{NodeID: 1017, InstanceID: "probe-unavailable"}
	for _, status := range []string{"fail", "fail", "ok", "ok", "ok"} {
		p := envelope.ProbeResult{Status: status, At: time.Now().UTC()}
		if status == "fail" {
			p.Check, p.Reason = "config", "config_unreadable"
		}
		incident.observe(ctx, id, p)
	}
	if strings.Count(logs.String(), `"reason":"recovered"`) != 1 {
		t.Fatal("one recovery log is required even when notice delivery fails")
	}
}

func TestProbeReportUsesDatabaseClockPostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	id := servernode.Identity{NodeID: 1016, InstanceID: "skewed"}
	servernode.Set(id)
	onlineServerNode(t, int(id.NodeID), id.InstanceID)
	for _, skew := range []time.Duration{-time.Hour, time.Hour} {
		p := envelope.ProbeResult{Status: envelope.ProbeOK, Ref: "local:skew", At: time.Now().Add(skew)}
		if err := servernode.ReportMasterKeyProbe(ctx, p); err != nil {
			t.Fatal(err)
		}
		v, err := g.DB().GetValue(ctx, "SELECT abs(extract(epoch FROM master_key_probed_at - NOW())) < 10 FROM public.server_node WHERE node_id=$1", id.NodeID)
		if err != nil || !v.Bool() {
			t.Fatalf("node clock skew %v affected report time: %v", skew, err)
		}
	}
}

func TestReadinessBeforeFirstProbePostgres(t *testing.T) {
	configureDB(t)
	ctx := platformRequest()
	envelope.UseProbeKeyForTest(t)
	ok := envelope.Probe(ctx)
	if ok.Status != envelope.ProbeOK {
		t.Fatal(ok)
	}
	oldLocal, oldPeers := lastProbe.Load(), readinessPeers.Load()
	t.Cleanup(func() { lastProbe.Store(oldLocal); readinessPeers.Store(oldPeers) })
	servernode.Set(servernode.Identity{NodeID: 1014, InstanceID: "starting"})
	onlineServerNode(t, 1013, "healthy")
	for _, tc := range []struct {
		ref   string
		age   int
		ready bool
	}{
		{"unknown", 0, true},
		{ok.Ref, 131, true},
		{ok.Ref, 0, false},
	} {
		report := ok
		report.Ref = tc.ref
		_, err := g.DB().Exec(ctx, "UPDATE public.server_node SET master_key_probe=$1::jsonb, master_key_probed_at=NOW()-$2*interval '1 second' WHERE node_id=1013", mustJSON(t, report), tc.age)
		if err != nil {
			t.Fatal(err)
		}
		lastProbe.Store(nil)
		initializeReadiness(ctx)
		if got := MasterKeyReadiness(ctx) == nil; got != tc.ready {
			t.Errorf("startup readiness=%v, want %v (age %d)", got, tc.ready, tc.age)
		}
	}
	lastProbe.Store(&ok)
	if err := MasterKeyReadiness(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestProbeDiagnosticOnlyOnFailureChange(t *testing.T) {
	oldLocal, oldWriter := lastProbe.Load(), g.Log().GetWriter()
	var logs bytes.Buffer
	lastProbe.Store(nil)
	g.Log().SetWriter(&logs)
	t.Cleanup(func() { lastProbe.Store(oldLocal); g.Log().SetWriter(oldWriter) })

	observe := func(check, reason string) {
		t.Helper()
		p := envelope.ProbeResult{Status: envelope.ProbeFail, Check: check, Reason: reason, At: time.Now()}
		rememberProbe(t.Context(), p, fmt.Errorf("provider detail secretAccessKey=do-not-log"))
	}
	observe("wrap", "kms_error")
	observe("wrap", "kms_error")
	observe("wrap", "kms_denied")
	observe("unwrap", "kms_denied")
	rememberProbe(t.Context(), envelope.ProbeResult{Status: envelope.ProbeOK, At: time.Now()}, nil)
	observe("unwrap", "kms_denied")

	text := logs.String()
	if strings.Count(text, "provider detail") != 4 || strings.Contains(text, "do-not-log") ||
		strings.Count(text, "check=wrap reason=kms_error") != 1 || strings.Count(text, "check=wrap reason=kms_denied") != 1 ||
		strings.Count(text, "check=unwrap reason=kms_denied") != 2 {
		t.Fatal("diagnostics must be redacted and logged once on initial failure, check or reason change, and relapse")
	}
}
