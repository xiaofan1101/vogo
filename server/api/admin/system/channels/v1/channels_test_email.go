package v1

import (
	"github.com/gogf/gf/v2/frame/g"
)

// TestEmailReq 用表单当前填写的内容发测试邮件，不保存配置。收件人固定是当前账号，不接受请求指定。
type TestEmailReq struct {
	g.Meta   `path:"/channels/test-email" method:"post" transaction:"service" tags:"通知中心" summary:"用表单里的邮件配置给自己发一封测试邮件"`
	Host     string `json:"host" v:"max-length:255#notification.host_too_long"`
	Port     int    `json:"port" v:"between:0,65535#notification.port_invalid"`
	Username string `json:"username" v:"max-length:200#notification.username_too_long"`
	Password string `json:"password" v:"max-length:2000#notification.password_too_long" dc:"留空使用已保存的密码；改了邮件服务器要重新填写"`
	From     string `json:"from" v:"max-length:200#notification.from_too_long"`
	TLSMode  string `json:"tlsMode" v:"max-length:20#notification.tls_mode_invalid"`
}

type TestEmailRes struct {
	Status   string `json:"status" dc:"sent 邮件服务器已接收，failed 失败，unknown 没有收到确认"`
	Reason   string `json:"reason" dc:"没有成功时的原因"`
	Receiver string `json:"receiver" dc:"收件邮箱，已脱敏"`
}
