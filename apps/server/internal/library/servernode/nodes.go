package servernode

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/library/pgmodel"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
)

// MasterKey 是一个节点主密钥目录里的一把本地主密钥（不含密钥内容）。GeneratedAt 是 UTC RFC3339。
type MasterKey struct {
	Fingerprint string `json:"fingerprint"`
	GeneratedAt string `json:"generatedAt"`
}

// Node 是 public.server_node 里的一行：一个在运行的 Server 进程，或已经退出、节点号还没被复用的进程（Online 为 false）。
type Node struct {
	NodeID     int64
	InstanceID string
	Hostname   string
	PodName    string
	IP         string
	Version    string
	Commit     string
	// BuiltAt 是程序的构建时间；go run、go build 编出的程序没有，为空。
	BuiltAt     *time.Time
	StartedAt   time.Time
	LastRenewAt time.Time
	Online      bool
	// MasterKeys 是这个进程最近一次上报时持有的本地主密钥；MasterKeysReportedAt 为空表示还没上报过。
	MasterKeys           []MasterKey
	MasterKeysReportedAt *time.Time
	// SyncPublicKey 是这个进程同步主密钥用的临时公钥（base64），还没上报时为空；SyncSignature 是它的签名，
	// 发送方用各节点配置文件里共有的密钥核对后才发主密钥。
	SyncPublicKey string
	SyncSignature string
}

// Name 是页面上显示的节点名：Pod 名、主机名、实例标识中第一个不为空的。
func (n Node) Name() string {
	for _, value := range []string{n.PodName, n.Hostname, n.InstanceID} {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

// Label 是提示和结果里用的节点名：节点名加节点号，同一台机器上的几个进程主机名相同时也分得开。
func (n Node) Label() string {
	return fmt.Sprintf("%s #%d", n.Name(), n.NodeID)
}

// HoldsMasterKey 判断这个节点最近一次上报时是否持有指纹为 fingerprint 的本地主密钥。
func (n Node) HoldsMasterKey(fingerprint string) bool {
	for _, key := range n.MasterKeys {
		if key.Fingerprint == fingerprint {
			return true
		}
	}
	return false
}

// IsCurrent 判断这一行是不是本进程。
func (n Node) IsCurrent() bool {
	identity, ok := Current()
	return ok && identity.NodeID == n.NodeID && identity.InstanceID == n.InstanceID
}

// List 返回 Server 节点表里的全部节点，按节点号排序；租约没过期的是在线节点（按数据库时间判断）。
func List(ctx context.Context) ([]Node, error) {
	columns := dao.ServerNode.Columns()
	var rows []entity.ServerNode
	if err := pgmodel.Public(ctx, dao.ServerNode).OrderAsc(columns.NodeId).Scan(&rows); err != nil {
		return nil, err
	}
	var online []entity.ServerNode
	if err := pgmodel.Public(ctx, dao.ServerNode).Fields(columns.NodeId).
		Where(columns.LeaseUntil + " > NOW()").Scan(&online); err != nil {
		return nil, err
	}
	live := make(map[int]bool, len(online))
	for _, row := range online {
		live[row.NodeId] = true
	}
	nodes := make([]Node, 0, len(rows))
	for _, row := range rows {
		nodes = append(nodes, fromEntity(row, live[row.NodeId]))
	}
	return nodes, nil
}

// OnlineNodes 返回在线节点。
func OnlineNodes(ctx context.Context) ([]Node, error) {
	nodes, err := List(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]Node, 0, len(nodes))
	for _, node := range nodes {
		if node.Online {
			result = append(result, node)
		}
	}
	return result, nil
}

func fromEntity(row entity.ServerNode, online bool) Node {
	node := Node{
		NodeID: int64(row.NodeId), InstanceID: row.InstanceId, Hostname: row.Hostname, PodName: row.PodName, IP: row.Ip,
		Version: row.Version, Commit: row.BuildCommit, Online: online,
		SyncPublicKey: row.MasterKeySyncPublicKey, SyncSignature: row.MasterKeySyncSignature,
	}
	if row.BuiltAt != nil {
		builtAt := row.BuiltAt.Time
		node.BuiltAt = &builtAt
	}
	if row.StartedAt != nil {
		node.StartedAt = row.StartedAt.Time
	}
	if row.LastRenewAt != nil {
		node.LastRenewAt = row.LastRenewAt.Time
	}
	if row.MasterKeysReportedAt != nil {
		reportedAt := row.MasterKeysReportedAt.Time
		node.MasterKeysReportedAt = &reportedAt
	}
	if row.MasterKeys != nil {
		_ = row.MasterKeys.Scan(&node.MasterKeys)
	}
	return node
}

// ReportMasterKeys 把本进程持有的本地主密钥、同步用的临时公钥和它的签名写进本进程那一行；还没领到节点号时不写。
// 只按节点号加实例标识更新：节点号已被别的进程接手时不会改到别人那一行。
func ReportMasterKeys(ctx context.Context, keys []MasterKey, syncPublicKey, syncSignature string) error {
	identity, ok := Current()
	if !ok {
		return nil
	}
	if keys == nil {
		keys = []MasterKey{}
	}
	_, err := pgmodel.Public(ctx, dao.ServerNode).
		Where(do.ServerNode{NodeId: identity.NodeID, InstanceId: identity.InstanceID}).
		Data(do.ServerNode{MasterKeys: gjson.New(keys), MasterKeySyncPublicKey: syncPublicKey, MasterKeySyncSignature: syncSignature,
			MasterKeysReportedAt: gtime.Now()}).
		Update()
	return err
}
