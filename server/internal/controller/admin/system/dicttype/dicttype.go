package dicttype

import (
	dicttypev1 "vogo/api/admin/system/dicttype/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapDictTypeListInput(req *dicttypev1.GetListReq) *model.DictTypeListInput {
	return &model.DictTypeListInput{Filters: req.Filters, CreatedFrom: req.CreatedFrom, CreatedTo: req.CreatedTo, Page: req.Page, PageSize: req.PageSize, Name: req.Name, Type: req.Type, Status: req.Status}
}

func mapDictTypeListOutput(output *model.DictTypeListOutput) *dicttypev1.GetListRes {
	items := make([]dicttypev1.Item, 0, len(output.Items))
	for _, item := range output.Items {
		items = append(items, dicttypev1.Item{AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Name: item.Name, Type: item.Type, Status: item.Status, Remark: item.Remark, IsBuiltin: item.IsBuiltin, Inherited: item.Inherited})
	}
	return &dicttypev1.GetListRes{Items: items, Total: output.Total}
}

func mapDictTypeCreateInput(req *dicttypev1.CreateReq) *model.DictTypeCreateInput {
	return &model.DictTypeCreateInput{Name: req.Name, Type: req.Type, Status: req.Status, Remark: req.Remark}
}

func mapDictTypeUpdateInput(req *dicttypev1.UpdateReq) *model.DictTypeUpdateInput {
	return &model.DictTypeUpdateInput{Id: req.Id, DictTypeCreateInput: model.DictTypeCreateInput{Name: req.Name, Type: req.Type, Status: req.Status, Remark: req.Remark}}
}

func mapDictTransferTypes(items []model.DictTransferType) []dicttypev1.DictTransferType {
	result := make([]dicttypev1.DictTransferType, 0, len(items))
	for _, dictionary := range items {
		entries := make([]dicttypev1.DictTransferItem, 0, len(dictionary.Items))
		for _, item := range dictionary.Items {
			entries = append(entries, dicttypev1.DictTransferItem(item))
		}
		result = append(result, dicttypev1.DictTransferType{
			Type: dictionary.Type, Name: dictionary.Name, Status: dictionary.Status,
			Remark: dictionary.Remark, Items: entries,
		})
	}
	return result
}

func mapDictTransferInput(items []dicttypev1.DictTransferType) *model.DictTransfer {
	result := &model.DictTransfer{Dictionaries: make([]model.DictTransferType, 0, len(items))}
	for _, dictionary := range items {
		entries := make([]model.DictTransferItem, 0, len(dictionary.Items))
		for _, item := range dictionary.Items {
			entries = append(entries, model.DictTransferItem(item))
		}
		result.Dictionaries = append(result.Dictionaries, model.DictTransferType{
			Type: dictionary.Type, Name: dictionary.Name, Status: dictionary.Status,
			Remark: dictionary.Remark, Items: entries,
		})
	}
	return result
}
