package encryption

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/observability"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
	"vogo/internal/library/tenancy"
	"vogo/internal/service/notification/inbox"
	systemguard "vogo/internal/service/system/guard"
)

const alertThreshold = 2

var (
	probeRequested = make(chan struct{}, 1)
	lastProbe      atomic.Pointer[envelope.ProbeResult]
	readinessPeers atomic.Pointer[[]servernode.Node]
)

// 与租约心跳一样，每个实例单独执行。请求中的强制校验不计入定时告警。
func runProbes(ctx context.Context) {
	ticker := time.NewTicker(envelope.ProbeInterval)
	defer ticker.Stop()
	var incident probeIncident
	for {
		p, cause := envelope.ProbeWithCause(ctx)
		if ctx.Err() != nil {
			return
		}
		rememberProbe(ctx, p, cause)
		observability.RecordEncryptionProbe(p)
		if err := servernode.ReportMasterKeyProbe(ctx, p); err != nil {
			g.Log().Errorf(ctx, "上报主密钥探测失败 error=%s", safelog.DiagnosticError(err))
		}
		refreshReadinessPeers(ctx)
		if id, ok := servernode.Current(); ok {
			incident.observe(ctx, id, p)
		}
		select {
		case <-ctx.Done():
			return
		case <-probeRequested:
		case <-ticker.C:
		}
	}
}

// 配置读取失败时仅在就绪判断中沿用最近已知的标识，不把它当成本轮读到的配置上报。
func rememberProbe(ctx context.Context, p envelope.ProbeResult, cause error) {
	previous := lastProbe.Load()
	// 连续相同故障只在首次记录诊断详情。每轮的结构化监控事件仍由 observe 记录。
	if p.Status == envelope.ProbeFail && (previous == nil || previous.Status != p.Status || previous.Check != p.Check || previous.Reason != p.Reason) {
		p.WarnFailure(ctx, cause)
	}
	if p.Status == envelope.ProbeFail && p.Check == "config" && p.Ref == "" {
		if previous != nil {
			p.Ref = previous.Ref
		}
	}
	lastProbe.Store(&p)
}

// 节点租约会在两轮探测间变化。心跳刷新在线节点，健康检查只读内存。
func refreshReadinessPeers(ctx context.Context) {
	nodes, err := servernode.OnlineNodes(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "读取主密钥探测节点失败 error=%s", safelog.DiagnosticError(err))
		return
	}
	readinessPeers.Store(&nodes)
}

type probeIncident struct {
	failures, successes int
	started             time.Time
	check               string
	active, notified    bool
}

func (a *probeIncident) observe(ctx context.Context, id servernode.Identity, p envelope.ProbeResult) {
	switch p.Status {
	case envelope.ProbeUnconfigured:
		*a = probeIncident{}
		return
	case envelope.ProbeFail:
		if a.started.IsZero() {
			a.started = p.At
		}
		a.successes = 0
		a.failures++
		a.check = p.Check
		g.Log().Error(ctx, probeEvent(id.NodeID, p.Status, p.Check, p.Reason, a.failures))
		if a.failures >= alertThreshold {
			a.active = true
		}
		if !a.active || a.notified {
			return
		}
	case envelope.ProbeOK:
		if !a.active {
			*a = probeIncident{}
			return
		}
		a.failures = 0
		a.successes++
		if a.successes < alertThreshold {
			return
		}
		// 监控不能依赖站内信。只在跨过恢复门槛时写一次，投递重试不重复记日志。
		if a.successes == alertThreshold {
			g.Log().Info(ctx, probeEvent(id.NodeID, p.Status, a.check, "recovered", a.successes))
		}
	default:
		return
	}
	if err := notifyProbe(ctx, id, a.started, p.At, a.check, p.Status); err != nil {
		g.Log().Warningf(ctx, "投递主密钥探测通知失败 node=%d error=%s", id.NodeID, safelog.DiagnosticError(err))
		return // 保留事件起点，下一轮仍符合条件时按同一来源键重试
	}
	if p.Status == envelope.ProbeOK {
		*a = probeIncident{}
	} else {
		a.notified = true
	}
}

