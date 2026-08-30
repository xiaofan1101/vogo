package utility

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/bwmarrin/snowflake"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/security/safelog"
)

const (
	snowflakeMaxNodeID            int64 = 1023
	defaultSnowflakeLeaseTTL            = 60 * time.Second
	defaultSnowflakeRenewInterval       = 15 * time.Second
)

var (
	nodeMu             sync.RWMutex
	node               *snowflake.Node
	currentNodeID      int64 = -1
	currentLeaseOwner  string
	leaseRenewalCancel context.CancelFunc
)

type snowflakeNodeLeaseMetadata struct {
	InstanceID string
	Hostname   string
	PodName    string
	PodUID     string
	IP         string
}

// GenID 生成 Snowflake ID
func GenID() int64 {
	return snowflakeNode().Generate().Int64()
}

func SnowflakeNodeID() int64 {
	nodeMu.RLock()
	defer nodeMu.RUnlock()
	return currentNodeID
}

func InitSnowflakeWithNodeID(nodeID int64) error {
	if nodeID < 0 || nodeID > snowflakeMaxNodeID {
		return gerror.Newf("Snowflake nodeId 必须在 0-%d 之间", snowflakeMaxNodeID)
	}
	newNode, err := snowflake.NewNode(nodeID)
	if err != nil {
		return err
	}
	nodeMu.Lock()
	node = newNode
	currentNodeID = nodeID
	currentLeaseOwner = ""
	nodeMu.Unlock()
	return nil
}

func InitSnowflakeWithDBLease(ctx context.Context) (int64, error) {
	metadata := newSnowflakeNodeLeaseMetadata()
	ttl := snowflakeLeaseTTL(ctx)
	for nodeID := int64(0); nodeID <= snowflakeMaxNodeID; nodeID++ {
		result, err := g.DB().Ctx(ctx).Exec(ctx,
			buildAcquireSnowflakeNodeLeaseSQL(),
			nodeID,
			metadata.InstanceID,
			metadata.Hostname,
			metadata.PodName,
			metadata.PodUID,
			metadata.IP,
			int(ttl.Seconds()),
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
		if err := InitSnowflakeWithNodeID(nodeID); err != nil {
			return 0, err
		}
		nodeMu.Lock()
		currentLeaseOwner = metadata.InstanceID
		nodeMu.Unlock()
		startSnowflakeLeaseRenewal(ctx, nodeID, metadata.InstanceID, ttl)
		return nodeID, nil
	}
	return 0, gerror.New("没有可用的 Snowflake nodeId 租约")
}

func snowflakeNode() *snowflake.Node {
	nodeMu.RLock()
	current := node
	nodeMu.RUnlock()
	if current != nil {
		return current
	}
	if err := InitSnowflakeWithNodeID(1); err != nil {
		panic("初始化 Snowflake 失败: " + err.Error())
	}
	nodeMu.RLock()
	defer nodeMu.RUnlock()
	return node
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

	nodeMu.Lock()
	if leaseRenewalCancel != nil {
		leaseRenewalCancel()
	}
	renewCtx, cancel := context.WithCancel(ctx)
	leaseRenewalCancel = cancel
	nodeMu.Unlock()

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ticker.C:
				ok, err := renewSnowflakeNodeLease(renewCtx, nodeID, instanceID, ttl)
				if err != nil || !ok {
					g.Log().Errorf(renewCtx, "Snowflake nodeId 租约续期失败 nodeId=%d owner=%s error=%s", nodeID, instanceID, safelog.DiagnosticError(err))
					os.Exit(1)
				}
			}
		}
	}()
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
		INSERT INTO public.server_node_lease
			(node_id, instance_id, hostname, pod_name, pod_uid, ip, lease_until, last_renew_at, created_at, updated_at)
		VALUES
			($1, $2, $3, $4, $5, $6, NOW() + ($7 * INTERVAL '1 second'), NOW(), NOW(), NOW())
		ON CONFLICT (node_id)
		DO UPDATE SET instance_id = EXCLUDED.instance_id,
		              hostname = EXCLUDED.hostname,
		              pod_name = EXCLUDED.pod_name,
		              pod_uid = EXCLUDED.pod_uid,
		              ip = EXCLUDED.ip,
		              lease_until = EXCLUDED.lease_until,
		              last_renew_at = NOW(),
		              updated_at = NOW()
		 WHERE public.server_node_lease.lease_until < NOW()
		    OR public.server_node_lease.instance_id = EXCLUDED.instance_id
	`
}

func buildRenewSnowflakeNodeLeaseSQL() string {
	return `
		UPDATE public.server_node_lease
		   SET lease_until = NOW() + ($3 * INTERVAL '1 second'),
		       last_renew_at = NOW(),
		       updated_at = NOW()
		 WHERE node_id = $1
		   AND instance_id = $2
	`
}
