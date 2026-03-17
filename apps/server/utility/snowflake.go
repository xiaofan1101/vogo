package utility

import (
	"github.com/bwmarrin/snowflake"
)

var node *snowflake.Node

func init() {
	var err error
	node, err = snowflake.NewNode(1)
	if err != nil {
		panic("初始化 Snowflake 失败: " + err.Error())
	}
}

// GenID 生成 Snowflake ID
func GenID() int64 {
	return node.Generate().Int64()
}
