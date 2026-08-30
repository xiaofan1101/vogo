package v1

import "github.com/gogf/gf/v2/frame/g"

type DownloadReq struct {
	g.Meta `path:"/attachment/download" method:"get" tags:"文件" summary:"下载临时授权的本地附件"`
	Token  string `json:"token" v:"required#附件下载凭证不能为空" dc:"短期、单附件访问凭证"`
}

type DownloadRes struct{}
