package v1

import (
	"reflect"
	"strings"
	"testing"
)

func TestDownloadContractUsesOnlyShortLivedToken(t *testing.T) {
	requestType := reflect.TypeOf(DownloadReq{})
	meta, ok := requestType.FieldByName("Meta")
	if !ok {
		t.Fatal("DownloadReq is missing g.Meta")
	}
	tag := string(meta.Tag)
	if !strings.Contains(tag, `path:"/attachment/download"`) || !strings.Contains(tag, `method:"get"`) {
		t.Fatalf("DownloadReq meta = %s", tag)
	}
	token, ok := requestType.FieldByName("Token")
	if !ok || token.Tag.Get("json") != "token" || !strings.Contains(token.Tag.Get("v"), "required") {
		t.Fatal("DownloadReq must require the token query parameter")
	}
	for _, forbidden := range []string{"TenantId", "AttachmentId", "Path"} {
		if _, exposed := requestType.FieldByName(forbidden); exposed {
			t.Fatalf("DownloadReq must not expose %s", forbidden)
		}
	}
}
