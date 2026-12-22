package attachment

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/token"
	"vogo/internal/model/do"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// mintDownloadToken 用服务的下载签名密钥签一个本地下载令牌（按下载处理）。
func mintDownloadToken(t *testing.T, tenantID string, attachmentID int64, expiresAt time.Time) string {
	t.Helper()
	key, err := token.AttachmentDownloadSigningKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	downloadToken, err := encodeLocalAttachmentDownloadToken(key, tenantID, attachmentID, expiresAt.Unix(), "")
	if err != nil {
		t.Fatal(err)
	}
	return downloadToken
}

// retargetDownloadToken 把令牌里的附件编号改成 attachmentID，签名保持原样。
func retargetDownloadToken(t *testing.T, downloadToken string, attachmentID int64) string {
	t.Helper()
	payload, signature, ok := strings.Cut(downloadToken, ".")
	if !ok {
		t.Fatalf("unexpected token format: %q", downloadToken)
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	fields["attachmentId"] = attachmentID
	changed, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(changed) + "." + signature
}

// 本地下载令牌只换得出令牌里那个租户、仍在使用的本地附件，且文件必须在该租户的目录里：合法令牌解析到规范化后的文件路径，
// 不可预览的类型按下载响应并保留原文件名；签名被改、已过期、附件已删除、令牌租户与附件租户不符、记录的路径带 .. 跳出
// 租户目录、附件不在本地存储、令牌格式不对的，一律按链接失效拒绝。
func TestResolveLocalDownloadAcceptsOnlyLiveFilesOfTheTokenTenantPostgres(t *testing.T) {
	root := canonicalTempDir(t)
	tenantID, otherTenant := pgtest.NewTenant(t), pgtest.NewTenant(t)
	user := snowflake.GenID()
	validPath := filepath.Join(root, tenantID, "report.txt")
	valid := insertLocalAttachment(t, tenantID, user, root, validPath, "report body")
	deleted := insertLocalAttachment(t, tenantID, user, root, filepath.Join(root, tenantID, "deleted.txt"), "deleted body")
	updateTestAttachment(t, tenantID, deleted, do.SysAttachment{DeletedAt: gtime.Now(), DeletedBy: user})
	// 记录的路径带 ..，实际指向别的租户目录下的文件。
	escaped := insertLocalAttachment(t, tenantID, user, root, root+"/"+tenantID+"/../"+otherTenant+"/secret.txt", "other tenant secret")
	remote := insertLocalAttachment(t, tenantID, user, root, filepath.Join(root, tenantID, "remote.txt"), "remote body")
	updateTestAttachment(t, tenantID, remote, do.SysAttachment{Driver: "s3"})
	ctx := context.Background()
	future := time.Now().Add(time.Minute)

	download, err := Default().ResolveLocalDownload(ctx, mintDownloadToken(t, tenantID, valid, future))
	if err != nil || download.Path != validPath || download.Disposition != "attachment; filename=report.txt" || download.ContentType != AttachmentDownloadContentType {
		t.Fatalf("a valid token must resolve to the tenant's file as a download, got %+v (%v)", download, err)
	}

	for name, downloadToken := range map[string]string{
		"tampered signature":                retargetDownloadToken(t, mintDownloadToken(t, tenantID, deleted, future), valid),
		"expired":                           mintDownloadToken(t, tenantID, valid, time.Now().Add(-time.Second)),
		"deleted attachment":                mintDownloadToken(t, tenantID, deleted, future),
		"token for another tenant":          mintDownloadToken(t, otherTenant, valid, future),
		"path escapes the tenant directory": mintDownloadToken(t, tenantID, escaped, future),
		"attachment not stored locally":     mintDownloadToken(t, tenantID, remote, future),
		"malformed":                         "not-a-token",
	} {
		denied, err := Default().ResolveLocalDownload(ctx, downloadToken)
		if message, ok := inputerror.Message(err); denied != nil || !ok || message.Key != "attachment.download_token_expired" {
			t.Fatalf("%s: the download must be refused as an invalid link, got %+v (%v)", name, denied, err)
		}
	}
}
