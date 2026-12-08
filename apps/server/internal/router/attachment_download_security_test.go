package router

import (
	"strings"
	"testing"
)

func TestLocalAttachmentsAreNotMountedAsPublicStaticFiles(t *testing.T) {
	source, err := readRouterSource()
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	if strings.Contains(text, "s.AddStaticPath(uploadPrefix, uploadPath)") {
		t.Fatal("the tenant upload root must not be publicly mounted")
	}
	if !strings.Contains(text, "group.Bind(clientApi.Attachment.Download)") {
		t.Fatal("the signed attachment download controller is not bound")
	}
}
