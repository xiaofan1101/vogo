package encryption

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/envelope"
	"vogo/internal/library/safelog"
)

const (
	// nodesKey 是 Redis 里各节点持有的本地主密钥指纹（哈希：节点 → JSON）。
	nodesKey = "vogo:encryption:nodes"
	// heartbeatInterval、nodeStale：每 30 秒上报一次，90 秒没上报的节点不显示。
	heartbeatInterval = 30 * time.Second
	nodeStale         = 90 * time.Second
)

// NodeKeys 是一个节点持有的本地主密钥指纹。
type NodeKeys struct {
	Node         string   `json:"node"`
	Fingerprints []string `json:"fingerprints"`
	SeenAt       int64    `json:"seenAt"`
}

var heartbeatOnce sync.Once

func nodeName() string {
	host, _ := os.Hostname()
	return fmt.Sprintf("%s:%d", host, os.Getpid())
}

func startHeartbeat(ctx context.Context) {
	heartbeatOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(heartbeatInterval)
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

func report(ctx context.Context) {
	keys := envelope.LocalKeys(ctx)
	fingerprints := make([]string, 0, len(keys))
	for _, key := range keys {
		fingerprints = append(fingerprints, key.Fingerprint)
	}
	value, _ := json.Marshal(NodeKeys{Node: nodeName(), Fingerprints: fingerprints, SeenAt: time.Now().Unix()})
	if _, err := g.Redis().Do(ctx, "HSET", nodesKey, nodeName(), string(value)); err != nil {
		g.Log().Debugf(ctx, "上报本节点本地主密钥失败 error=%s", safelog.DiagnosticError(err))
	}
}

// listNodes 返回最近 90 秒上报过的节点；过期的顺手删掉。
func listNodes(ctx context.Context) ([]NodeKeys, error) {
	values, err := g.Redis().Do(ctx, "HGETALL", nodesKey)
	if err != nil {
		return nil, err
	}
	var nodes []NodeKeys
	for field, value := range values.MapStrStr() {
		var node NodeKeys
		if json.Unmarshal([]byte(value), &node) != nil || time.Since(time.Unix(node.SeenAt, 0)) > nodeStale {
			_, _ = g.Redis().Do(ctx, "HDEL", nodesKey, field)
			continue
		}
		nodes = append(nodes, node)
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Node < nodes[j].Node })
	return nodes, nil
}
