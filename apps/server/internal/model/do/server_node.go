// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package do

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
)

// ServerNode is the golang structure of table server_node for DAO operations like Where/Data.
type ServerNode struct {
	g.Meta                 `orm:"table:server_node, do:true"`
	NodeId                 any         //
	InstanceId             any         //
	Hostname               any         //
	PodName                any         //
	PodUid                 any         //
	Ip                     any         //
	Version                any         //
	BuildCommit            any         //
	BuiltAt                *gtime.Time //
	StartedAt              *gtime.Time //
	MasterKeys             *gjson.Json // 本节点主密钥目录里的本地主密钥：[{fingerprint, generatedAt}]，不含密钥内容
	MasterKeySyncPublicKey any         // 本进程同步主密钥用的临时 ML-KEM-1024 封装公钥（base64），解封私钥只在进程内存里
	MasterKeysReportedAt   *gtime.Time //
	LeaseUntil             *gtime.Time //
	LastRenewAt            *gtime.Time //
	CreatedAt              *gtime.Time //
	UpdatedAt              *gtime.Time //
}
