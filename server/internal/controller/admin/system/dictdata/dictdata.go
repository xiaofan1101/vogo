package dictdata

import (
	dictdatav1 "vogo/api/admin/system/dictdata/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapDictDataListInput(req *dictdatav1.GetListReq) *model.DictDataListInput {
	return &model.DictDataListInput{Filters: req.Filters, Value: req.Value, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, DictType: req.DictType, Label: req.Label, Status: req.Status}
}

func mapDictDataItems(items []model.DictDataItem) []dictdatav1.Item {
	result := make([]dictdatav1.Item, 0, len(items))
	for _, item := range items {
		result = append(result, dictdatav1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, DictType: item.DictType, Label: item.Label, Value: item.Value, CssClass: item.CssClass, ListClass: item.ListClass, IsDefault: item.IsDefault, Status: item.Status, Sort: item.Sort, Remark: item.Remark})
	}
	return result
}

func mapDictDataListOutput(output *model.DictDataListOutput) *dictdatav1.GetListRes {
	return &dictdatav1.GetListRes{Items: mapDictDataItems(output.Items), Total: output.Total, Builtin: output.Builtin, Inherited: output.Inherited}
}

func mapDictDataCreateInput(req *dictdatav1.CreateReq) *model.DictDataCreateInput {
	return &model.DictDataCreateInput{DictType: req.DictType, Label: req.Label, Value: req.Value, CssClass: req.CssClass, ListClass: req.ListClass, IsDefault: req.IsDefault, Status: req.Status, Sort: req.Sort, Remark: req.Remark}
}

func mapDictDataUpdateInput(req *dictdatav1.UpdateReq) *model.DictDataUpdateInput {
	return &model.DictDataUpdateInput{Id: req.Id, DictDataCreateInput: model.DictDataCreateInput{DictType: req.DictType, Label: req.Label, Value: req.Value, CssClass: req.CssClass, ListClass: req.ListClass, IsDefault: req.IsDefault, Status: req.Status, Sort: req.Sort, Remark: req.Remark}}
}
