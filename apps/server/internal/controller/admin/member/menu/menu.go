package menu

import (
	menuv1 "vogo/api/admin/member/menu/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapMemberMenu(item model.MemberMenuItem) menuv1.Item {
	return menuv1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, Path: item.Path, Icon: item.Icon,
		MenuType: item.MenuType, External: item.External, Status: item.Status, Sort: item.Sort, Remark: item.Remark}
}
