package model

type FieldPermissionCatalogOutput struct {
	Resources []FieldPermissionResource
}

type FieldPermissionResource struct {
	Code   string
	Name   string
	Fields []FieldPermissionField
}

type FieldPermissionField struct {
	Code        string
	Name        string
	Sensitive   bool
	DefaultMode string
}
