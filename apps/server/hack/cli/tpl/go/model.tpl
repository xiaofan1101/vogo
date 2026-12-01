// vogo:generated

package model
{{if or .HasGJSON .HasGTime}}
import ({{if .HasGJSON}}
	"github.com/gogf/gf/v2/encoding/gjson"{{end}}{{if .HasGTime}}
	"github.com/gogf/gf/v2/os/gtime"{{end}}
)
{{end}}
type {{.EntityName}}ListInput struct {
	Page int
	PageSize int{{range .QueryColumns}}
	{{.GoName}} {{.GoType}}{{end}}
}

type {{.EntityName}}ListOutput struct {
	Items []{{.EntityName}}Item
	Total int
}

type {{.EntityName}}Item struct { {{range .ListColumns}}
	{{.GoName}} {{.GoType}} `json:"{{.Name}}"`{{end}}
}

type {{.EntityName}}EditInput struct {
	Id int64{{range .EditColumns}}
	{{.GoName}} {{.GoType}}{{end}}
}
