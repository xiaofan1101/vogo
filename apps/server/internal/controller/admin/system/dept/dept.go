package dept

import (
	deptv1 "vogo/api/admin/system/dept/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapDeptItems(items []model.DeptItem) []deptv1.Item {
	result := make([]deptv1.Item, 0, len(items))
	for _, item := range items {
		result = append(result, deptv1.Item{CanReorder: item.CanReorder, IdentitySourceId: item.IdentitySourceId, AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, LeaderUserId: item.LeaderUserId, LeaderUserName: item.LeaderUserName, Status: item.Status, Sort: item.Sort, Remark: item.Remark, Children: mapDeptItems(item.Children)})
	}
	return result
}

func mapDeptCreateInput(req *deptv1.CreateReq) *model.DeptCreateInput {
	return &model.DeptCreateInput{Pid: req.Pid, Name: req.Name, LeaderUserId: req.LeaderUserId, Status: req.Status, Remark: req.Remark}
}

func mapDeptUpdateInput(req *deptv1.UpdateReq) *model.DeptUpdateInput {
	return &model.DeptUpdateInput{Id: req.Id, DeptCreateInput: model.DeptCreateInput{Pid: req.Pid, Name: req.Name, LeaderUserId: req.LeaderUserId, Status: req.Status, Remark: req.Remark}}
}
