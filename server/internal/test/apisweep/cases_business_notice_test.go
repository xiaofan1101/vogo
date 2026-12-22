package apisweep

import (
	"encoding/json"
	"fmt"
)

// ---- 站内通知、通知中心、短信 ----

// bizNoticeBody 是发给全部员工、只走站内信的通知。
func bizNoticeBody() map[string]any {
	return map[string]any{"title": fmt.Sprintf("接口巡检通知%d", bizSeq()), "content": "接口巡检发布的通知", "type": 1,
		"targetType": "all", "status": bizStatusEnabled, "remark": "接口巡检",
		"deliverySettings": map[string]any{"channels": []any{"inbox"}, "smsVariables": map[string]any{}}}
}

// bizNoticeIDByTitle 按标题查出通知编号（保存接口不返回编号）。
func bizNoticeIDByTitle(c *caseCtx, title string) string {
	res := c.call("GET /admin/notice/list", c.env().tenant, request{query: bizPageQuery(map[string]any{"title": title})})
	return bizFirstField(res, "id")
}

// bizNewNotice 新建一条通知并返回编号：改状态、编辑、删除都在巡检自己建的通知上做。
func bizNewNotice(c *caseCtx, status int) string {
	body := bizNoticeBody()
	body["status"] = status
	c.call("POST /admin/notice/create", c.env().tenant, request{body: body})
	return bizNoticeIDByTitle(c, bizText(body["title"]))
}

// bizEmailChannelBody 是启用的邮件渠道：SMTP 主机在巡检里连不上，只用来让通知能选邮件渠道。
func bizEmailChannelBody() map[string]any {
	const smtpsPort = 465
	return map[string]any{"channel": "email", "status": bizStatusEnabled, "host": "smtp.example.com", "port": smtpsPort,
		"tlsMode": "tls", "username": "apisweep", "password": sweepPassword, "from": "apisweep@example.com"}
}

// bizNewUserWithoutEmail 新建一个没有邮箱的员工，返回编号和用户名。编号从测试库读：经用户列表查会把它收集进编号池，
// 别的模块（角色成员、用户状态）的自动填法会取到这个员工。
func bizNewUserWithoutEmail(c *caseCtx) (string, string) {
	username := fmt.Sprintf("apisweep_u%d", bizSeq())
	c.call("POST /admin/user/create", c.env().tenant, request{body: map[string]any{
		"username": username, "password": sweepPassword, "realName": "接口巡检通知", "status": bizStatusEnabled,
	}})
	return c.value("SELECT id FROM shared.admin_user WHERE tenant_id = $1 AND username = $2", testTenant, username), username
}

// bizFailedEmailDelivery 造一条「明确失败」的邮件投递再让它可以重试：给没有邮箱的员工发邮件通知，投递在发布时就记为
// 失败（缺少地址）；再给他补上邮箱，重试时用新地址重新排队。投递 worker 不用启动。
func bizFailedEmailDelivery(c *caseCtx) string {
	c.call("POST /admin/notification-center/channels/update", c.env().tenant, request{body: bizEmailChannelBody()})
	userID, username := bizNewUserWithoutEmail(c)
	notice := bizNoticeBody()
	notice["targetType"], notice["targetIds"] = "users", []any{userID}
	notice["deliverySettings"] = map[string]any{"channels": []any{"inbox", "email"}, "smsVariables": map[string]any{}}
	c.call("POST /admin/notice/create", c.env().tenant, request{body: notice})
	c.call("POST /admin/user/update", c.env().tenant, request{body: map[string]any{
		"id": userID, "username": username, "realName": "接口巡检通知", "email": username + "@example.com", "status": bizStatusEnabled,
	}})
	res := c.call("GET /admin/notification-center/deliveries", c.env().tenant, request{
		query: bizPageQuery(map[string]any{"status": "failed", "channel": "email", "keyword": username})})
	return bizFirstField(res, "id")
}

// bizResendableNotice 造一条可以补发的公告：发布邮件通知时收件人没有邮箱，投递记为失败；再给他补上邮箱。
func bizResendableNotice(c *caseCtx) string {
	delivery := bizFailedEmailDelivery(c)
	return c.value("SELECT notice_id FROM shared.notification_delivery WHERE tenant_id = $1 AND id = $2::bigint", testTenant, delivery)
}

