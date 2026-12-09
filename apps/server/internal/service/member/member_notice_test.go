package member

import (
	"os"
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestMemberNoticeRecipientLifecyclePreservesReadHistory(t *testing.T) {
	source, err := os.ReadFile("member_operations.go")
	if err != nil {
		t.Fatal(err)
	}
	content := string(source)
	syncBody := sourcecheck.FunctionBody(t, content, "syncMemberNoticeRecipientsTx")
	for _, expected := range []string{
		`Fields("member_id")`,
		`WhereNotIn("member_id", memberIds)`,
		"DeletedBy: bizctx.UserID(ctx)",
		"InsertIgnore()",
	} {
		if !strings.Contains(syncBody, expected) {
			t.Fatalf("member notice recipient synchronization must preserve read history; missing %s", expected)
		}
	}

	listBody := sourcecheck.MethodBody(t, content, "NoticeList")
	if strings.Count(listBody, "r.deleted_at IS NULL") != 2 {
		t.Fatal("member notice aggregate counts must exclude soft-deleted recipients")
	}

	deleteBody := sourcecheck.MethodBody(t, content, "NoticeDelete")
	if !strings.Contains(deleteBody, "DeletedBy: bizctx.UserID(ctx)") {
		t.Fatal("member notice deletion must record the recipient deletion actor")
	}
}
