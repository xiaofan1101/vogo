package exporttask

import (
	"context"

	"github.com/gogf/gf/v2/util/gconv"

	"vogo/internal/model"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/commerce"
	"vogo/internal/service/content"
	"vogo/internal/service/jobcenter"
	"vogo/internal/service/monitor"
	"vogo/internal/service/monitor/cron/logquery"
	"vogo/internal/service/notification"
	"vogo/internal/service/sms"
	"vogo/internal/service/system/attachment"
	"vogo/internal/service/system/dict"
	"vogo/internal/service/system/org"
	"vogo/internal/service/system/role"
	"vogo/internal/service/tenant"
)

// 每个列表显式声明筛选字段、导出列和取值，复用页面的查询服务。不要序列化整个业务对象。
var listSources = map[string]listSource{
	"tenant": {
		filters: "name id packageId status:int contactName",
		columns: "id name packageId packageName contactName domain expireAt status",
		values:  map[string]string{"status": "tenant_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.TenantListInput{
				Page: page, PageSize: size,
				Name:        gconv.String(q["name"]),
				Id:          gconv.String(q["id"]),
				PackageId:   gconv.String(q["packageId"]),
				Status:      gconv.Int(q["status"]),
				ContactName: gconv.String(q["contactName"]),
			}
			result, err := tenant.Default().List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.TenantItem) []any {
				return []any{r.Id, r.Name, r.PackageId, r.PackageName, r.ContactName, r.Domain, r.ExpireAt, r.Status}
			}), nil
		},
	},
	"tenant_package": {
		filters: "name code status:int",
		columns: "id name code maxUsers maxStorage monthlyPriceCents allowCustomBrand tenantCount status sort",
		values:  map[string]string{"allowCustomBrand": "custom_brand", "status": "enabled"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.TenantPackageListInput{
				Page: page, PageSize: size,
				Name:   gconv.String(q["name"]),
				Code:   gconv.String(q["code"]),
				Status: gconv.Int(q["status"]),
			}
			result, err := tenantPackageSvc.List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.TenantPackageItem) []any {
				return []any{r.Id, r.Name, r.Code, r.MaxUsers, r.MaxStorage, r.MonthlyPriceCents, r.AllowCustomBrand, r.TenantCount, r.Status, r.Sort}
			}), nil
		},
	},
	"order": {
		filters: "tenantId status:int orderNo",
		columns: "id orderNo tenantId tenantName packageName subject amountCents currency months status payMethod orderType paidAt createdAt",
		values:  map[string]string{"status": "order_status", "payMethod": "payment_provider", "orderType": "order_type"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.CommerceOrderListInput{
				Page: page, PageSize: size,
				TenantId: gconv.String(q["tenantId"]),
				Status:   gconv.Int(q["status"]),
				OrderNo:  gconv.String(q["orderNo"]),
			}
			result, err := commerceSvc.OrderList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.CommerceOrderItem) []any {
				return []any{r.Id, r.OrderNo, r.TenantId, r.TenantName, r.PackageName, r.Subject, r.AmountCents, r.Currency, r.Months, r.Status, r.PayMethod, r.OrderType, r.PaidAt, r.CreatedAt}
			}), nil
		},
	},
	"payment": {
		filters: "tenantId orderId provider",
		columns: "id tenantId orderId orderNo provider providerTradeNo amountCents status paidAt confirmedAt createdAt",
		values:  map[string]string{"provider": "payment_provider", "status": "payment_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.CommercePaymentListInput{
				Page: page, PageSize: size,
				TenantId: gconv.String(q["tenantId"]),
				OrderId:  gconv.String(q["orderId"]),
				Provider: gconv.String(q["provider"]),
			}
			result, err := commerceSvc.PaymentList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.CommercePaymentItem) []any {
				return []any{r.Id, r.TenantId, r.OrderId, r.OrderNo, r.Provider, r.ProviderTradeNo, r.AmountCents, r.Status, r.PaidAt, r.ConfirmedAt, r.CreatedAt}
			}), nil
		},
	},
	"refund": {
		filters: "tenantId orderId status",
		columns: "id tenantId orderId orderNo amountCents status provider refundedAt createdAt",
		values:  map[string]string{"status": "refund_status", "provider": "payment_provider"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.CommerceRefundListInput{
				Page: page, PageSize: size,
				TenantId: gconv.String(q["tenantId"]),
				OrderId:  gconv.String(q["orderId"]),
				Status:   gconv.String(q["status"]),
			}
			result, err := commerceSvc.RefundList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.CommerceRefundItem) []any {
				return []any{r.Id, r.TenantId, r.OrderId, r.OrderNo, r.AmountCents, r.Status, r.Provider, r.RefundedAt, r.CreatedAt}
			}), nil
		},
	},
	"invoice": {
		filters: "tenantId status",
		columns: "id tenantId tenantName orderNo title invoiceNo amountCents status issuedAt createdAt",
		values:  map[string]string{"status": "invoice_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.CommerceInvoiceListInput{
				Page: page, PageSize: size,
				TenantId: gconv.String(q["tenantId"]),
				Status:   gconv.String(q["status"]),
			}
			result, err := commerceSvc.InvoiceList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.CommerceInvoiceItem) []any {
				return []any{r.Id, r.TenantId, r.TenantName, r.OrderNo, r.Title, r.InvoiceNo, r.AmountCents, r.Status, r.IssuedAt, r.CreatedAt}
			}), nil
		},
	},
	"contract": {
		filters: "tenantId status",
		columns: "id tenantId tenantName orderNo name status reviewedAt archivedAt createdAt",
		values:  map[string]string{"status": "contract_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.CommerceContractListInput{
				Page: page, PageSize: size,
				TenantId: gconv.String(q["tenantId"]),
				Status:   gconv.String(q["status"]),
			}
			result, err := commerceSvc.ContractList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.CommerceContractItem) []any {
				return []any{r.Id, r.TenantId, r.TenantName, r.OrderNo, r.Name, r.Status, r.ReviewedAt, r.ArchivedAt, r.CreatedAt}
			}), nil
		},
	},
	"balance_log": {
		filters: "filters username bizNo createdFrom createdTo memberId:int64 changeType",
		columns: "id memberId username changeType amount beforeBalance afterBalance bizNo reason createdAt",
		values:  map[string]string{"changeType": "balance_change"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.MemberBalanceLogListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				Username:    gconv.String(q["username"]),
				BizNo:       gconv.String(q["bizNo"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				MemberId:    gconv.Int64(q["memberId"]),
				ChangeType:  gconv.String(q["changeType"]),
			}
			result, err := memberSvc.BalanceLogList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.MemberBalanceLogItem) []any {
				return []any{r.Id, r.MemberId, r.Username, r.ChangeType, r.Amount, r.BeforeBalance, r.AfterBalance, r.BizNo, r.Reason, r.CreatedAt}
			}), nil
		},
	},
	"points_log": {
		filters: "filters username changeType reason createdFrom createdTo memberId:int64",
		columns: "id memberId username changeType points balance reason createdAt",
		values:  map[string]string{"changeType": "points_change"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.MemberPointsLogListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				Username:    gconv.String(q["username"]),
				ChangeType:  gconv.String(q["changeType"]),
				Reason:      gconv.String(q["reason"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				MemberId:    gconv.Int64(q["memberId"]),
			}
			result, err := memberSvc.PointsLogList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.MemberPointsLogItem) []any {
				return []any{r.Id, r.MemberId, r.Username, r.ChangeType, r.Points, r.Balance, r.Reason, r.CreatedAt}
			}), nil
		},
	},
	"checkin": {
		filters: "filters createdFrom createdTo memberId:int64 beginDate endDate",
		columns: "id memberId username checkinDate rewardPoints createdAt",
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.MemberCheckinListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				MemberId:    gconv.Int64(q["memberId"]),
				BeginDate:   gconv.String(q["beginDate"]),
				EndDate:     gconv.String(q["endDate"]),
			}
			result, err := memberSvc.CheckinList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.MemberCheckinItem) []any {
				return []any{r.Id, r.MemberId, r.Username, r.CheckinDate, r.RewardPoints, r.CreatedAt}
			}), nil
		},
	},
	"member_login_log": {
		filters: "filters ip createdFrom createdTo keyword success",
		columns: "id memberId username ip success createdAt",
		values:  map[string]string{"success": "login_result"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.MemberLoginLogListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				Ip:          gconv.String(q["ip"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Keyword:     gconv.String(q["keyword"]),
				Success:     gconv.String(q["success"]),
			}
			result, err := memberSvc.LoginLogList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.MemberLoginLogItem) []any {
				return []any{r.Id, r.MemberId, r.Username, r.Ip, r.Success, r.CreatedAt}
			}), nil
		},
	},
	"member_group": {
		filters: "filters createdFrom createdTo keyword status:int",
		columns: "id name code status sort",
		values:  map[string]string{"status": "enabled"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.MemberGroupListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Keyword:     gconv.String(q["keyword"]),
				Status:      statusOrAll(q),
			}
			result, err := memberSvc.GroupList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.MemberGroupItem) []any { return []any{r.Id, r.Name, r.Code, r.Status, r.Sort} }), nil
		},
	},
	"member_level": {
		filters: "filters createdFrom createdTo keyword status:int",
		columns: "id name code pointsMin discount status",
		values:  map[string]string{"status": "enabled"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.MemberLevelListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Keyword:     gconv.String(q["keyword"]),
				Status:      statusOrAll(q),
			}
			result, err := memberSvc.LevelList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.MemberLevelItem) []any {
				return []any{r.Id, r.Name, r.Code, r.PointsMin, r.Discount, r.Status}
			}), nil
		},
	},
	"member_notice": {
		filters: "filters createdFrom createdTo keyword status:int targetType",
		columns: "id title targetType status publishedAt recipientCount readCount",
		values:  map[string]string{"targetType": "member_notice_target", "status": "member_notice_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.MemberNoticeListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Keyword:     gconv.String(q["keyword"]),
				Status:      statusOrAll(q),
				TargetType:  gconv.String(q["targetType"]),
			}
			result, err := memberSvc.NoticeList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.MemberNoticeItem) []any {
				return []any{r.Id, r.Title, r.TargetType, r.Status, r.PublishedAt, r.RecipientCount, r.ReadCount}
			}), nil
		},
	},
	"sms_log": {
		filters: "filters requestId createdFrom createdTo templateCode status phone",
		columns: "id requestId templateCode phoneMasked provider status sentAt createdAt",
		values:  map[string]string{"provider": "sms_provider", "status": "sms_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.SmsLogListInput{
				Page: page, PageSize: size,
				Filters:      gconv.String(q["filters"]),
				RequestId:    gconv.String(q["requestId"]),
				CreatedFrom:  gconv.String(q["createdFrom"]),
				CreatedTo:    gconv.String(q["createdTo"]),
				TemplateCode: gconv.String(q["templateCode"]),
				Status:       gconv.String(q["status"]),
				Phone:        gconv.String(q["phone"]),
			}
			result, err := smsSvc.LogList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.SmsLogItem) []any {
				return []any{r.Id, r.RequestId, r.TemplateCode, r.PhoneMasked, r.Provider, r.Status, r.SentAt, r.CreatedAt}
			}), nil
		},
	},
	"cron_log": {
		filters: "taskId:int64 status:int taskName invokeTarget",
		columns: "id taskId taskName triggerKind status duration startedAt finishedAt createdAt",
		values:  map[string]string{"triggerKind": "cron_trigger", "status": "cron_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.CronLogListInput{
				Page: page, PageSize: size,
				TaskId:       gconv.Int64(q["taskId"]),
				Status:       statusOrAll(q),
				TaskName:     gconv.String(q["taskName"]),
				InvokeTarget: gconv.String(q["invokeTarget"]),
			}
			result, err := logquery.List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.CronLogItem) []any {
				return []any{r.Id, r.TaskId, r.TaskName, r.TriggerKind, r.Status, r.Duration, r.StartedAt, r.FinishedAt, r.CreatedAt}
			}), nil
		},
	},
	"alert_incident": {
		filters: "status metric ruleId:int64",
		columns: "id ruleId ruleName metric status currentValue thresholdValue occurrenceCount startedAt lastSeenAt acknowledgedAt resolvedAt",
		values:  map[string]string{"metric": "alert_metric", "status": "alert_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.MonitorAlertIncidentListInput{
				Page: page, PageSize: size,
				Status: gconv.String(q["status"]),
				Metric: gconv.String(q["metric"]),
				RuleId: gconv.Int64(q["ruleId"]),
			}
			result, err := monitor.Default().AlertIncidentList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.MonitorAlertIncidentItem) []any {
				return []any{r.Id, r.RuleId, r.RuleName, r.Metric, r.Status, r.CurrentValue, r.ThresholdValue, r.OccurrenceCount, r.StartedAt, r.LastSeenAt, r.AcknowledgedAt, r.ResolvedAt}
			}), nil
		},
	},
	"role": {
		filters: "filters code dataScope:int createdFrom createdTo name status:int",
		columns: "id name code isBuiltin dataScope validFrom validUntil status sort",
		values:  map[string]string{"isBuiltin": "yes_no", "dataScope": "data_scope", "status": "enabled"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.RoleListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				Code:        gconv.String(q["code"]),
				DataScope:   gconv.Int(q["dataScope"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Name:        gconv.String(q["name"]),
				Status:      gconv.Int(q["status"]),
			}
			result, err := roleSvc.List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.RoleItem) []any {
				return []any{r.Id, r.Name, r.Code, r.IsBuiltin, r.DataScope, r.ValidFrom, r.ValidUntil, r.Status, r.Sort}
			}), nil
		},
	},
	"post": {
		filters: "filters code createdFrom createdTo name status:int",
		columns: "id name code status sort",
		values:  map[string]string{"status": "enabled"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.PostListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				Code:        gconv.String(q["code"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Name:        gconv.String(q["name"]),
				Status:      gconv.Int(q["status"]),
			}
			result, err := postSvc.List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.PostItem) []any { return []any{r.Id, r.Name, r.Code, r.Status, r.Sort} }), nil
		},
	},
	"dict_type": {
		filters: "filters createdFrom createdTo name type status:int",
		columns: "id name type status isBuiltin inherited",
		values:  map[string]string{"status": "enabled", "isBuiltin": "yes_no", "inherited": "yes_no"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.DictTypeListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Name:        gconv.String(q["name"]),
				Type:        gconv.String(q["type"]),
				Status:      gconv.Int(q["status"]),
			}
			result, err := dictTypeSvc.List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.DictTypeItem) []any {
				return []any{r.Id, r.Name, r.Type, r.Status, r.IsBuiltin, r.Inherited}
			}), nil
		},
	},
	"dict_data": {
		filters: "filters value createdFrom createdTo dictType label status:int",
		columns: "id dictType label value isDefault status sort",
		values:  map[string]string{"isDefault": "yes_no", "status": "enabled"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.DictDataListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				Value:       gconv.String(q["value"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				DictType:    gconv.String(q["dictType"]),
				Label:       gconv.String(q["label"]),
				Status:      gconv.Int(q["status"]),
			}
			result, err := dictDataSvc.List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.DictDataItem) []any {
				return []any{r.Id, r.DictType, r.Label, r.Value, r.IsDefault, r.Status, r.Sort}
			}), nil
		},
	},
	"article": {
		filters: "filters createdFrom createdTo keyword categoryId:int64 status:int",
		columns: "id title slug status sort publishedAt",
		values:  map[string]string{"status": "article_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.CmsArticleListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Keyword:     gconv.String(q["keyword"]),
				CategoryId:  gconv.Int64(q["categoryId"]),
				Status:      statusOrAll(q),
			}
			result, err := cmsSvc.ArticleList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.CmsArticleItem) []any {
				return []any{r.Id, r.Title, r.Slug, r.Status, r.Sort, r.PublishedAt}
			}), nil
		},
	},
	"document": {
		filters: "filters createdFrom createdTo keyword categoryId:int64 status:int",
		columns: "id categoryName title slug status sort publishedAt",
		values:  map[string]string{"status": "document_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.CmsArticleListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Keyword:     gconv.String(q["keyword"]),
				CategoryId:  gconv.Int64(q["categoryId"]),
				Status:      statusOrAll(q),
			}
			result, err := cmsSvc.DocumentList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.CmsArticleItem) []any {
				return []any{r.Id, r.CategoryName, r.Title, r.Slug, r.Status, r.Sort, r.PublishedAt}
			}), nil
		},
	},
	"notice": {
		filters: "filters targetType createdFrom createdTo title type:int status:int",
		columns: "id title type targetType status",
		values:  map[string]string{"type": "notice_type", "targetType": "notice_target", "status": "enabled"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.NoticeListInput{
				Page: page, PageSize: size,
				Filters:     gconv.String(q["filters"]),
				TargetType:  gconv.String(q["targetType"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				Title:       gconv.String(q["title"]),
				Type:        gconv.Int(q["type"]),
				Status:      gconv.Int(q["status"]),
			}
			result, err := noticeSvc.List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.NoticeItem) []any { return []any{r.Id, r.Title, r.Type, r.TargetType, r.Status} }), nil
		},
	},
	"attachment": {
		filters: "name ext driver uploader createdFrom createdTo",
		columns: "id name size ext mimeType driver status createdByName createdAt",
		values:  map[string]string{"driver": "storage_driver", "status": "enabled"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := &model.AttachmentListInput{
				Page: page, PageSize: size,
				Name:        gconv.String(q["name"]),
				Ext:         gconv.String(q["ext"]),
				Driver:      gconv.String(q["driver"]),
				Uploader:    gconv.String(q["uploader"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
			}
			result, err := attachment.Default().List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r model.AttachmentItem) []any {
				return []any{r.Id, r.Name, r.Size, r.Ext, r.MimeType, r.Driver, r.Status, r.CreatedByName, r.CreatedAt}
			}), nil
		},
	},
	"job": {
		// 列表接口和字段目录里调度类型都叫 triggerType：筛选键要和页面提交的一致，导出列也要用同一个名字才会按字段权限隐藏。
		filters: "filters keyword environmentId:int64 status triggerType",
		columns: "id environmentName code name triggerType handlerType status nextTriggerAt lastTriggeredAt lastExecutionStatus lastSuccessAt scheduleIssue scheduleIssueAt",
		values:  map[string]string{"triggerType": "job_schedule", "handlerType": "job_handler", "status": "job_status", "lastExecutionStatus": "job_status", "scheduleIssue": "schedule_issue"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := jobmodel.JobListInput{
				PageInput:     jobmodel.PageInput{Page: page, PageSize: size},
				Filters:       gconv.String(q["filters"]),
				Keyword:       gconv.String(q["keyword"]),
				EnvironmentId: gconv.Int64(q["environmentId"]),
				Status:        gconv.String(q["status"]),
				ScheduleType:  gconv.String(q["triggerType"]),
			}
			result, err := jobcenter.Default().JobList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r jobmodel.JobItem) []any {
				return []any{r.Id, r.EnvironmentName, r.Code, r.Name, r.ScheduleType, r.HandlerType, r.Status, r.NextTriggerAt, r.LastTriggeredAt, r.LastExecutionStatus, r.LastSuccessAt, r.ScheduleIssue, r.ScheduleIssueAt}
			}), nil
		},
	},
	"execution": {
		filters: "executionId:int64 jobId:int64 status triggerType startedFrom startedTo createdFrom createdTo",
		columns: "id jobId jobCode jobName handlerType triggerType status progress totalShards successShards failedShards scheduledAt startedAt finishedAt durationMs createdAt queuedMs parentExecutionId",
		values:  map[string]string{"handlerType": "job_handler", "triggerType": "job_trigger", "status": "job_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := jobmodel.ExecutionListInput{
				ExecutionId: gconv.Int64(q["executionId"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				PageInput:   jobmodel.PageInput{Page: page, PageSize: size},
				JobId:       gconv.Int64(q["jobId"]),
				Status:      gconv.String(q["status"]),
				TriggerType: gconv.String(q["triggerType"]),
				StartedFrom: gconv.String(q["startedFrom"]),
				StartedTo:   gconv.String(q["startedTo"]),
			}
			result, err := jobcenter.Default().ExecutionList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r jobmodel.ExecutionItem) []any {
				return []any{r.Id, r.JobId, r.JobCode, r.JobName, r.HandlerType, r.TriggerType, r.Status, r.Progress, r.TotalShards, r.SuccessShards, r.FailedShards, r.ScheduledAt, r.StartedAt, r.FinishedAt, r.DurationMs, r.CreatedAt, r.QueuedMs, r.ParentExecutionId}
			}), nil
		},
	},
	"alert_event": {
		filters: "ruleId:int64 jobId:int64 executionId:int64 channel status",
		columns: "id ruleName jobCode jobName executionId eventType channel status retryCount scheduledAt sentAt createdAt",
		values:  map[string]string{"eventType": "job_status", "channel": "alert_channel", "status": "job_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := jobmodel.AlertEventListInput{
				PageInput:   jobmodel.PageInput{Page: page, PageSize: size},
				RuleId:      gconv.Int64(q["ruleId"]),
				JobId:       gconv.Int64(q["jobId"]),
				ExecutionId: gconv.Int64(q["executionId"]),
				Channel:     gconv.String(q["channel"]),
				Status:      gconv.String(q["status"]),
			}
			result, err := jobcenter.Default().AlertEventList(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(result.Items, result.Total, func(r jobmodel.AlertEventItem) []any {
				return []any{r.Id, r.RuleName, r.JobCode, r.JobName, r.ExecutionId, r.EventType, r.Channel, r.Status, r.RetryCount, r.ScheduledAt, r.SentAt, r.CreatedAt}
			}), nil
		},
	},
	"delivery": {
		filters: "keyword channel status createdFrom createdTo noticeId:int64",
		columns: "id noticeId title channel status attempts createdAt sentAt",
		values:  map[string]string{"channel": "delivery_channel", "status": "delivery_status"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := model.NotificationDeliveryInput{
				Page: page, PageSize: size,
				Keyword:     gconv.String(q["keyword"]),
				Channel:     gconv.String(q["channel"]),
				Status:      gconv.String(q["status"]),
				CreatedFrom: gconv.String(q["createdFrom"]),
				CreatedTo:   gconv.String(q["createdTo"]),
				NoticeId:    gconv.Int64(q["noticeId"]),
			}
			rows, total, _, err := notificationCenterSvc.Deliveries(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(rows, total, func(r model.NotificationDeliveryItem) []any {
				return []any{r.Id, r.NoticeId, r.Title, r.Channel, r.Status, r.Attempts, r.CreatedAt, r.SentAt}
			}), nil
		},
	},
	"employee": {
		filters: "deptId:int64 deptOnly:bool unassigned:bool pending:bool keyword sourceId:int64 status",
		columns: "id username realName employmentStatus sourceName",
		values:  map[string]string{"employmentStatus": "employment"},
		read: func(ctx context.Context, q map[string]any, page, size int) (listPage, error) {
			input := model.EmployeeQuery{
				Page: page, PageSize: size,
				DeptId:     gconv.Int64(q["deptId"]),
				DeptOnly:   gconv.Bool(q["deptOnly"]),
				Unassigned: gconv.Bool(q["unassigned"]),
				Pending:    gconv.Bool(q["pending"]),
				Keyword:    gconv.String(q["keyword"]),
				SourceId:   gconv.Int64(q["sourceId"]),
				Status:     gconv.String(q["status"]),
			}
			rows, total, _, err := employeeSvc.List(ctx, input)
			if err != nil {
				return listPage{}, err
			}
			return exportRows(rows, total, func(r model.EmployeeItem) []any {
				return []any{r.Id, r.Username, r.DisplayName, r.EmploymentStatus, r.SourceName}
			}), nil
		},
	},
}

var tenantPackageSvc = tenant.NewTenantPackageService()

var commerceSvc = commerce.New()

var smsSvc = sms.New()

var roleSvc = role.New()

var postSvc = org.NewPostService()

var dictTypeSvc = dict.NewDictTypeService()

var dictDataSvc = dict.NewDictDataService()

var cmsSvc = content.New()

var notificationCenterSvc = notification.NewNotificationCenterService()

var employeeSvc = org.NewEmployeeService()
