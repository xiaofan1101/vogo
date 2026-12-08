package recycle

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"vogo/internal/consts"
	systemattachment "vogo/internal/service/system/attachment"
)

func TestDeletedAttachmentRejectsMissingOrChangedLocalFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, consts.DefaultTenantId, "file.txt")
	proof := deletedAttachmentProof{size: 4, locator: systemattachment.AttachmentObjectLocator{Version: 1, Driver: "local", Path: path, LocalRoot: root, CredentialRef: "none"}}
	if err := verifyDeletedAttachmentObject(context.Background(), consts.DefaultTenantId, proof); err == nil {
		t.Fatal("missing file passed verification")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := verifyDeletedAttachmentObject(context.Background(), consts.DefaultTenantId, proof); err == nil {
		t.Fatal("changed size passed verification")
	}
}
