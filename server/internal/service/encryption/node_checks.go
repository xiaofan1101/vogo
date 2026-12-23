package encryption

import (
	"context"
	"errors"
	"strings"
	"time"

	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/servernode"
)

// requireAllNodesHold 是换成某把本地主密钥前的检查：每个在线 Server 节点都要持有它，否则拒绝并列出缺的节点，
// 提示先在「Server中心 → Server节点」同步。处理请求的节点已在 normalizeMaster 里按本机目录查过，这里按各节点上报的看别的节点。
func requireAllNodesHold(ctx context.Context, fingerprint string) error {
	nodes, err := servernode.OnlineNodes(ctx)
	if err != nil {
		return err
	}
	missing := make([]string, 0)
	for _, node := range nodes {
		if !node.IsCurrent() && !node.HoldsMasterKey(fingerprint) {
			missing = append(missing, node.Label())
		}
	}
	if len(missing) > 0 {
		return inputerror.Invalid("encryption.local_key_missing_on_nodes",
			i18n.Params{"fingerprint": fingerprint, "nodes": strings.Join(missing, ", ")})
	}
	return nil
}

var errMasterKeyMissingHere = errors.New("master key probe failed here but another online node is healthy")

// MasterKeyReadiness 不访问数据库、磁盘或 KMS。本机待探测、失败或结果过期时，只有能使用同一主密钥的健康实例可接管才摘流。
func MasterKeyReadiness(_ context.Context) error {
	p, peers := lastProbe.Load(), readinessPeers.Load()
	now := time.Now()
	if p == nil || peers == nil || p.Status == envelope.ProbeUnconfigured || p.State(p.Ref, now) == envelope.ProbeOK {
		return nil
	}
	for _, n := range *peers {
		if !n.IsCurrent() && n.ProbeState(p.Ref) == envelope.ProbeOK {
			return errMasterKeyMissingHere
		}
	}
	return nil
}