func init() {
	registerCases(map[string]caseFunc{
		// 编辑填法先建一条再改它（列表里的第一行可能是收件箱里的消息，不是通知）。
		"POST /admin/notice/create": writeSystemNoticeCase,
		"POST /admin/notice/update": writeSystemNoticeCase,
		"POST /admin/notice/status": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizNewNotice(c, bizStatusDisabled)}, "status": bizStatusEnabled}
		},
		"POST /admin/notice/publish-preview": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizNewNotice(c, bizStatusDisabled)}
		},
		"GET /admin/notice/resend-preview": func(c *caseCtx, req *request) {
			req.query = map[string]any{"id": bizResendableNotice(c)}
		},
		"POST /admin/notice/resend": func(c *caseCtx, req *request) {
			req.body = map[string]any{"id": bizResendableNotice(c)}
		},
		"POST /admin/notice/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizNewNotice(c, bizStatusEnabled)}}
		},
		"POST /admin/notice/inbox/read-batch": func(c *caseCtx, req *request) {
			res := c.call("GET /admin/notice/inbox", c.env().tenant, request{query: bizPageQuery(nil)})
			ids := []any{}
			for _, item := range bizItemsOf(res) {
				ids = append(ids, bizText(item["id"]))
			}
			req.body = map[string]any{"ids": ids}
		},
		"POST /admin/notification-center/channels/update": func(_ *caseCtx, req *request) {
			req.body = bizEmailChannelBody()
		},
		// 收件人固定是当前账号，先给它登记邮箱，调完还原：有邮箱的账号改资料要先通过二次验证，会影响个人资料的用例。
		// 邮件服务器填本机地址，会被出站策略拦下：接口照常返回失败的原因。
		"POST /admin/notification-center/channels/test-email": func(c *caseCtx, req *request) {
			setEmail := func(email string) {
				if _, err := c.env().db.Exec("UPDATE shared.admin_user SET email = $1 WHERE tenant_id = $2 AND username = 'admin'", email, testTenant); err != nil {
					c.s.t.Fatal(err)
				}
			}
			setEmail("apisweep-admin@example.com")
			req.after = func() { setEmail("") }
			const submissionPort = 587
			req.body = map[string]any{"host": "127.0.0.1", "port": submissionPort, "tlsMode": "starttls", "from": "apisweep@example.com"}
		},
		"POST /admin/notification-center/templates/create": func(c *caseCtx, req *request) {
			req.body = map[string]any{"code": sysUnique("sweep"), "name": "巡检模板", "title": "巡检", "content": "创建通知模板", "channels": []any{"inbox"}, "status": bizStatusEnabled}
		},
		"POST /admin/notification-center/templates/status": func(c *caseCtx, req *request) {
			res := c.call("GET /admin/notification-center/templates", c.env().tenant, request{query: bizPageQuery(map[string]any{})})
			req.body = map[string]any{"ids": []any{bizFirstField(res, "id")}, "status": 1}
		},
		"POST /admin/notification-center/deliveries/retry": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []any{bizFailedEmailDelivery(c)}}
		},
		// 删除只操作自己新建的模板，避免通用取号选中稍后解绑手机仍要用的登录模板。
		"POST /admin/sms/template/delete": func(c *caseCtx, req *request) {
			req.body = map[string]any{"ids": []string{newSMSTemplate(c, "巡检删除短信模板")}}
		},
		"POST /admin/sms/send": func(c *caseCtx, req *request) {
			configureSweepSMS(c)
			req.body = map[string]any{"templateId": newSMSTemplate(c, "巡检手工短信"),
				"phone": "13900000009", "requestId": bizRequestKey(), "variables": map[string]any{"code": verificationCode}}
			req.after = func() {
				if c.deliveredCode("13900000009") != verificationCode {
					c.s.t.Error("手工短信内容不匹配")
				}
			}
		},
	})
}

// ---- 日志外发 ----

// bizLogForwardTargetURL 是外发目标的地址：租户的外发目标只能用加密连接（https）。
const bizLogForwardTargetURL = "https://log-forward.example.com/apisweep"

func init() {
	registerCases(map[string]caseFunc{
		"POST /admin/log-forward/create": writeMonitorLogforwardCase,
		"POST /admin/log-forward/test": func(c *caseCtx, req *request) {
			row := c.mustCall("POST /admin/log-forward/create", c.env().tenant, request{body: map[string]any{
				"name": opsUnique("巡检日志接收端-"), "kind": "http", "logTypes": []string{"operation"}, "settings": map[string]any{"url": bizLogForwardTargetURL, "tls": true},
			}})
			req.body = map[string]any{"id": row["id"]}
		},
		"POST /admin/log-forward/update": writeMonitorLogforwardCase,
		// 「已通知的租户」只有平台管理员能看（按目标编号查各租户收到的站内信，编号不存在时返回空列表）。
		// 不在这里查平台的目标列表：查到的平台目标编号会被收集，租户的「重发」接口会取到它。
		"GET /admin/log-forward/notices": func(c *caseCtx, req *request) {
			req.as = &c.env().platform
		},
	})
}

