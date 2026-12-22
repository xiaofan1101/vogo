// vogo:generated

package {{.ShortTable}}

import (
api "vogo/api/admin/{{.ModulePath}}/{{.ShortTable}}"
service "vogo/internal/service/{{.ModulePath}}"
)

type ControllerV1 struct {
 svc *service.{{.EntityName}}Service
}

func NewV1() api.I{{.ControllerName}}V1 {
 return &ControllerV1{svc:service.New{{.EntityName}}Service()}
}
