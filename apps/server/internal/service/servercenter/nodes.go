// Package servercenter 是后台「Server 中心」：列出在运行的 Server 进程和它们持有的本地主密钥，并把主密钥同步到缺它的节点。
// 节点身份和上报在 internal/library/servernode，主密钥同步在 internal/service/encryption。
package servercenter

import (
	"context"

	"vogo/internal/library/servernode"
	encryptionservice "vogo/internal/service/encryption"
)

// NodeList 是节点管理页的数据：全部 Server 节点、主密钥来源和要列出的本地主密钥。
type NodeList struct {
	Nodes         []servernode.Node
	MasterKeyMode string
	MasterKeys    []encryptionservice.KnownLocalKey
}

// ListNodes 读 Server 节点表和加密配置。
func ListNodes(ctx context.Context) (NodeList, error) {
	nodes, err := servernode.List(ctx)
	if err != nil {
		return NodeList{}, err
	}
	mode, keys, err := encryptionservice.MasterKeyOverview(ctx, nodes)
	if err != nil {
		return NodeList{}, err
	}
	return NodeList{Nodes: nodes, MasterKeyMode: mode, MasterKeys: keys}, nil
}

// SyncMasterKey 把一把本地主密钥同步到缺它的在线 Server 节点，见 encryption.SyncLocalKey。
func SyncMasterKey(ctx context.Context, fingerprint, password, code string) ([]encryptionservice.SyncResult, error) {
	return encryptionservice.SyncLocalKey(ctx, encryptionservice.SyncInput{Fingerprint: fingerprint, Password: password, Code: code})
}
