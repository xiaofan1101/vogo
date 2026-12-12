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
// 生成、同步进来主密钥和打开「加密主密钥」页时另外立即上报。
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
		go func() {
			ticker := time.NewTicker(reportInterval)
			defer ticker.Stop()
			for {
				report(ctx)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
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

// NodeSummary 是「加密主密钥」页的节点汇总：在线 Server 节点数，以及缺当前主密钥、缺任一历史主密钥的在线节点数。
// 只在本地主密钥模式下统计；节点明细和同步在「Server 中心 → 节点管理」。
type NodeSummary struct {
	Online         int
	MissingCurrent int
	MissingHistory int
}

func summarizeNodes(settings envelope.Settings, nodes []servernode.Node) NodeSummary {
	summary := NodeSummary{}
	for _, node := range nodes {
		if !node.Online {
			continue
		}
		summary.Online++
		if current := settings.Current; current != nil && current.Mode == envelope.ModeLocal && !node.HoldsMasterKey(current.Fingerprint) {
			summary.MissingCurrent++
		}
		for _, history := range settings.History {
			if history.Mode == envelope.ModeLocal && !node.HoldsMasterKey(history.Fingerprint) {
				summary.MissingHistory++
				break
			}
		}
	}
	return summary
}

// 本地主密钥在 Server 中心里的身份。
const (
	KeyRoleCurrent      = "current"
	KeyRoleHistory      = "history"
	KeyRoleUnused       = "unused"
	KeyRoleUnregistered = "unregistered"
)

// KnownLocalKey 是 Server 中心列出的一把本地主密钥（不含密钥内容）。
type KnownLocalKey struct {
	Fingerprint string
	GeneratedAt string
	Role        string
}

// MasterKeyOverview 返回主密钥来源（local、kms，没配置为空）和 Server 中心要列出的本地主密钥：当前、历史、
// 后台生成过的，以及 nodes 上报了但没登记的（不能同步）。当前在前，其余按生成时间排。
func MasterKeyOverview(ctx context.Context, nodes []servernode.Node) (string, []KnownLocalKey, error) {
	settings, err := loadSettings(ctx)
	if err != nil {
		return "", nil, err
	}
	records, err := loadLocalKeyRecords(ctx)
	if err != nil {
		return "", nil, err
	}
	mode := ""
	if settings.Current != nil {
		mode = settings.Current.Mode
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
	return mode, result, nil
}
