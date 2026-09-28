package member

import (
	"os"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/test/gtest"
)

func TestMemberProfileFieldsAreExposedAcrossAdminPortalAndCSV(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		adminAPI := readMemberContractFile(t, "../../../api/admin/member/member.go")
		portalAPI := readMemberContractFile(t, "../../../api/api/member/v1/portal.go")
		serviceSource := readMemberContractFile(t, "member.go")
		frontendAPI := readMemberContractFile(t, "../../../../web-antd-vogo/src/api/member/member.ts")

		for _, field := range []string{"UserId", "RealName", "Birthday", "AvatarAttachmentId", "AvatarUrl"} {
			t.Assert(strings.Contains(adminAPI, field), true)
			t.Assert(strings.Contains(portalAPI, field), true)
		}
		for _, field := range []string{"user_id", "real_name", "birthday", "avatar_attachment_id"} {
			t.Assert(strings.Contains(serviceSource, field), true)
		}
		for _, field := range []string{"userId", "realName", "birthday", "avatarAttachmentId", "avatarUrl"} {
			t.Assert(strings.Contains(frontendAPI, field), true)
		}
		t.Assert(strings.Contains(serviceSource, `"user_id", "username"`), true)
		t.Assert(strings.Contains(serviceSource, "m.user_id ILIKE ?"), true)
		t.Assert(strings.Contains(serviceSource, `"avatar"`), false)
	})
}

func TestMemberGeneratedUserIDRetriesKeepPortalInsideTenantTransaction(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source := readMemberContractFile(t, "member.go")

		t.Assert(strings.Contains(source, "Propagation: gdb.PropagationNested"), true)
		t.Assert(strings.Count(source, "insertMemberInNestedTransaction(ctx, tx, do.TenantMember{") == 1, true)
		t.Assert(strings.Contains(source, "insertPortalMemberTx(ctx, tx, do.TenantMember{"), true)
	})
}

func TestMemberFrontendSupportsFullProfileLevelAndCustomPoints(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		source := readMemberContractFile(t, "../../../../web-antd-vogo/src/views/member/list/index.vue") +
			readMemberContractFile(t, "../../../../web-antd-vogo/src/views/member/list/components/member-editor.vue") +
			readMemberContractFile(t, "../../../../web-antd-vogo/src/views/member/list/components/points-dialog.vue")

		for _, expected := range []string{
			"member.list.userId",
			"member.list.realName",
			"member.list.birthday",
			"member.list.avatar",
			"member.list.gender",
			"member.list.level",
			"member.list.points",
			"member.list.adjustReason",
			"uploadMemberAvatarApi",
			"crop",
			"handleEditCancel",
			"member.list.saveGenerated",
			"getMemberLevelListApi",
			"<a-input-number",
			"status: -1",
			":disabled=\"level.status !== 1\"",
			"member.list.tenantGeneratedId",
		} {
			t.Assert(strings.Contains(source, expected), true)
		}
		t.Assert(strings.Contains(source, "levelId: record.levelId === '0' ? undefined : record.levelId"), true)
		t.Assert(strings.Contains(source, "adjustMemberPointsApi(record.id, 10"), false)
		t.Assert(strings.Contains(source, "v-model:value=\"form.avatar\""), false)
	})
}

func readMemberContractFile(t *gtest.T, path string) string {
	content, err := os.ReadFile(path)
	t.AssertNil(err)
	return string(content)
}
