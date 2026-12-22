package navigation

import (
	navigationv1 "vogo/api/admin/system/navigation/v1"
	"vogo/internal/model"
)

func mapMenuItems(items []model.MenuItem) []navigationv1.MenuItem {
	result := make([]navigationv1.MenuItem, 0, len(items))
	for _, item := range items {
		result = append(result, navigationv1.MenuItem{Id: item.Id, Pid: item.Pid, Name: item.Name, Path: item.Path, Component: item.Component, Redirect: item.Redirect, Meta: navigationv1.MenuMeta{Title: item.Meta.Title, Icon: item.Meta.Icon, HideInMenu: item.Meta.HideInMenu, AffixTab: item.Meta.AffixTab, KeepAlive: item.Meta.KeepAlive, Link: item.Meta.Link, IframeSrc: item.Meta.IframeSrc, AuthCode: item.Meta.AuthCode, Order: item.Meta.Order}, Children: mapMenuItems(item.Children)})
	}
	return result
}
