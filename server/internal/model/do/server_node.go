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
	MasterKeySyncSignature any         // 节点号、实例标识和封装公钥的 HMAC（由配置文件里的 jwt.accessSecret 派生的密钥），发送方核对后才发主密钥
	MasterKeysReportedAt   *gtime.Time //
	LeaseUntil             *gtime.Time //
	LastRenewAt            *gtime.Time //
	CreatedAt              *gtime.Time //
	UpdatedAt              *gtime.Time //
	MasterKeyProbe         *gjson.Json // 本节点最近一次主密钥探测的状态、失败项、原因编码和主密钥标识，不含密钥内容
	MasterKeyProbedAt      *gtime.Time // 本节点最近一次主密钥探测完成时间，未上报时为空
	HostDisks              *gjson.Json // 所在机器最近一次采集的磁盘分区：[{mountPoint, device, fsType, total, used, usedPercent, own}]，own 是程序目录所在的分区，不留历史
	HostDisksAt            *gtime.Time // host_disks 的采集时间，从未采到时为空
}
