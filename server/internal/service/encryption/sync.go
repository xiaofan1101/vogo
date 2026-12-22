package encryption

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/clusterevent"
	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
)

const (
	// syncChannel 是同步本地主密钥用的节点间通知频道。消息里只有用目标进程封装公钥加密过的主密钥，Redis 不保存消息。
	syncChannel = "vogo:encryption:master-key-sync"

	syncKindRelay   = "relay"
	syncKindDeliver = "deliver"
	syncKindResult  = "result"
)

// syncWaitTimeout 是页面等各目标节点回报的上限（拟，与 KMS 单次调用超时一致）；到时没回报的显示「未确认」。测试改短。
var syncWaitTimeout = 10 * time.Second

// 同步结果：已同步、本来就有、失败、未确认（等待超时，以节点下次上报为准）。
const (
	SyncSynced      = "synced"
	SyncAlready     = "already"
	SyncFailed      = "failed"
	SyncUnconfirmed = "unconfirmed"
)

// 失败原因编码，由处理请求的节点翻译成提示。
const (
	syncReasonOffline       = "offline"
	syncReasonNoPublicKey   = "no_public_key"
	syncReasonSourceMissing = "source_missing"
	syncReasonNotRegistered = "not_registered"
	syncReasonDecryptFailed = "decrypt_failed"
	syncReasonMismatch      = "fingerprint_mismatch"
	syncReasonWriteFailed   = "write_failed"
	syncReasonCheckFailed   = "check_failed"
	syncReasonUntrusted     = "untrusted_node"
	syncReasonNoHolder      = "no_holder"
)

// syncMessageKeys 把结果和失败原因编码对到提示文案（写成字面量，文案检查才认得出用到了哪些键）。
var syncMessageKeys = map[string]string{
	SyncSynced:              "encryption.sync_result_synced",
	SyncAlready:             "encryption.sync_result_already",
	SyncUnconfirmed:         "encryption.sync_result_unconfirmed",
	syncReasonOffline:       "encryption.sync_failed_offline",
	syncReasonNoPublicKey:   "encryption.sync_failed_no_public_key",
	syncReasonSourceMissing: "encryption.sync_failed_source_missing",
	syncReasonNotRegistered: "encryption.sync_failed_not_registered",
	syncReasonDecryptFailed: "encryption.sync_failed_decrypt",
	syncReasonMismatch:      "encryption.sync_failed_fingerprint_mismatch",
	syncReasonWriteFailed:   "encryption.sync_failed_write",
	syncReasonCheckFailed:   "encryption.sync_failed_check",
	syncReasonUntrusted:     "encryption.sync_failed_untrusted",
	syncReasonNoHolder:      "encryption.sync_failed_no_holder",
}

// syncTarget 是一个目标 Server 进程（节点号加实例标识）。
type syncTarget struct {
	NodeID     int64  `json:"nodeId"`
	InstanceID string `json:"instanceId"`
}

// syncNodeResult 是一个目标进程的同步结果。
type syncNodeResult struct {
	Target syncTarget `json:"target"`
	Status string     `json:"status"`
	Reason string     `json:"reason,omitempty"`
}

// syncMessage 是同步频道里的一条消息（发送时整条签名，见 sync_auth.go）：
//   - relay：处理请求的节点自己没有这把主密钥，请 SourceNodeID 那个节点代发给 Targets；
//   - deliver：发给 Target 的那份加密主密钥；
//   - result：一个目标进程的结果。
//
// relay 里只有目标的节点号和实例标识：发送方从 Server 节点表读目标的封装公钥，不信消息里给的公钥。
type syncMessage struct {
	Kind         string          `json:"kind"`
	RequestID    string          `json:"requestId"`
	Fingerprint  string          `json:"fingerprint"`
	SourceNodeID int64           `json:"sourceNodeId,omitempty"`
	Targets      []syncTarget    `json:"targets,omitempty"`
	Target       *syncTarget     `json:"target,omitempty"`
	GeneratedAt  string          `json:"generatedAt,omitempty"`
	Sealed       *sealedKey      `json:"sealed,omitempty"`
	Result       *syncNodeResult `json:"result,omitempty"`
}

// SyncInput 是手动把本地主密钥同步到缺少的 Server 节点：All 为 true 时补齐每台在线节点，否则只补 NodeID 这一台。
// Password、Code 是当前账号的密码和两步验证码（开了两步验证才需要）。
type SyncInput struct {
	NodeID   int64
	All      bool
	Password string
	Code     string
}

