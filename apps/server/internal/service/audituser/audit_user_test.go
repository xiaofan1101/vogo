package audituser

import (
	"reflect"
	"testing"

	"vogo/internal/model"
)

func TestCollectActorIdsDeduplicatesAndIgnoresSystemActor(t *testing.T) {
	items := []*model.AuditInfo{
		{CreatedBy: 11, UpdatedBy: 12},
		{CreatedBy: 11, UpdatedBy: 0},
		nil,
	}

	if got, want := collectActorIds(items), []int64{11, 12}; !reflect.DeepEqual(got, want) {
		t.Fatalf("collectActorIds() = %#v, want %#v", got, want)
	}
}

func TestDisplayNamePrefersRealNameAndKeepsUsername(t *testing.T) {
	tests := []struct {
		username string
		realName string
		want     string
	}{
		{username: "admin", realName: "平台管理员", want: "平台管理员 (admin)"},
		{username: "operator", want: "operator"},
		{realName: "值班人员", want: "值班人员"},
	}

	for _, test := range tests {
		if got := displayName(test.username, test.realName); got != test.want {
			t.Fatalf("displayName(%q, %q) = %q, want %q", test.username, test.realName, got, test.want)
		}
	}
}