// GoFrame 的 JSON 日志处理器会把对象字段合并进本条日志，方便采集端按字段筛选。
func probeEvent(node int64, status, check, reason string, consecutive int) string {
	return gjson.MustEncodeString(g.Map{"event": "encryption.probe", "node": node, "status": status, "check": check, "reason": reason, "consecutive": consecutive})
}

func notifyProbe(ctx context.Context, id servernode.Identity, started, at time.Time, check, status string) error {
	event := "inbox.encryption_probe_failed"
	if status == envelope.ProbeOK {
		event = "inbox.encryption_probe_recovered"
	}
	host, _ := os.Hostname()
	text := inbox.SystemText{TitleKey: event + "_title", ContentKey: event + "_content", Params: i18n.Params{
		"node": fmt.Sprintf("%s #%d", host, id.NodeID), "time": at.UTC().Format(time.RFC3339), "check": i18n.M("encryption.probe_" + check),
	}}
	// 实例标识可能很长，摘要限制来源键长度。恢复消息和故障消息分别去重。
	digest := sha256.Sum256([]byte(id.InstanceID))
	return tenancy.Service().WithNewTenantContext(ctx, consts.DefaultTenantId, func(ctx context.Context, tx gdb.TX) error {
		admins, err := systemguard.TenantAdminUserIdsTx(ctx, tx, consts.DefaultTenantId)
		if err != nil {
			return err
		}
		for _, admin := range admins {
			source := fmt.Sprintf("encryption:probe:%x:%d:%s:%d", digest[:16], started.UnixNano(), status, admin)
			if _, err := inbox.RecordSystemOnceTx(ctx, tx, consts.DefaultTenantId, "system", source, admin, text); err != nil {
				return err
			}
		}
		return nil
	})
}

// NodeProbe 只暴露固定状态、检查项及原因，不返回节点配置或 SDK 报错。
type NodeProbe struct {
	NodeID                      int64
	Name, Status, Check, Reason string
	At                          time.Time
}

func nodeProbes(ref string, nodes []servernode.Node) []NodeProbe {
	out := make([]NodeProbe, 0, len(nodes))
	for _, n := range nodes {
		if !n.Online {
			continue
		}
		p := n.Probe
		row := NodeProbe{NodeID: n.NodeID, Name: n.Label(), At: p.At, Status: n.ProbeState(ref)}
		if row.Status == envelope.ProbeFail {
			row.Check = p.Check
			row.Reason = p.Reason
		}
		out = append(out, row)
	}
	return out
}

// Diagnosis 是本机只读检查结果，不能直接返回给 HTTP 客户端。
type Diagnosis struct {
	Mode  string
	Local envelope.ProbeResult
	Nodes []NodeProbe
}

// Diagnose 只读平台配置和在线节点，不启动节点服务。配置解码失败归入探测，连接失败则命令无法运行。
func Diagnose(ctx context.Context) (Diagnosis, error) {
	p, err := envelope.ProbeWithLoader(ctx, loadSettings)
	out := Diagnosis{Local: p}
	// 只有加载配置时的连接错误表示命令无法运行。密钥操作的错误只通过固定原因编码报告。
	if err != nil && p.Check == "config" {
		var syntax *json.SyntaxError
		var mismatch *json.UnmarshalTypeError
		if !errors.As(err, &syntax) && !errors.As(err, &mismatch) {
			return out, err
		}
	}
	if err != nil {
		p.WarnFailure(ctx, err)
	}
	if p.Ref != "" {
		out.Mode = envelope.ModeKMS
		if strings.HasPrefix(p.Ref, envelope.ModeLocal+":") {
			out.Mode = envelope.ModeLocal
		}
	}
	nodes, err := servernode.OnlineNodes(ctx)
	if err != nil {
		return out, err
	}
	out.Nodes = nodeProbes(p.Ref, nodes)
	return out, nil
}
