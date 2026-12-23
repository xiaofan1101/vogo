package servernode

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo-agent-hostdisk"

	"vogo/internal/dao"
	"vogo/internal/library/envelope"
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
	LeaseUntil  time.Time
	Probe       envelope.ProbeResult
	// 数据库时钟是租约和探测上报的共同基准。缓存快照只用本机单调时钟计算经过时间。
	databaseNow time.Time
	sampledAt   time.Time
	// MasterKeys 是这个进程最近一次上报时持有的本地主密钥；MasterKeysReportedAt 为空表示还没上报过。
	MasterKeys           []MasterKey
	MasterKeysReportedAt *time.Time
	// SyncPublicKey 是这个进程同步主密钥用的临时公钥（base64），还没上报时为空；SyncSignature 是它的签名，
	// 发送方用各节点配置文件里共有的密钥核对后才发主密钥。
	SyncPublicKey string
	SyncSignature string
	// HostDisks 是所在机器最近一次采集的磁盘分区；HostDisksAt 为空表示还没采到过。
	HostDisks   []hostdisk.Disk
	HostDisksAt *time.Time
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

// ProbeState 按数据库时间判断报告有效性。心跳间隔内，租约或报告也可能过期。
func (n Node) ProbeState(ref string) string {
	now := n.databaseNow.Add(time.Since(n.sampledAt))
	if !n.Online || !n.LeaseUntil.After(now) {
		return "expired"
	}
	return n.Probe.State(ref, now)
}

// List 返回全部节点，按节点号排序。
func List(ctx context.Context) ([]Node, error) {
	return listNodes(ctx, false)
}

// OnlineNodes 返回租约尚未过期的节点。
func OnlineNodes(ctx context.Context) ([]Node, error) {
	return listNodes(ctx, true)
}

func listNodes(ctx context.Context, onlineOnly bool) ([]Node, error) {
	// 在同一次查询中取得节点与数据库时间，避免两个查询之间发生租约交接。
	model := pgmodel.Public(ctx, dao.ServerNode).As("n").Fields("n.*, NOW() AS database_now")
	if onlineOnly {
		model = model.Where("n.lease_until > NOW()")
	}
	var rows []struct {
		entity.ServerNode
		DatabaseNow *gtime.Time `json:"database_now"`
	}
	sampledAt := time.Now()
	if err := model.OrderAsc("n.node_id").Scan(&rows); err != nil {
		return nil, err
	}
	nodes := make([]Node, 0, len(rows))
	for _, row := range rows {
		if row.DatabaseNow == nil {
			return nil, gerror.New("server node query returned no database time")
		}
		nodes = append(nodes, fromEntity(row.ServerNode, row.DatabaseNow.Time, sampledAt))
	}
	return nodes, nil
}

func fromEntity(row entity.ServerNode, databaseNow, sampledAt time.Time) Node {
	node := Node{
		NodeID: int64(row.NodeId), InstanceID: row.InstanceId, Hostname: row.Hostname, PodName: row.PodName, IP: row.Ip,
		Version: row.Version, Commit: row.BuildCommit,
		databaseNow: databaseNow, sampledAt: sampledAt,
		SyncPublicKey: row.MasterKeySyncPublicKey, SyncSignature: row.MasterKeySyncSignature,
	}
	if row.LeaseUntil != nil {
		node.LeaseUntil = row.LeaseUntil.Time
		node.Online = node.LeaseUntil.After(databaseNow)
	}
	if row.MasterKeyProbe != nil && row.MasterKeyProbedAt != nil {
		if err := row.MasterKeyProbe.Scan(&node.Probe); err == nil {
			node.Probe.At = row.MasterKeyProbedAt.Time
		} else {
			node.Probe = envelope.ProbeResult{}
		}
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
	if row.HostDisks != nil && row.HostDisksAt != nil {
		if err := row.HostDisks.Scan(&node.HostDisks); err == nil {
			node.HostDisksAt = &row.HostDisksAt.Time
		}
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

// ReportMasterKeyProbe 只更新当前租约所属的进程，不能替接手同一节点号的新实例上报。
func ReportMasterKeyProbe(ctx context.Context, p envelope.ProbeResult) error {
	id, ok := Current()
	if !ok {
		return nil
	}
	// 与租约使用相同的数据库时钟，不能用探测进程的本机时间。
	columns := dao.ServerNode.Columns()
	return pgmodel.RequireOne(pgmodel.Public(ctx, dao.ServerNode).
		Where(do.ServerNode{NodeId: id.NodeID, InstanceId: id.InstanceID}).
		Data(columns.MasterKeyProbe, gjson.New(p), columns.MasterKeyProbedAt, gdb.Raw("NOW()")).Update())
}

// ReportHostDisks 把所在机器的磁盘分区写进本进程那一行，只留最近一次；还没领到节点号时不写。
func ReportHostDisks(ctx context.Context, disks []hostdisk.Disk) error {
	identity, ok := Current()
	if !ok {
		return nil
	}
	_, err := pgmodel.Public(ctx, dao.ServerNode).
		Where(do.ServerNode{NodeId: identity.NodeID, InstanceId: identity.InstanceID}).
		Data(do.ServerNode{HostDisks: gjson.New(disks), HostDisksAt: gtime.Now()}).Update()
	return err
}
