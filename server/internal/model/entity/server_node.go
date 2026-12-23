// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"
)

// ServerNode is the golang structure for table server_node.
type ServerNode struct {
	NodeId                 int         `json:"node_id"                    orm:"node_id"                    description:""`
	InstanceId             string      `json:"instance_id"                orm:"instance_id"                description:""`
	Hostname               string      `json:"hostname"                   orm:"hostname"                   description:""`
	PodName                string      `json:"pod_name"                   orm:"pod_name"                   description:""`
	PodUid                 string      `json:"pod_uid"                    orm:"pod_uid"                    description:""`
	Ip                     string      `json:"ip"                         orm:"ip"                         description:""`
	Version                string      `json:"version"                    orm:"version"                    description:""`
	BuildCommit            string      `json:"build_commit"               orm:"build_commit"               description:""`
	BuiltAt                *gtime.Time `json:"built_at"                   orm:"built_at"                   description:""`
	StartedAt              *gtime.Time `json:"started_at"                 orm:"started_at"                 description:""`
	MasterKeys             *gjson.Json `json:"master_keys"                orm:"master_keys"                description:"本节点主密钥目录里的本地主密钥：[{fingerprint, generatedAt}]，不含密钥内容"`
	MasterKeySyncPublicKey string      `json:"master_key_sync_public_key" orm:"master_key_sync_public_key" description:"本进程同步主密钥用的临时 ML-KEM-1024 封装公钥（base64），解封私钥只在进程内存里"`
	MasterKeySyncSignature string      `json:"master_key_sync_signature"  orm:"master_key_sync_signature"  description:"节点号、实例标识和封装公钥的 HMAC（由配置文件里的 jwt.accessSecret 派生的密钥），发送方核对后才发主密钥"`
	MasterKeysReportedAt   *gtime.Time `json:"master_keys_reported_at"    orm:"master_keys_reported_at"    description:""`
	LeaseUntil             *gtime.Time `json:"lease_until"                orm:"lease_until"                description:""`
	LastRenewAt            *gtime.Time `json:"last_renew_at"              orm:"last_renew_at"              description:""`
	CreatedAt              *gtime.Time `json:"created_at"                 orm:"created_at"                 description:""`
	UpdatedAt              *gtime.Time `json:"updated_at"                 orm:"updated_at"                 description:""`
	MasterKeyProbe         *gjson.Json `json:"master_key_probe"           orm:"master_key_probe"           description:"本节点最近一次主密钥探测的状态、失败项、原因编码和主密钥标识，不含密钥内容"`
	MasterKeyProbedAt      *gtime.Time `json:"master_key_probed_at"       orm:"master_key_probed_at"       description:"本节点最近一次主密钥探测完成时间，未上报时为空"`
	HostDisks              *gjson.Json `json:"host_disks"                 orm:"host_disks"                 description:"所在机器最近一次采集的磁盘分区：[{mountPoint, device, fsType, total, used, usedPercent, own}]，own 是程序目录所在的分区，不留历史"`
	HostDisksAt            *gtime.Time `json:"host_disks_at"              orm:"host_disks_at"              description:"host_disks 的采集时间，从未采到时为空"`
}
