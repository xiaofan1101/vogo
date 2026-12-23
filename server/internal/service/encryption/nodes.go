package encryption

import (
	"cmp"
	"context"
	"crypto/mlkem"
	"encoding/base64"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/envelope"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
)

// reportInterval 是本节点把持有的本地主密钥写进 Server 节点表的间隔，与节点表的续约间隔（15 秒）一致；
// 生成、同步进来主密钥和打开「Server中心 → 加密主密钥」页时另外立即上报。
const reportInterval = 15 * time.Second

var (
	heartbeatOnce sync.Once
	syncKeyOnce   sync.Once
	syncKey       *mlkem.DecapsulationKey1024
	syncKeyErr    error
)

// syncPrivateKey 是本进程同步主密钥用的临时 ML-KEM-1024 解封私钥：启动后第一次用到时生成，只在内存里，进程退出就没了。
func syncPrivateKey() (*mlkem.DecapsulationKey1024, error) {
	syncKeyOnce.Do(func() { syncKey, syncKeyErr = mlkem.GenerateKey1024() })
	return syncKey, syncKeyErr
}

// syncPublicKey 是对应的封装公钥（base64），写进 Server 节点表，别的节点用它把主密钥加密后发给本进程。
func syncPublicKey() string {
	key, err := syncPrivateKey()
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(key.EncapsulationKey().Bytes())
}

// nodeName 是本进程的名字，写在重新加密任务的锁里，便于排查是哪个进程在跑。
func nodeName() string {
	host, _ := os.Hostname()
	return fmt.Sprintf("%s:%d", host, os.Getpid())
}

func startHeartbeat(ctx context.Context) {
	heartbeatOnce.Do(func() {
		go runProbes(ctx)
		go func() {
			ticker := time.NewTicker(reportInterval)
			defer ticker.Stop()
			for {
				report(ctx)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					refreshReadinessPeers(ctx)
				}
			}
		}()
	})
}

// report 把本节点主密钥目录里的本地主密钥（不含密钥内容）、同步用的临时公钥和它的签名写进 Server 节点表。
func report(ctx context.Context) {
	publicKey, signature := syncPublicKey(), ""
	if identity, ok := servernode.Current(); ok && publicKey != "" {
		signature = signNodeSyncKey(ctx, identity.NodeID, identity.InstanceID, publicKey)
	}
	if err := servernode.ReportMasterKeys(ctx, nodeMasterKeys(envelope.LocalKeys(ctx)), publicKey, signature); err != nil {
		g.Log().Warningf(ctx, "上报本节点本地主密钥失败 error=%s", safelog.DiagnosticError(err))
	}
}

func nodeMasterKeys(keys []envelope.LocalKey) []servernode.MasterKey {
	result := make([]servernode.MasterKey, 0, len(keys))
	for _, key := range keys {
		item := servernode.MasterKey{Fingerprint: key.Fingerprint}
		if !key.GeneratedAt.IsZero() {
			item.GeneratedAt = key.GeneratedAt.UTC().Format(time.RFC3339)
		}
		result = append(result, item)
	}
	return result
}

// LocalKeyHolding 是一把本地主密钥在在线 Server 节点上的持有情况：Held 是持有它的在线节点数，
// Missing 是缺它的在线节点（节点名加节点号）。
type LocalKeyHolding struct {
	KnownLocalKey
	Held    int
	Missing []string
}

// localKeyHoldings 统计在线 Server 节点数和每把本地主密钥的持有情况；离线节点不算。
func localKeyHoldings(known []KnownLocalKey, nodes []servernode.Node) (int, []LocalKeyHolding) {
	online := make([]servernode.Node, 0, len(nodes))
	for _, node := range nodes {
		if node.Online {
			online = append(online, node)
		}
	}
	holdings := make([]LocalKeyHolding, 0, len(known))
	for _, key := range known {
		holding := LocalKeyHolding{KnownLocalKey: key, Missing: make([]string, 0)}
		for _, node := range online {
			if node.HoldsMasterKey(key.Fingerprint) {
				holding.Held++
			} else {
				holding.Missing = append(holding.Missing, node.Label())
			}
		}
		holdings = append(holdings, holding)
	}
	return len(online), holdings
}

// 本地主密钥在 Server中心里的身份。
const (
	KeyRoleCurrent      = "current"
	KeyRoleHistory      = "history"
	KeyRoleUnused       = "unused"
	KeyRoleUnregistered = "unregistered"
)

// KnownLocalKey 是「Server中心 → 加密主密钥」和「Server中心 → Server节点」列出的一把本地主密钥（不含密钥内容）。
type KnownLocalKey struct {
	Fingerprint string
	GeneratedAt string
	Role        string
}

// MasterKeySummary 是全部节点的主密钥情况。
type MasterKeySummary struct {
	// Mode 是主密钥来源：local、kms，没配置为空。
	Mode string
	// Keys 是要列出的本地主密钥：当前、历史、后台生成过的，以及节点上报了但没登记的（不能同步）。当前在前，其余按生成时间排。
	Keys []KnownLocalKey
	// Probes 是在线节点最近的主密钥探测结果。
	Probes []NodeProbe
}

// MasterKeyOverview 按加密配置汇总 nodes 的主密钥情况。
func MasterKeyOverview(ctx context.Context, nodes []servernode.Node) (MasterKeySummary, error) {
	settings, err := loadSettings(ctx)
	if err != nil {
		return MasterKeySummary{}, err
	}
	records, err := loadLocalKeyRecords(ctx)
	if err != nil {
		return MasterKeySummary{}, err
	}
	mode, ref := "", ""
	if settings.Current != nil {
		mode, ref = settings.Current.Mode, settings.Current.Ref().String()
	}
	known := map[string]*KnownLocalKey{}
	order := make([]string, 0)
	add := func(fingerprint, generatedAt, role string) {
		if existing, ok := known[fingerprint]; ok {
			if existing.GeneratedAt == "" {
				existing.GeneratedAt = generatedAt
			}
			return
		}
		known[fingerprint] = &KnownLocalKey{Fingerprint: fingerprint, GeneratedAt: generatedAt, Role: role}
		order = append(order, fingerprint)
	}
	if current := settings.Current; current != nil && current.Mode == envelope.ModeLocal {
		add(current.Fingerprint, "", KeyRoleCurrent)
	}
	for _, history := range settings.History {
		if history.Mode == envelope.ModeLocal {
			add(history.Fingerprint, "", KeyRoleHistory)
		}
	}
	for _, record := range records {
		add(record.Fingerprint, record.GeneratedAt, KeyRoleUnused)
	}
	for _, node := range nodes {
		for _, key := range node.MasterKeys {
			add(key.Fingerprint, key.GeneratedAt, KeyRoleUnregistered)
		}
	}
	rank := map[string]int{KeyRoleCurrent: 0, KeyRoleHistory: 1, KeyRoleUnused: 2, KeyRoleUnregistered: 3}
	result := make([]KnownLocalKey, 0, len(order))
	for _, fingerprint := range order {
		result = append(result, *known[fingerprint])
	}
	slices.SortStableFunc(result, func(a, b KnownLocalKey) int {
		return cmp.Or(cmp.Compare(rank[a.Role], rank[b.Role]), cmp.Compare(b.GeneratedAt, a.GeneratedAt))
	})
	return MasterKeySummary{Mode: mode, Keys: result, Probes: nodeProbes(ref, nodes)}, nil
}
