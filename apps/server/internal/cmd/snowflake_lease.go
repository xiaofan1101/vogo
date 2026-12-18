package cmd

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/buildinfo"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
	"vogo/utility/snowflake"
)

const (
	defaultSnowflakeLeaseTTL      = 60 * time.Second
	defaultSnowflakeRenewInterval = 15 * time.Second
	// leaseReleaseWait 是停止时等正在进行的那次续约结束的上限，再长就不等了，直接让租约过期。
	leaseReleaseWait = 2 * time.Second
)

var (
	leaseRenewalMu     sync.Mutex
	leaseRenewalCancel context.CancelFunc
	leaseRenewalDone   chan struct{}
)

type snowflakeNodeLeaseMetadata struct {
	InstanceID string
	Hostname   string
	PodName    string
	PodUID     string
	IP         string
}

// initSnowflakeWithDBLease 给本实例领取 Snowflake 节点号：多个 Server 实例在 Server 节点表 public.server_node
// 各领一行，从 0 号起逐个尝试，领到后初始化生成器（utility/snowflake）并定期续期；
// 续期失败时退出进程，避免两个实例用同一个节点号生成重复 ID。领到的那一行同时登记本进程的版本和启动时间，
// 并清掉上一个用这个节点号的进程上报的状态。
func initSnowflakeWithDBLease(ctx context.Context) (int64, error) {
	metadata := newSnowflakeNodeLeaseMetadata()
	ttl := snowflakeLeaseTTL(ctx)
	for nodeID := int64(0); nodeID <= snowflake.MaxNodeID; nodeID++ {
		result, err := g.DB().Ctx(ctx).Exec(ctx,
			buildAcquireSnowflakeNodeLeaseSQL(),
			nodeID,
			metadata.InstanceID,
			metadata.Hostname,
			metadata.PodName,
			metadata.PodUID,
			metadata.IP,
			int(ttl.Seconds()),
			buildinfo.Version,
			buildinfo.Commit,
			builtAt(),
		)
		if err != nil {
			return 0, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if affected == 0 {
			continue
		}
		if err := snowflake.Init(nodeID); err != nil {
			return 0, err
		}
		servernode.Set(servernode.Identity{NodeID: nodeID, InstanceID: metadata.InstanceID})
		startSnowflakeLeaseRenewal(ctx, nodeID, metadata.InstanceID, ttl)
		return nodeID, nil
	}
	return 0, gerror.New("没有可用的 Snowflake nodeId 租约")
}

func snowflakeLeaseTTL(ctx context.Context) time.Duration {
	seconds := g.Cfg().MustGet(ctx, "server.nodeLeaseTtlSeconds", int(defaultSnowflakeLeaseTTL.Seconds())).Int()
	if seconds <= 0 {
		return defaultSnowflakeLeaseTTL
	}
	return time.Duration(seconds) * time.Second
}

func startSnowflakeLeaseRenewal(ctx context.Context, nodeID int64, instanceID string, ttl time.Duration) {
	if ttl <= 0 {
		ttl = defaultSnowflakeLeaseTTL
	}
	interval := ttl / 4
	if interval <= 0 || interval > defaultSnowflakeRenewInterval {
		interval = defaultSnowflakeRenewInterval
	}

	leaseRenewalMu.Lock()
	if leaseRenewalCancel != nil {
		leaseRenewalCancel()
	}
	renewCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	leaseRenewalCancel, leaseRenewalDone = cancel, done
	leaseRenewalMu.Unlock()

	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ticker.C:
				ok, err := renewSnowflakeNodeLease(renewCtx, nodeID, instanceID, ttl)
				if renewCtx.Err() != nil {
					// 停止时取消了续约：这次失败不是租约丢了，不退出进程。
					return
				}
				if err != nil || !ok {
					g.Log().Errorf(renewCtx, "Snowflake nodeId 租约续期失败 nodeId=%d owner=%s error=%s", nodeID, instanceID, safelog.DiagnosticError(err))
					os.Exit(1)
				}
			}
		}
	}()
}

