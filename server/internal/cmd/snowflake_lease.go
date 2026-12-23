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
// 节点号被别的实例领走、或者直到租约快到期都没续上时退出进程，避免两个实例用同一个节点号生成重复 ID。领到的那一行同时登记本进程的版本和启动时间，
// 并清掉上一个用这个节点号的进程上报的状态。
func initSnowflakeWithDBLease(ctx context.Context) (int64, error) {
	metadata := newSnowflakeNodeLeaseMetadata()
	ttl := snowflakeLeaseTTL(ctx)
	for nodeID := int64(0); nodeID <= snowflake.MaxNodeID; nodeID++ {
		acquiredAt := time.Now()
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
		startSnowflakeLeaseRenewal(ctx, nodeID, metadata.InstanceID, ttl, acquiredAt)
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

func startSnowflakeLeaseRenewal(ctx context.Context, nodeID int64, instanceID string, ttl time.Duration, acquiredAt time.Time) {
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
		err := keepSnowflakeLease(renewCtx, newLeaseTiming(ttl, interval), acquiredAt, func(ctx context.Context) (bool, error) {
			return renewSnowflakeNodeLease(ctx, nodeID, instanceID, ttl)
		})
		if err != nil {
			g.Log().Errorf(renewCtx, "Snowflake nodeId 租约已丢失，退出进程 nodeId=%d owner=%s error=%s", nodeID, instanceID, safelog.DiagnosticError(err))
			os.Exit(1)
		}
	}()
}

// errSnowflakeLeaseTaken：续约没有改到行，节点号已经被别的实例领走（或那一行被删了）。
var errSnowflakeLeaseTaken = gerror.New("节点号已被其他实例领走")

// leaseTiming 是续约用的各个时长。
type leaseTiming struct {
	ttl time.Duration
	// interval 是正常续约的间隔。
	interval time.Duration
	// retry 是续约失败后再试的间隔。
	retry time.Duration
	// attempt 是一次续约最多等多久；margin 是租约到期前多久就停止使用节点号。
	attempt, margin time.Duration
}

// newLeaseTiming 按续约间隔定其余时长：默认租约 60 秒、间隔 15 秒时，失败后每 3 秒重试，一次最多等 5 秒，到期前 5 秒仍没续上就退出，
// 所以数据库中断 40 秒以内进程不受影响（从最近一次续上算起可以撑 55 秒，中断可能正好发生在续约之前）。
func newLeaseTiming(ttl, interval time.Duration) leaseTiming {
	return leaseTiming{ttl: ttl, interval: interval, retry: interval / 5, attempt: interval / 3, margin: interval / 3}
}

// keepSnowflakeLease 一直续约到 ctx 取消（返回 nil），或者租约不能再用（返回原因）。续约出错时（数据库重启、网络抖动）租约还没到期，
// 节点号仍归本进程，继续重试；只有明确被别的实例领走，或者临近到期还没续上才算丢失。到期时间从发出续约之前算起，不会比数据库里记的晚。
func keepSnowflakeLease(ctx context.Context, timing leaseTiming, renewedAt time.Time, renew func(context.Context) (bool, error)) error {
	wait := timing.interval
	for {
		deadline := renewedAt.Add(timing.ttl - timing.margin)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(min(wait, time.Until(deadline))):
		}
		startedAt := time.Now()
		// 到了停用时间也再续最后一次（retry 比 margin 短，仍在到期前结束）：进程被暂停过（调试断点、虚拟机挂起）醒来时
		// 停用时间已经过了，节点号没被领走就能接着用，不必退出。
		ok, err := renewWithin(ctx, min(timing.attempt, max(timing.retry, time.Until(deadline))), renew)
		switch {
		case ctx.Err() != nil:
			// 停止时取消了续约：这次失败不是租约丢了。
			return nil
		case err == nil && !ok:
			return errSnowflakeLeaseTaken
		case err == nil:
			renewedAt, wait = startedAt, timing.interval
		case !time.Now().Before(deadline):
			return gerror.Wrap(err, "租约到期前没有续上")
		default:
			g.Log().Warningf(ctx, "Snowflake nodeId 租约续期失败，稍后重试 remaining=%s error=%s", time.Until(deadline).Round(time.Second), safelog.DiagnosticError(err))
			wait = timing.retry
		}
	}
}

// renewWithin 续约一次，最多等 limit。网络断了又没有断开通知时，数据库驱动收到取消也可能一直等着，所以不依赖它按时返回：
// 否则租约过期了这里还卡着，节点号已被别的实例领走，本进程却继续用它生成 ID。
func renewWithin(ctx context.Context, limit time.Duration, renew func(context.Context) (bool, error)) (bool, error) {
	type outcome struct {
		ok  bool
		err error
	}
	attemptCtx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	done := make(chan outcome, 1)
	go func() {
		ok, err := renew(attemptCtx)
		done <- outcome{ok, err}
	}()
	select {
	case result := <-done:
		return result.ok, result.err
	case <-attemptCtx.Done():
	}
	if ctx.Err() == nil {
		return false, attemptCtx.Err()
	}
	// 进程正在停止：等这次续约真正结束再返回，免得它在释放租约之后才执行，又把租约延长。
	result := <-done
	return result.ok, result.err
}

// releaseSnowflakeNodeLease 在正常停止的最后让本进程的节点号租约立即过期：「Server中心 → Server节点」页马上显示它离线，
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
		              host_disks = '[]'::jsonb,
		              host_disks_at = NULL,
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
