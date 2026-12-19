package listfilter

import (
	"context"
	"testing"

	"vogo/internal/library/fieldpolicy"
)

func TestSortWithoutFilters(t *testing.T) {
	ctx := fieldpolicy.With(context.Background(), fieldpolicy.Policy{"system:user.validUntil": "hidden"}, "system:user")
	for _, tc := range [][2]string{{"username", ""}, {"", "asc"}, {"username", "ASC"}, {"username", "desc nulls last"}, {"validUntil", "asc"}, {"id; select", "desc"}, {"remark", "asc"}} {
		if _, err := WithSort(ctx, "user", tc[0], tc[1]); err == nil {
			t.Fatalf("accepted %q", tc)
		}
	}
	for _, tc := range [][3]string{{"username", "asc", "u.username ASC, u.id ASC"}, {"username", "desc", "u.username DESC, u.id DESC"}, {"", "", "u.id DESC"}} {
		ordered, err := WithSort(ctx, "user", tc[0], tc[1])
		if err != nil {
			t.Fatal(err)
		}
		if got := Order(ordered, "user", "u.", "u.id DESC"); got != tc[2] {
			t.Fatal(got)
		}
		if got := Order(ordered, "role", "r.", "r.id DESC"); got != "r.id DESC" {
			t.Fatal(got)
		}
	}
}

func TestSortMustRemainVisibleOnEveryRead(t *testing.T) {
	ctx, err := WithSort(context.Background(), "member", "username", "desc")
	if err != nil {
		t.Fatal(err)
	}
	if order := Order(ctx, "member", "m.", ""); order != "LOWER(m.username) DESC, m.id DESC" {
		t.Fatal(order)
	}
	ctx = fieldpolicy.With(ctx, fieldpolicy.Policy{"member:tenant-member.username": "hidden"}, "member:tenant-member")
	if RecheckSort(ctx) == nil {
		t.Fatal("background task kept sorting after losing access")
	}
}
