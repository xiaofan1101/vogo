package attachment

import (
	"context"
	"testing"
)

// 对象存储的上传、下载和迁移要传完整个文件，总超时按上传记录的有效期，不能是普通接口的 30 秒。
func TestAttachmentClientAllowsLongTransfers(t *testing.T) {
	client, err := AttachmentOutboundHTTPClient(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if client.Timeout < attachmentProvisioningStaleAfter {
		t.Fatalf("object storage transfers are cut off after %s", client.Timeout)
	}
}