// SyncResult 是一台目标节点上一把主密钥的同步结果：Name 是节点名加节点号，Message 已按请求的语言翻译。
type SyncResult struct {
	NodeID      int64
	Name        string
	Fingerprint string
	Status      string
	Message     string
}

// keySync 是一把主密钥的同步计划：缺它的目标节点，以及由谁来发（HasSource 为 false 表示没有在线节点持有它）。
type keySync struct {
	Fingerprint string
	Targets     []servernode.Node
	Source      servernode.Node
	HasSource   bool
}

// pendingSync 是已经发出、正在等目标回报的一把主密钥。
type pendingSync struct {
	plan      keySync
	requestID string
	waiter    chan syncNodeResult
}

// syncWaiters 是本进程正在等结果的同步请求：请求编号 → 结果通道。
var syncWaiters sync.Map

func startSyncListener(ctx context.Context) {
	go clusterevent.Subscribe(ctx, syncChannel, handleSyncMessage)
}

func handleSyncMessage(ctx context.Context, payload json.RawMessage) {
	message, err := openSyncMessage(ctx, payload)
	if err != nil {
		g.Log().Warningf(ctx, "丢弃签名不对的主密钥同步消息 error=%s", safelog.DiagnosticError(err))
		return
	}
	if message.RequestID == "" {
		return
	}
	identity, ok := servernode.Current()
	if !ok {
		return
	}
	switch message.Kind {
	case syncKindRelay:
		if message.SourceNodeID == identity.NodeID {
			deliverToTargets(ctx, message.RequestID, message.Fingerprint, message.Targets)
		}
	case syncKindDeliver:
		if message.Target != nil && message.Target.NodeID == identity.NodeID && message.Target.InstanceID == identity.InstanceID {
			receiveSyncedKey(ctx, message)
		}
	case syncKindResult:
		if message.Result != nil {
			dispatchSyncResult(message.RequestID, *message.Result)
		}
	}
}

// SyncLocalKeys 把本地主密钥同步到缺少的在线 Server 节点：核对操作人后，对每台目标节点缺的每一把可同步的主密钥
// （当前、历史、后台生成过的），由持有它的节点用目标进程的封装公钥加密发送，目标进程解开、核对指纹后写进自己的主密钥目录。
// 最多等 syncWaitTimeout，返回每台目标节点上每把主密钥的结果；什么都不缺时返回空列表。
func SyncLocalKeys(ctx context.Context, in SyncInput) ([]SyncResult, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	if err := VerifyOperator(ctx, in.Password, in.Code); err != nil {
		return nil, err
	}
	nodes, err := servernode.OnlineNodes(ctx)
	if err != nil {
		return nil, err
	}
	if !in.All && !slices.ContainsFunc(nodes, func(node servernode.Node) bool { return node.NodeID == in.NodeID }) {
		return nil, inputerror.Invalid("encryption.sync_node_offline", i18n.Params{"node": in.NodeID})
	}
	fingerprints, err := syncableFingerprints(ctx)
	if err != nil {
		return nil, err
	}
	results := make([]SyncResult, 0)
	pending := make([]pendingSync, 0)
	defer func() {
		for _, item := range pending {
			syncWaiters.Delete(item.requestID)
		}
	}()
	for _, plan := range planNodeSync(ctx, nodes, fingerprints, in) {
		if !plan.HasSource {
			results = append(results, failAll(ctx, plan, syncReasonNoHolder)...)
			continue
		}
		pending = append(pending, startKeySync(ctx, plan))
	}
	deadline := time.Now().Add(syncWaitTimeout)
	for _, item := range pending {
		keyResults := collectSyncResults(ctx, item.waiter, item.plan, deadline)
		recordSync(ctx, item.plan.Fingerprint, item.requestID, keyResults)
		results = append(results, keyResults...)
	}
	return results, nil
}

// planNodeSync 对每把可同步的主密钥找出缺它的目标节点（All 时是全部在线节点，否则只看 NodeID 那一台）和发送方，
// 只留有目标的。
func planNodeSync(ctx context.Context, nodes []servernode.Node, fingerprints []string, in SyncInput) []keySync {
	plans := make([]keySync, 0, len(fingerprints))
	for _, fingerprint := range fingerprints {
		targets, source, hasSource := planSync(ctx, nodes, fingerprint)
		if !in.All {
			targets = slices.DeleteFunc(targets, func(node servernode.Node) bool { return node.NodeID != in.NodeID })
		}
		if len(targets) > 0 {
			plans = append(plans, keySync{Fingerprint: fingerprint, Targets: targets, Source: source, HasSource: hasSource})
		}
	}
	return plans
}

