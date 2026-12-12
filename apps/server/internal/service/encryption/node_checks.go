package encryption

import (
	"context"
	"errors"
	"strings"

	"vogo/internal/library/envelope"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/servernode"
)

// requireAllNodesHold 是换成某把本地主密钥前的检查：每个在线 Server 节点都要持有它，否则拒绝并列出缺的节点，
// 提示先在「Server 中心 → 节点管理」同步。处理请求的节点已在 normalizeMaster 里按本机目录查过，这里按各节点上报的看别的节点。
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

// errMasterKeyMissingHere 表示本节点缺当前主密钥，而别的在线节点持有它。
var errMasterKeyMissingHere = errors.New("this Server node does not hold the current local master key that other online nodes hold")

// MasterKeyReadiness 是就绪检查的一项：本地主密钥模式下，本节点缺当前主密钥、而至少一个别的在线节点持有它时返回错误，
// 负载均衡不再把请求发给本节点。全部在线节点都缺时不拦：拦了后台也进不去，没法恢复。读不到配置或节点表时也不拦，
// 由数据库检查报告。
func MasterKeyReadiness(ctx context.Context) error {
	settings, err := loadSettings(ctx)
	if err != nil || settings.Current == nil || settings.Current.Mode != envelope.ModeLocal {
		return nil
	}
	fingerprint := settings.Current.Fingerprint
	if envelope.HasLocalKey(ctx, fingerprint) {
		return nil
	}
	nodes, err := servernode.OnlineNodes(ctx)
	if err != nil {
		return nil
	}
	for _, node := range nodes {
		if !node.IsCurrent() && node.HoldsMasterKey(fingerprint) {
			return errMasterKeyMissingHere
		}
	}
	return nil
}
