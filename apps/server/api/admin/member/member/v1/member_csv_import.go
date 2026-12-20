package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

type CSVImportReq struct {
	g.Meta `path:"/import" method:"post" tags:"会员管理" summary:"导入会员 CSV" mime:"multipart/form-data" transaction:"service"`
	File   *ghttp.UploadFile `json:"file" type:"file" v:"required#member.csv_file_required"`
}

type CSVImportRes struct {
	Imported int      `json:"imported"`
	Failed   int      `json:"failed"`
	Errors   []string `json:"errors"`
}
