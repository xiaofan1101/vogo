package member

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	memberv1 "vogo/api/api/member/v1"
	"vogo/internal/model"
)

func TestPortalMemberResponsesKeepStringIDs(t *testing.T) {
	const id int64 = 9007199254740993
	for _, response := range []any{
		mapPortalMemberLoginOutput(&model.MemberPortalLoginOutput{MemberId: id}),
		mapPortalMemberProfileOutput(&model.MemberPortalProfileOutput{Id: id, LevelId: id, GroupId: id, AvatarAttachmentId: id}),
	} {
		raw, err := json.Marshal(response)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"9007199254740993"`) || strings.Contains(string(raw), `:9007199254740993`) {
			t.Fatalf("public member ID lost precision: %s", raw)
		}
	}
}

func TestPortalMemberProfileRejectsMissingAuthentication(t *testing.T) {
	result, err := NewV1().PortalMemberProfile(context.Background(), &memberv1.PortalMemberProfileReq{})
	if err == nil || result != nil {
		t.Fatalf("profile accepted unauthenticated request: %#v %v", result, err)
	}
}
