package system

import (
	"testing"

	"vogo/internal/model"
)

func TestMenuListMarksPlatformOnlyMenus(t *testing.T) {
	items := mapMenuListItems([]model.MenuListItem{{
		Id: 1, Path: "/system", Children: []model.MenuListItem{{Id: 2, Pid: 1, Path: "/system/cron", PlatformOnly: true}},
	}})
	if items[0].PlatformOnly || !items[0].Children[0].PlatformOnly {
		t.Fatalf("menu list must expose which menus cannot be granted to tenants: %+v", items)
	}
}
