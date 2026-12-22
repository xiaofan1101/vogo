package encryption

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/clusterevent"
	"vogo/internal/library/safelog"
	"vogo/internal/library/servernode"
	"vogo/internal/library/token"
)

// 同步消息和节点公钥的签名用 token.ServerClusterSyncKey：每台 Server 节点的配置文件里都有，数据库和 Redis 里没有。
// 只改得了数据库、Redis（或两者都能改）的人，登记不了被信任的节点公钥，也伪造不了代发请求、密文和结果。

var errSyncMessageUnsigned = errors.New("sync message signature is missing or invalid")

// signedSyncMessage 是同步频道里实际发送的内容：Body 是 syncMessage 的 JSON，MAC 是它的签名。
type signedSyncMessage struct {
	Body string `json:"body"`
	MAC  string `json:"mac"`
}

func clusterMAC(ctx context.Context, parts ...string) (string, error) {
	key, err := token.ServerClusterSyncKey(ctx)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	for _, part := range parts {
		_, _ = mac.Write([]byte(part))
		_, _ = mac.Write([]byte{0})
	}
	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

// signNodeSyncKey 给本进程的封装公钥签名，绑定节点号和实例标识：公钥搬到别的节点行上也不认。
func signNodeSyncKey(ctx context.Context, nodeID int64, instanceID, publicKey string) string {
	signature, err := clusterMAC(ctx, "public-key", strconv.FormatInt(nodeID, 10), instanceID, publicKey)
	if err != nil {
		g.Log().Warningf(ctx, "给同步公钥签名失败 error=%s", safelog.DiagnosticError(err))
		return ""
	}
	return signature
}

// trustedSyncKey 判断节点表里一个节点的封装公钥是不是由持有集群密钥的 Server 进程登记的。
func trustedSyncKey(ctx context.Context, node servernode.Node) bool {
	if node.SyncPublicKey == "" || node.SyncSignature == "" {
		return false
	}
	want, err := clusterMAC(ctx, "public-key", strconv.FormatInt(node.NodeID, 10), node.InstanceID, node.SyncPublicKey)
	return err == nil && hmac.Equal([]byte(want), []byte(node.SyncSignature))
}

// publishToNodes 把消息发给别的节点；测试换成模拟 Redis 故障和节点回报的函数。
var publishToNodes = clusterevent.Publish

// publishSync 签名后把一条同步消息发给别的节点。
func publishSync(ctx context.Context, message syncMessage) error {
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	mac, err := clusterMAC(ctx, "message", string(body))
	if err != nil {
		return err
	}
	return publishToNodes(ctx, syncChannel, signedSyncMessage{Body: string(body), MAC: mac})
}

// openSyncMessage 核对签名后取出同步消息；没签名、签名不对的报错。
func openSyncMessage(ctx context.Context, payload json.RawMessage) (syncMessage, error) {
	var signed signedSyncMessage
	if json.Unmarshal(payload, &signed) != nil || signed.Body == "" || signed.MAC == "" {
		return syncMessage{}, errSyncMessageUnsigned
	}
	want, err := clusterMAC(ctx, "message", signed.Body)
	if err != nil || !hmac.Equal([]byte(want), []byte(signed.MAC)) {
		return syncMessage{}, errSyncMessageUnsigned
	}
	var message syncMessage
	if err := json.Unmarshal([]byte(signed.Body), &message); err != nil {
		return syncMessage{}, err
	}
	return message, nil
}
