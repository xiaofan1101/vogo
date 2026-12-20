package menu

import (
	menuv1 "vogo/api/admin/system/menu/v1"
	commonController "vogo/internal/controller/admin/common"
	"vogo/internal/model"
)

func mapMenuListItems(items []model.MenuListItem) []menuv1.ListItem {
	result := make([]menuv1.ListItem, 0, len(items))
	for _, item := range items {
		result = append(result, menuv1.ListItem{CanReorder: item.CanReorder, AuditInfo: commonController.MapAuditInfo(item.AuditInfo), Id: item.Id, Pid: item.Pid, Name: item.Name, Title: item.Title, Path: item.Path, Component: item.Component, Icon: item.Icon, Type: item.Type, AuthCode: item.AuthCode, Redirect: item.Redirect, HideInMenu: item.HideInMenu, AffixTab: item.AffixTab, KeepAlive: item.KeepAlive, Link: item.Link, IframeSrc: item.IframeSrc, Status: item.Status, Sort: item.Sort, Remark: item.Remark, PlatformOnly: item.PlatformOnly, TenantBaseline: item.TenantBaseline, Children: mapMenuListItems(item.Children)})
	}
	return result
}

func mapMenuCreateInput(req *menuv1.CreateReq) *model.MenuCreateInput {
	return &model.MenuCreateInput{Pid: req.Pid, Name: req.Name, Title: req.Title, Path: req.Path, Component: req.Component, Icon: req.Icon, Type: req.Type, AuthCode: req.AuthCode, Redirect: req.Redirect, HideInMenu: req.HideInMenu, AffixTab: req.AffixTab, KeepAlive: req.KeepAlive, Link: req.Link, IframeSrc: req.IframeSrc, Status: req.Status, Remark: req.Remark}
}

func mapMenuUpdateInput(req *menuv1.UpdateReq) *model.MenuUpdateInput {
	return &model.MenuUpdateInput{Id: req.Id, MenuCreateInput: model.MenuCreateInput{Pid: req.Pid, Name: req.Name, Title: req.Title, Path: req.Path, Component: req.Component, Icon: req.Icon, Type: req.Type, AuthCode: req.AuthCode, Redirect: req.Redirect, HideInMenu: req.HideInMenu, AffixTab: req.AffixTab, KeepAlive: req.KeepAlive, Link: req.Link, IframeSrc: req.IframeSrc, Status: req.Status, Remark: req.Remark}}
}