// ---- 代码生成 ----

// 执行代码生成、可视化建表会改源码目录，巡检不调用（registerNotCalled）。
const (
	// bizGenSampleTable 是测试数据里指向真实表、可以预览的代码生成配置所对应的表。
	bizGenSampleTable = "sms_template"
	// 新建配置必须对应真实表，选用样例未登记的岗位表验证字段推断。
	bizGenNewTable = "admin_post"
	// bizGenListPageSize 是查代码生成配置时取的条数（测试数据约 30 条）。
	bizGenListPageSize = 100
)

// bizGenConfigID 按表名找代码生成配置（列表接口没有表名筛选，取一页逐行比对）。
func bizGenConfigID(c *caseCtx, table string) string {
	res := c.call("GET /admin/platform/gen/list", c.env().platform, request{query: map[string]any{"page": 1, "pageSize": bizGenListPageSize}})
	for _, item := range bizItemsOf(res) {
		if bizText(item["tableName"]) == table {
			return bizText(item["id"])
		}
	}
	return ""
}

// bizGenEditBody 把配置详情转成保存接口的请求体：生成选项和字段配置在保存接口里是 JSON 字符串。
func bizGenEditBody(detail map[string]any) map[string]any {
	body := map[string]any{}
	for _, name := range []string{"id", "genType", "genTemplate", "dbName", "tableName", "tableComment",
		"moduleName", "businessName", "schemaName"} {
		body[name] = detail[name]
	}
	for _, name := range []string{"options", "masterColumns"} {
		raw, err := json.Marshal(detail[name])
		if err == nil {
			body[name] = string(raw)
		}
	}
	body["remark"] = "接口巡检保存"
	return body
}

func init() {
	registerCases(map[string]caseFunc{
		"GET /admin/platform/gen/preview": func(c *caseCtx, req *request) {
			// 巡检顺序不固定，预览也要先为样例同步真实表字段。
			id := bizGenConfigID(c, bizGenSampleTable)
			c.call("POST /admin/platform/gen/sync-columns", c.env().platform, request{body: map[string]any{"id": id}})
			req.query["id"] = id
		},
		// 示例配置的字段初始为空。编辑前先按真实表结构同步，再把详情原样存回去。
		"POST /admin/platform/gen/create": writeDevtoolGenCase,
		"POST /admin/platform/gen/update": writeDevtoolGenCase,
	})
	registerNotCalled(map[string]string{
		"POST /admin/platform/gen/execute": "执行代码生成会把 Go 和前端文件写进源码目录（generatorServerRoot 按编译时的源码路径定位到仓库），" +
			"并合并登记表、翻译表；巡检不能改源码，不调用",
		"POST /admin/platform/gen/create-table": "可视化建表会把建表语句追加进源码目录里的初始化 SQL（manifest/sql/shared.sql），" +
			"并要用 ddl 连接组（vogo_ddl 账号）执行受控建表函数；巡检不能改源码，不调用",
	})
}

func writeMonitorLogforwardCase(_ *caseCtx, req *request) {
	settings, _ := req.body["settings"].(map[string]any)
	if settings == nil {
		settings = map[string]any{}
	}
	settings["url"], settings["tls"] = bizLogForwardTargetURL, true
	req.body["settings"] = settings
	// 租户目标只能外发操作人能看的日志：测试租户管理员看得到操作日志，看不到定时任务日志这类平台侧的日志。
	req.body["logTypes"] = []string{"operation"}
}

func writeSystemNoticeCase(c *caseCtx, req *request) {
	body := bizNoticeBody()
	if c.variant == variantUpdate {
		body["id"], body["content"] = bizNewNotice(c, bizStatusDisabled), "接口巡检编辑过的通知"
	}
	req.body = body
}

func writeDevtoolGenCase(c *caseCtx, req *request) {
	query := map[string]any{"id": bizGenConfigID(c, bizGenSampleTable)}
	if c.variant != variantCreate {
		c.call("POST /admin/platform/gen/sync-columns", c.env().platform, request{body: query})
	}
	body := bizGenEditBody(bizDataOf(c.call("GET /admin/platform/gen/detail", c.env().platform, request{query: query})))
	if c.variant == variantCreate {
		delete(body, "id")
		body["tableName"], body["masterColumns"] = bizGenNewTable, ""
		body["moduleName"], body["businessName"], body["tableComment"] = "apisweep", "adminPost", "接口巡检生成配置"
	}
	req.body = body
}