// releaseSnowflakeNodeLease 在正常停止的最后让本进程的节点号租约立即过期：节点管理页马上显示它离线，
// 换主密钥前的检查和主密钥同步也不再把它算作在线节点。先停续约并等正在进行的那次结束，免得续约又把租约延长。
// 节点号随后可被新进程领走：雪花 ID 带时间戳，新进程只会生成更晚的 ID。失败只打日志，60 秒后租约照常过期。
func releaseSnowflakeNodeLease(ctx context.Context) {
	leaseRenewalMu.Lock()
	cancel, done := leaseRenewalCancel, leaseRenewalDone
	leaseRenewalCancel, leaseRenewalDone = nil, nil
	leaseRenewalMu.Unlock()
	if cancel != nil {
		cancel()
		select {
		case <-done:
		case <-time.After(leaseReleaseWait):
		}
	}
	identity, ok := servernode.Current()
	if !ok {
		return
	}
	if _, err := g.DB().Ctx(ctx).Exec(ctx, buildReleaseSnowflakeNodeLeaseSQL(), identity.NodeID, identity.InstanceID); err != nil {
		g.Log().Warningf(ctx, "停止时释放 Snowflake nodeId 租约失败，60 秒后自动过期 nodeId=%d error=%s", identity.NodeID, safelog.DiagnosticError(err))
	}
}

func buildReleaseSnowflakeNodeLeaseSQL() string {
	return `
		UPDATE public.server_node
		   SET lease_until = NOW(),
		       updated_at = NOW()
		 WHERE node_id = $1
		   AND instance_id = $2
	`
}

func renewSnowflakeNodeLease(ctx context.Context, nodeID int64, instanceID string, ttl time.Duration) (bool, error) {
	result, err := g.DB().Ctx(ctx).Exec(ctx,
		buildRenewSnowflakeNodeLeaseSQL(),
		nodeID,
		instanceID,
		int(ttl.Seconds()),
	)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func newSnowflakeNodeLeaseMetadata() snowflakeNodeLeaseMetadata {
	hostname, _ := os.Hostname()
	podName := strings.TrimSpace(os.Getenv("POD_NAME"))
	if podName == "" {
		podName = hostname
	}
	podUID := strings.TrimSpace(os.Getenv("POD_UID"))
	ip := firstLocalIP()
	instanceID := strings.TrimSpace(os.Getenv("SERVER_INSTANCE_ID"))
	if instanceID == "" {
		if podUID != "" {
			instanceID = podUID
		} else {
			instanceID = fmt.Sprintf("%s-%d", hostname, os.Getpid())
		}
	}
	return snowflakeNodeLeaseMetadata{
		InstanceID: instanceID,
		Hostname:   hostname,
		PodName:    podName,
		PodUID:     podUID,
		IP:         ip,
	}
}

// builtAt 是本程序的构建时间；go run、go build 编出的程序没有构建时间，记为空。
func builtAt() any {
	parsed, err := time.Parse(time.RFC3339, buildinfo.BuildTime)
	if err != nil {
		return nil
	}
	return parsed
}

func firstLocalIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP == nil || ipNet.IP.IsLoopback() {
			continue
		}
		if ip := ipNet.IP.To4(); ip != nil {
			return ip.String()
		}
	}
	return ""
}

func buildAcquireSnowflakeNodeLeaseSQL() string {
	return `
		INSERT INTO public.server_node
			(node_id, instance_id, hostname, pod_name, pod_uid, ip, version, build_commit, built_at, started_at,
			 master_keys, master_key_sync_public_key, master_key_sync_signature, master_keys_reported_at, lease_until, last_renew_at, created_at, updated_at)
		VALUES
			($1, $2, $3, $4, $5, $6, $8, $9, $10, NOW(),
			 '[]'::jsonb, '', '', NULL, NOW() + ($7 * INTERVAL '1 second'), NOW(), NOW(), NOW())
		ON CONFLICT (node_id)
		DO UPDATE SET instance_id = EXCLUDED.instance_id,
		              hostname = EXCLUDED.hostname,
		              pod_name = EXCLUDED.pod_name,
		              pod_uid = EXCLUDED.pod_uid,
		              ip = EXCLUDED.ip,
		              version = EXCLUDED.version,
		              build_commit = EXCLUDED.build_commit,
		              built_at = EXCLUDED.built_at,
		              started_at = NOW(),
		              master_keys = '[]'::jsonb,
		              master_key_sync_public_key = '',
		              master_key_sync_signature = '',
		              master_keys_reported_at = NULL,
		              master_key_probe = NULL,
		              master_key_probed_at = NULL,
		              lease_until = EXCLUDED.lease_until,
		              last_renew_at = NOW(),
		              updated_at = NOW()
		 WHERE public.server_node.lease_until < NOW()
		    OR public.server_node.instance_id = EXCLUDED.instance_id
	`
}

func buildRenewSnowflakeNodeLeaseSQL() string {
	return `
		UPDATE public.server_node
		   SET lease_until = NOW() + ($3 * INTERVAL '1 second'),
		       last_renew_at = NOW(),
		       updated_at = NOW()
		 WHERE node_id = $1
		   AND instance_id = $2
	`
}
