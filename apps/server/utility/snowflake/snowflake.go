// Package snowflake 生成全局唯一的 Snowflake ID。这里只管按节点号生成：节点号由启动流程分配
// （Server 启动时经数据库租约取得，见 internal/cmd/snowflake_lease.go），没有初始化时按节点号 1 生成。
package snowflake

import (
	"sync"

	bwsnowflake "github.com/bwmarrin/snowflake"
	"github.com/gogf/gf/v2/errors/gerror"
)

// MaxNodeID 是节点号的上限：Snowflake ID 里节点号占 10 位。
const MaxNodeID int64 = 1023

var (
	nodeMu        sync.RWMutex
	node          *bwsnowflake.Node
	currentNodeID int64 = -1
)

// GenID 生成 Snowflake ID
func GenID() int64 {
	return currentNode().Generate().Int64()
}

// NodeID 返回当前使用的节点号；还没有初始化时返回 -1。
func NodeID() int64 {
	nodeMu.RLock()
	defer nodeMu.RUnlock()
	return currentNodeID
}

// Init 按节点号初始化生成器，节点号必须在 0 到 MaxNodeID 之间。
func Init(nodeID int64) error {
	if nodeID < 0 || nodeID > MaxNodeID {
		return gerror.Newf("Snowflake nodeId 必须在 0-%d 之间", MaxNodeID)
	}
	newNode, err := bwsnowflake.NewNode(nodeID)
	if err != nil {
		return err
	}
	nodeMu.Lock()
	node = newNode
	currentNodeID = nodeID
	nodeMu.Unlock()
	return nil
}

func currentNode() *bwsnowflake.Node {
	nodeMu.RLock()
	current := node
	nodeMu.RUnlock()
	if current != nil {
		return current
	}
	if err := Init(1); err != nil {
		panic("初始化 Snowflake 失败: " + err.Error())
	}
	nodeMu.RLock()
	defer nodeMu.RUnlock()
	return node
}
