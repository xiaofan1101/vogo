package navigation

import (
	"testing"

	"vogo/internal/model"
)

func TestMenuMappingPreservesNestedTree(t *testing.T) {
	items := mapMenuItems([]model.MenuItem{{
		Id: 1, Name: "Root", Path: "/root", Meta: model.MenuMeta{Title: "Root", Icon: "root", Order: 10},
		Children: []model.MenuItem{{Id: 2, Pid: 1, Name: "Child", Path: "/root/child", Meta: model.MenuMeta{Title: "Child", AuthCode: "child:list"}}},
	}})
	if len(items) != 1 || len(items[0].Children) != 1 {
		t.Fatalf("menu tree structure was lost: %+v", items)
	}
	if items[0].Meta.Icon != "root" || items[0].Meta.Order != 10 || items[0].Children[0].Meta.AuthCode != "child:list" {
		t.Fatalf("menu metadata was lost: %+v", items)
	}
}
