package member

import (
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestMemberListUsesBatchSigningAndAvatarUploadKeepsCommittedAttachment(t *testing.T) {
	source := sourcecheck.Read(t, "member.go")
	list := sourcecheck.MethodBody(t, source, "List")
	if !strings.Contains(list, "Attachment().SignURLsForTenant") || strings.Contains(list, "memberAvatarURL(") {
		t.Fatal("member list must batch-sign avatar attachments after loading its database snapshot")
	}
	upload := sourcecheck.MethodBody(t, source, "UploadAvatar")
	for _, expected := range []string{
		"生成会员头像访问地址失败",
		"return &model.MemberAvatarUploadOutput{AttachmentId: attachmentId}, nil",
	} {
		if !strings.Contains(upload, expected) {
			t.Fatalf("avatar upload must preserve the committed attachment when preview signing fails, missing %s", expected)
		}
	}
}