// startKeySync 把一把主密钥发给它的目标：发送方是本节点就自己发，否则请发送方代发。请求没发出去只打日志，照常等结果，
// 到时间显示「未确认」：前面的主密钥可能已经发出去了，这里报错返回会让它们没有操作日志和站内信；
// 而且发布报错时消息也可能已经到了 Redis，代发方会照样执行。
func startKeySync(ctx context.Context, plan keySync) pendingSync {
	requestID := newSyncRequestID()
	waiter := make(chan syncNodeResult, len(plan.Targets)*2)
	syncWaiters.Store(requestID, waiter)
	item := pendingSync{plan: plan, requestID: requestID, waiter: waiter}
	refs := make([]syncTarget, 0, len(plan.Targets))
	for _, node := range plan.Targets {
		refs = append(refs, syncTarget{NodeID: node.NodeID, InstanceID: node.InstanceID})
	}
	if plan.Source.IsCurrent() {
		deliverToTargets(ctx, requestID, plan.Fingerprint, refs)
		return item
	}
	if err := publishSync(ctx, syncMessage{Kind: syncKindRelay, RequestID: requestID, Fingerprint: plan.Fingerprint,
		SourceNodeID: plan.Source.NodeID, Targets: refs}); err != nil {
		g.Log().Warningf(ctx, "请持有节点代发本地主密钥失败 fingerprint=%s node=%d error=%s", plan.Fingerprint, plan.Source.NodeID, safelog.DiagnosticError(err))
	}
	return item
}

// failAll 把一把主密钥在全部目标上记为失败。
func failAll(ctx context.Context, plan keySync, reason string) []SyncResult {
	results := make([]SyncResult, 0, len(plan.Targets))
	for _, node := range plan.Targets {
		results = append(results, syncResult(ctx, node, plan.Fingerprint, syncNodeResult{Status: SyncFailed, Reason: reason}))
	}
	return results
}

// planSync 找出缺这把主密钥的在线节点，以及由谁来发：本节点有就自己发，否则找一个持有它的在线节点代发。
// 本节点是否持有按本机目录判断，别的节点按上报的判断。
func planSync(ctx context.Context, nodes []servernode.Node, fingerprint string) (targets []servernode.Node, source servernode.Node, hasSource bool) {
	for _, node := range nodes {
		holds := node.HoldsMasterKey(fingerprint)
		if node.IsCurrent() {
			holds = envelope.HasLocalKey(ctx, fingerprint)
		}
		switch {
		case !holds:
			targets = append(targets, node)
		case !hasSource || (node.IsCurrent() && !source.IsCurrent()):
			source, hasSource = node, true
		}
	}
	return targets, source, hasSource
}

// deliverToTargets 由持有主密钥的节点执行：只发登记过的主密钥，按 Server 节点表里每个目标进程的封装公钥加密后发出去；
// 公钥的签名不对（不是持有集群密钥的 Server 进程登记的）就不发。
func deliverToTargets(ctx context.Context, requestID, fingerprint string, refs []syncTarget) {
	if accepted, err := acceptedFingerprint(ctx, fingerprint); err != nil || !accepted {
		for _, ref := range refs {
			publishSyncResult(ctx, requestID, syncNodeResult{Target: ref, Status: SyncFailed, Reason: syncReasonNotRegistered})
		}
		return
	}
	key, local, ok := envelope.ExportLocalKey(ctx, fingerprint)
	if !ok {
		for _, ref := range refs {
			publishSyncResult(ctx, requestID, syncNodeResult{Target: ref, Status: SyncFailed, Reason: syncReasonSourceMissing})
		}
		return
	}
	defer clear(key)
	nodes, err := servernode.OnlineNodes(ctx)
	if err != nil {
		g.Log().Warningf(ctx, "同步本地主密钥时读取 Server 节点失败 error=%s", safelog.DiagnosticError(err))
	}
	byID := make(map[int64]servernode.Node, len(nodes))
	for _, node := range nodes {
		byID[node.NodeID] = node
	}
	generatedAt := ""
	if !local.GeneratedAt.IsZero() {
		generatedAt = local.GeneratedAt.UTC().Format(time.RFC3339)
	}
	for _, ref := range refs {
		node, online := byID[ref.NodeID]
		if !online || node.InstanceID != ref.InstanceID {
			publishSyncResult(ctx, requestID, syncNodeResult{Target: ref, Status: SyncFailed, Reason: syncReasonOffline})
			continue
		}
		if !trustedSyncKey(ctx, node) {
			g.Log().Warningf(ctx, "同步公钥签名不对，不发主密钥 node=%d instance=%s", node.NodeID, node.InstanceID)
			publishSyncResult(ctx, requestID, syncNodeResult{Target: ref, Status: SyncFailed, Reason: syncReasonUntrusted})
			continue
		}
		sealed, err := sealForNode(node.SyncPublicKey, key, syncBinding{RequestID: requestID, NodeID: node.NodeID,
			InstanceID: node.InstanceID, Fingerprint: fingerprint})
		if err != nil {
			publishSyncResult(ctx, requestID, syncNodeResult{Target: ref, Status: SyncFailed, Reason: syncReasonNoPublicKey})
			continue
		}
		target := ref
		if err := publishSync(ctx, syncMessage{Kind: syncKindDeliver, RequestID: requestID, Fingerprint: fingerprint,
			Target: &target, GeneratedAt: generatedAt, Sealed: &sealed}); err != nil {
			g.Log().Warningf(ctx, "发送同步的本地主密钥失败 node=%d error=%s", ref.NodeID, safelog.DiagnosticError(err))
		}
	}
}

