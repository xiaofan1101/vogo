package attachment

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/test/pgtest"
)

// shortHeartbeatInterval 是测试里的合并心跳间隔，代替生产的 30 秒。
const shortHeartbeatInterval = 20 * time.Millisecond

// 合并大文件期间按间隔更新心跳，别的服务器看到心跳没过期就不会重新合并：只更新本次合并编号（merge_token）的记录，
// 已被另一次合并接手（编号变了）的记录不碰；停止后不再更新。防的是长时间合并被误判为中断、被别的服务器重复合并，
// 或者旧的合并把新合并的心跳续上。
func TestChunkMergeHeartbeatRefreshesOnlyItsOwnMergePostgres(t *testing.T) {
	previous := attachmentChunkHeartbeatInterval
	attachmentChunkHeartbeatInterval = shortHeartbeatInterval
	t.Cleanup(func() { attachmentChunkHeartbeatInterval = previous })
	tenantID := pgtest.NewTenant(t)
	ctx := context.Background()
	locator := AttachmentObjectLocator{Driver: "s3", Path: tenantID + "/2026/12/merge.bin", Endpoint: "https://s3.example.invalid", Bucket: "vogo", CredentialRef: "memory-store"}
	const token = int64(7)
	own, takenOver := insertRemoteChunkUpload(t, tenantID, chunkUploadStatusMerging, locator), insertRemoteChunkUpload(t, tenantID, chunkUploadStatusMerging, locator)
	for id, mergeToken := range map[int64]int64{own: token, takenOver: token + 1} {
		if _, err := g.DB().Exec(ctx, "UPDATE shared.sys_attachment_chunk_upload SET merge_token=$1 WHERE tenant_id=$2 AND id=$3", mergeToken, tenantID, id); err != nil {
			t.Fatal(err)
		}
	}
	heartbeat := func(id int64) string {
		t.Helper()
		value, err := g.DB().GetValue(ctx, "SELECT heartbeat_at::text FROM shared.sys_attachment_chunk_upload WHERE tenant_id=$1 AND id=$2", tenantID, id)
		if err != nil {
			t.Fatal(err)
		}
		return value.String()
	}

	stopOwn := keepChunkMergeAlive(ctx, tenantID, own, token)
	stopStale := keepChunkMergeAlive(ctx, tenantID, takenOver, token)
	deadline := time.Now().Add(5 * time.Second)
	for heartbeat(own) == "" && time.Now().Before(deadline) {
		time.Sleep(shortHeartbeatInterval)
	}
	first := heartbeat(own)
	for heartbeat(own) == first && time.Now().Before(deadline) {
		time.Sleep(shortHeartbeatInterval)
	}
	stopOwn()
	stopStale()
	if first == "" || heartbeat(own) == first {
		t.Fatalf("the merge heartbeat must keep refreshing, got %q then %q", first, heartbeat(own))
	}
	if got := heartbeat(takenOver); got != "" {
		t.Fatalf("a merge with an old token refreshed the heartbeat of the merge that took over: %q", got)
	}
	// 停止时可能正有一次更新在途：等它结束后再看心跳是否还在变。
	time.Sleep(3 * shortHeartbeatInterval)
	stopped := heartbeat(own)
	time.Sleep(5 * shortHeartbeatInterval)
	if got := heartbeat(own); got != stopped {
		t.Fatalf("the heartbeat kept refreshing after the merge stopped: %q then %q", stopped, got)
	}
}
