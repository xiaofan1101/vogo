package model

type FieldPermissionCatalogOutput struct {
	Resources []FieldPermissionResource
}

type FieldPermissionResource struct {
	Code        string
	Name        string
	NameEn      string
	Module      string
	Permissions []string
	Fields      []FieldPermissionField
}

type FieldPermissionField struct {
	Sources []string

	Code         string
	Name         string
	Sensitive    bool
	DefaultMode  string
	NameEn       string
	Group        string
	AllowedModes []string
	FixedReason  string
}