// receiveSyncedKey 由目标进程执行：只接受登记过的主密钥（或当前、历史主密钥），解开后核对指纹，写进本节点的主密钥目录。
func receiveSyncedKey(ctx context.Context, message syncMessage) {
	identity, _ := servernode.Current()
	self := syncTarget{NodeID: identity.NodeID, InstanceID: identity.InstanceID}
	status, reason := storeSyncedKey(ctx, message, self)
	publishSyncResult(ctx, message.RequestID, syncNodeResult{Target: self, Status: status, Reason: reason})
}

func storeSyncedKey(ctx context.Context, message syncMessage, self syncTarget) (string, string) {
	fingerprint := message.Fingerprint
	accepted, err := acceptedFingerprint(ctx, fingerprint)
	if err != nil {
		g.Log().Warningf(ctx, "核对同步来的本地主密钥失败 fingerprint=%s error=%s", fingerprint, safelog.DiagnosticError(err))
		return SyncFailed, syncReasonCheckFailed
	}
	if !accepted {
		g.Log().Warningf(ctx, "拒绝没有登记的本地主密钥 fingerprint=%s", fingerprint)
		return SyncFailed, syncReasonNotRegistered
	}
	if envelope.HasLocalKey(ctx, fingerprint) {
		return SyncAlready, ""
	}
	privateKey, err := syncPrivateKey()
	if err != nil || message.Sealed == nil {
		return SyncFailed, syncReasonDecryptFailed
	}
	key, err := openForNode(privateKey, *message.Sealed, syncBinding{RequestID: message.RequestID, NodeID: self.NodeID,
		InstanceID: self.InstanceID, Fingerprint: fingerprint})
	if err != nil {
		return SyncFailed, syncReasonDecryptFailed
	}
	defer clear(key)
	if envelope.Fingerprint(key) != fingerprint {
		return SyncFailed, syncReasonMismatch
	}
	generatedAt, err := time.Parse(time.RFC3339, message.GeneratedAt)
	if err != nil {
		generatedAt = time.Now().UTC().Truncate(time.Second)
	}
	if _, err := envelope.SaveLocalKey(base64.StdEncoding.EncodeToString(key), generatedAt); err != nil {
		g.Log().Errorf(ctx, "写入同步来的本地主密钥失败 fingerprint=%s dir=%s error=%s", fingerprint, envelope.LocalKeyDir(), safelog.DiagnosticError(err))
		return SyncFailed, syncReasonWriteFailed
	}
	report(ctx)
	g.Log().Infof(ctx, "已从其他 Server 节点同步本地主密钥 fingerprint=%s", fingerprint)
	return SyncSynced, ""
}

// acceptedFingerprint 判断一把本地主密钥能不能同步：后台生成时登记过，或是当前、历史主密钥。
func acceptedFingerprint(ctx context.Context, fingerprint string) (bool, error) {
	fingerprints, err := syncableFingerprints(ctx)
	if err != nil {
		return false, err
	}
	return slices.Contains(fingerprints, fingerprint), nil
}

// syncableFingerprints 是可以同步的本地主密钥：当前、历史，以及后台生成时登记过的；按这个顺序，不重复。
func syncableFingerprints(ctx context.Context) ([]string, error) {
	settings, err := loadSettings(ctx)
	if err != nil {
		return nil, err
	}
	records, err := loadLocalKeyRecords(ctx)
	if err != nil {
		return nil, err
	}
	fingerprints := make([]string, 0, len(settings.History)+len(records)+1)
	add := func(fingerprint string) {
		if !slices.Contains(fingerprints, fingerprint) {
			fingerprints = append(fingerprints, fingerprint)
		}
	}
	if current := settings.Current; current != nil && current.Mode == envelope.ModeLocal {
		add(current.Fingerprint)
	}
	for _, config := range settings.History {
		if config.Mode == envelope.ModeLocal {
			add(config.Fingerprint)
		}
	}
	for _, record := range records {
		add(record.Fingerprint)
	}
	return fingerprints, nil
}

// publishSyncResult 把一个目标的结果交给本进程里等它的请求，并发给别的节点（订阅端跳过自己发的，所以本进程要先交一次）。
func publishSyncResult(ctx context.Context, requestID string, result syncNodeResult) {
	dispatchSyncResult(requestID, result)
	if err := publishSync(ctx, syncMessage{Kind: syncKindResult, RequestID: requestID, Result: &result}); err != nil {
		g.Log().Warningf(ctx, "发送主密钥同步结果失败 error=%s", safelog.DiagnosticError(err))
	}
}

func dispatchSyncResult(requestID string, result syncNodeResult) {
	if waiter, ok := syncWaiters.Load(requestID); ok {
		select {
		case waiter.(chan syncNodeResult) <- result:
		default:
		}
	}
}

// collectSyncResults 等一把主密钥各目标的结果，最多等到 deadline；没回报的记为未确认。
func collectSyncResults(ctx context.Context, waiter chan syncNodeResult, plan keySync, deadline time.Time) []SyncResult {
	targets := plan.Targets
	pending := make(map[int64]servernode.Node, len(targets))
	for _, node := range targets {
		pending[node.NodeID] = node
	}
	received := make(map[int64]syncNodeResult, len(targets))
	timer := time.NewTimer(max(time.Until(deadline), 0))
	defer timer.Stop()
	for len(pending) > 0 {
		select {
		case result := <-waiter:
			if node, ok := pending[result.Target.NodeID]; ok && node.InstanceID == result.Target.InstanceID {
				received[node.NodeID] = result
				delete(pending, node.NodeID)
			}
		case <-timer.C:
			pending = nil
		case <-ctx.Done():
			pending = nil
		}
	}
	results := make([]SyncResult, 0, len(targets))
	for _, node := range targets {
		result, ok := received[node.NodeID]
		if !ok {
			result = syncNodeResult{Status: SyncUnconfirmed}
		}
		results = append(results, syncResult(ctx, node, plan.Fingerprint, result))
	}
	return results
}

func syncResult(ctx context.Context, node servernode.Node, fingerprint string, result syncNodeResult) SyncResult {
	return SyncResult{NodeID: node.NodeID, Name: node.Label(), Fingerprint: fingerprint, Status: result.Status,
		Message: i18n.T(ctx, syncMessageKey(result), nil)}
}

func syncMessageKey(result syncNodeResult) string {
	if result.Status == SyncFailed {
		if key, ok := syncMessageKeys[result.Reason]; ok {
			return key
		}
		return syncMessageKeys[syncReasonCheckFailed]
	}
	return syncMessageKeys[result.Status]
}

func newSyncRequestID() string {
	raw := make([]byte, 16)
	// crypto/rand.Read 不会返回错误（取不到随机数时进程直接退出）。
	_, _ = rand.Read(raw)
	return hex.EncodeToString(raw)
}

// recordSync 记操作日志，并给全部平台管理员发站内信：主密钥被复制到了哪些节点。
func recordSync(ctx context.Context, fingerprint, requestID string, results []SyncResult) {
	view := make([]map[string]any, 0, len(results))
	synced := make([]string, 0, len(results))
	for _, result := range results {
		view = append(view, map[string]any{"nodeId": result.NodeID, "node": result.Name, "status": result.Status})
		if result.Status == SyncSynced {
			synced = append(synced, result.Name)
		}
	}
	operlog.Record(ctx, "encryption_settings", "sync_local_key", fingerprint, nil, map[string]any{"fingerprint": fingerprint, "results": view})
	if len(synced) > 0 {
		notifyLocalKeySynced(ctx, fingerprint, requestID, strings.Join(synced, ", "), bizctx.Username(ctx))
	}
}
