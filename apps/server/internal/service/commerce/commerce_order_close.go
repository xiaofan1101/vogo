package commerce

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/library/bizctx"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/operlog"
	"vogo/internal/library/pgmodel"
	"vogo/internal/library/safelog"
	"vogo/internal/model"
	"vogo/internal/model/do"
)

// 关闭订单：待支付订单可能已经把付款信息（订单号）交给了客户。只把本地订单标为关闭不够，客户仍能在渠道付款，
// 钱到账后订单却无法履约。所以官方渠道（支付宝、微信）先请求渠道关单，再用验签的查单结果确认渠道交易的最终状态：
//   - 渠道没有这笔交易或已关闭：本地订单标为已关闭；
//   - 渠道已付款：按付款确认履约（金额必须一致），不关单；
//   - 渠道仍未关闭、已退款或查询失败：拒绝，稍后重试或人工核对。
// 线下收款和通用回调渠道没有远端交易，只关闭本地订单。

// officialPaymentProviderCodes 是有远端交易、需要先关单的渠道。
var officialPaymentProviderCodes = []string{"alipay", "wechat_pay"}

type remoteTradeState int

const (
	remoteTradeNotFound remoteTradeState = iota + 1
	remoteTradeOpen
	remoteTradeClosed
	remoteTradePaid
)

type remoteTrade struct {
	State           remoteTradeState
	AmountCents     int64
	ProviderTradeNo string
}

func orderCloseConfigs(ctx context.Context) ([]paymentProviderConfig, error) {
	configs := make([]paymentProviderConfig, 0, len(officialPaymentProviderCodes))
	for _, code := range officialPaymentProviderCodes {
		cfg, err := paymentProviderConfigFromCtx(ctx, code)
		if err != nil {
			return nil, err
		}
		configs = append(configs, cfg)
	}
	return configs, nil
}

// OrderClose 关闭待支付订单；渠道已付款时按付款确认，返回已支付状态。
func (s *sCommerce) OrderClose(ctx context.Context, req *model.CommerceOrderCloseInput) (*model.CommerceOrderPayOutput, error) {
	if err := operlog.Require(ctx); err != nil {
		return nil, err
	}
	configs, err := orderCloseConfigs(ctx)
	if err != nil {
		return nil, err
	}
	result, err := s.closeOrder(ctx, req.OrderId, configs)
	if err != nil {
		return nil, err
	}
	operlog.Record(ctx, "commerce_order", "close", req.OrderId, nil, map[string]any{"status": result.Status})
	return result, nil
}

func (s *sCommerce) closeOrder(ctx context.Context, orderId string, configs []paymentProviderConfig) (*model.CommerceOrderPayOutput, error) {
	var order struct {
		Id          string `json:"id"`
		OrderNo     string `json:"order_no"`
		AmountCents int64  `json:"amount_cents"`
		Status      int    `json:"status"`
	}
	if err := pgmodel.Public(ctx, dao.TenantOrder).Fields("id, order_no, amount_cents, status").
		Where(do.TenantOrder{Id: orderId}).WhereNull("deleted_at").Scan(&order); err != nil && !pgmodel.IsNoRows(err) {
		return nil, err
	}
	switch {
	case order.Id == "":
		return nil, commerceInputError("commerce.order_not_found")
	case order.Status == commerceOrderStatusPaid:
		return nil, commerceInputError("commerce.order_paid_cannot_close")
	case order.Status == commerceOrderStatusClosed:
		return &model.CommerceOrderPayOutput{OrderId: order.Id, Status: commerceOrderStatusClosed}, nil
	}
	for _, cfg := range configs {
		if !paymentProviderMayHoldTrade(cfg) {
			continue
		}
		trade, err := closeAndConfirmRemoteTrade(ctx, cfg, order.OrderNo)
		if err != nil {
			g.Log().Warningf(ctx, "关闭渠道订单失败 provider=%s order=%s error=%s", cfg.Code, order.Id, safelog.DiagnosticError(err))
			return nil, inputerror.New(consts.CodeError, "commerce.order_close_remote_failed")
		}
		switch trade.State {
		case remoteTradeOpen:
			return nil, inputerror.New(consts.CodeError, "commerce.order_close_remote_open")
		case remoteTradePaid:
			if trade.AmountCents != order.AmountCents {
				return nil, inputerror.New(consts.CodeError, "commerce.order_close_amount_mismatch")
			}
			tradeNo := strings.TrimSpace(trade.ProviderTradeNo)
			if tradeNo == "" {
				tradeNo = order.OrderNo
			}
			return s.completeOrderPayment(ctx, order.Id, cfg.Code, tradeNo, nil)
		}
	}
	status := commerceOrderStatusClosed
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		result, err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).
			Where(do.TenantOrder{Id: order.Id, Status: commerceOrderStatusPending}).WhereNull("deleted_at").
			Data(do.TenantOrder{Status: commerceOrderStatusClosed, UpdatedBy: bizctx.UserID(ctx)}).Update()
		if err != nil {
			return err
		}
		if affected, _ := result.RowsAffected(); affected == 1 {
			return nil
		}
		// 并发的付款回调可能刚把订单确认为已支付：返回订单现在的状态。
		current, err := pgmodel.PublicTX(ctx, tx, dao.TenantOrder).Fields("status").Where(do.TenantOrder{Id: order.Id}).Value()
		if err != nil {
			return err
		}
		status = current.Int()
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &model.CommerceOrderPayOutput{OrderId: order.Id, Status: status}, nil
}

// commerceInputError 创建参数或业务校验不通过的报错；key 是翻译表里的编码（commerce.*）。
func commerceInputError(key string) error {
	return inputerror.Invalid(key)
}

// paymentProviderMayHoldTrade 判断渠道上可能有这笔订单的交易：渠道启用，或停用后仍保留着商户号。
// 既未启用又没有商户号的渠道签不出请求，也就不可能有交易，跳过。
func paymentProviderMayHoldTrade(cfg paymentProviderConfig) bool {
	if cfg.Enabled {
		return true
	}
	switch normalizePaymentProviderCode(cfg.Code) {
	case "alipay":
		return strings.TrimSpace(cfg.AppId) != ""
	case "wechat_pay":
		return strings.TrimSpace(cfg.MchId) != ""
	default:
		return false
	}
}

// closeAndConfirmRemoteTrade 先请求渠道关单，再查单确认最终状态。关单响应只表示请求已受理，结论以验签的查单结果为准。
func closeAndConfirmRemoteTrade(ctx context.Context, cfg paymentProviderConfig, orderNo string) (remoteTrade, error) {
	if err := closeRemoteTrade(ctx, cfg, orderNo); err != nil {
		return remoteTrade{}, err
	}
	return queryRemoteTrade(ctx, cfg, orderNo)
}

func closeRemoteTrade(ctx context.Context, cfg paymentProviderConfig, orderNo string) error {
	switch normalizePaymentProviderCode(cfg.Code) {
	case "alipay":
		bizContent, err := json.Marshal(map[string]string{"out_trade_no": orderNo})
		if err != nil {
			return err
		}
		requestURL, form, err := buildAlipayGatewayRequest(cfg, "alipay.trade.close", string(bizContent), time.Now())
		if err != nil {
			return err
		}
		resp, err := exchangePaymentProviderHTTP(ctx, paymentProviderHTTPRequest{Method: http.MethodPost, Url: requestURL, Body: form.Encode(), ContentType: "application/x-www-form-urlencoded"})
		if err != nil {
			return err
		}
		if resp.StatusCode >= http.StatusInternalServerError {
			return paymentProviderRemoteError("commerce.alipay_close_http_status", i18n.Params{"status": resp.StatusCode})
		}
		var res struct {
			Response struct {
				Code    string `json:"code"`
				SubCode string `json:"sub_code"`
			} `json:"alipay_trade_close_response"`
		}
		if err := json.Unmarshal(resp.Body, &res); err != nil {
			return err
		}
		// 交易不存在、已付款或已关闭时关单会失败，交给随后的查单判断。
		switch {
		case res.Response.Code == "10000", res.Response.SubCode == "ACQ.TRADE_NOT_EXIST", res.Response.SubCode == "ACQ.TRADE_STATUS_ERROR":
			return nil
		default:
			return paymentProviderRemoteError("commerce.alipay_close_failed", i18n.Params{"code": res.Response.SubCode})
		}
	case "wechat_pay":
		baseURL, err := wechatPayBaseURL(cfg)
		if err != nil {
			return err
		}
		canonicalURL := "/v3/pay/transactions/out-trade-no/" + url.PathEscape(orderNo) + "/close"
		body, err := json.Marshal(map[string]string{"mchid": strings.TrimSpace(cfg.MchId)})
		if err != nil {
			return err
		}
		authorization, err := buildWechatPayAuthorization(cfg, http.MethodPost, canonicalURL, string(body), newPaymentProviderNonce(), strconv.FormatInt(time.Now().Unix(), 10))
		if err != nil {
			return err
		}
		resp, err := exchangePaymentProviderHTTP(ctx, paymentProviderHTTPRequest{Method: http.MethodPost, Url: baseURL + canonicalURL, Body: string(body), ContentType: "application/json", Authorization: authorization})
		if err != nil {
			return err
		}
		// 204 表示已关单；4xx 是订单不存在、已支付等业务结果，交给随后的查单判断；5xx 稍后重试。
		if resp.StatusCode >= http.StatusInternalServerError {
			return paymentProviderRemoteError("commerce.wechat_pay_close_http_status", i18n.Params{"status": resp.StatusCode})
		}
		return nil
	default:
		return nil
	}
}

func queryRemoteTrade(ctx context.Context, cfg paymentProviderConfig, orderNo string) (remoteTrade, error) {
	switch normalizePaymentProviderCode(cfg.Code) {
	case "alipay":
		req, err := buildAlipayQueryRequest(cfg, orderNo)
		if err != nil {
			return remoteTrade{}, err
		}
		resp, err := doPaymentProviderHTTPRequest(ctx, req)
		if err != nil {
			return remoteTrade{}, err
		}
		if err := verifyAlipayGatewayResponse(cfg, resp.Body, "alipay_trade_query_response"); err != nil {
			return remoteTrade{}, err
		}
		return parseAlipayRemoteTrade(resp.Body)
	case "wechat_pay":
		req, err := buildWechatPayQueryRequest(cfg, orderNo, newPaymentProviderNonce(), strconv.FormatInt(time.Now().Unix(), 10))
		if err != nil {
			return remoteTrade{}, err
		}
		resp, err := exchangePaymentProviderHTTP(ctx, req)
		if err != nil {
			return remoteTrade{}, err
		}
		if resp.StatusCode >= http.StatusInternalServerError {
			return remoteTrade{}, paymentProviderRemoteError("commerce.wechat_pay_query_http_status", i18n.Params{"status": resp.StatusCode})
		}
		if err := verifyWechatPayResponse(cfg, resp); err != nil {
			return remoteTrade{}, err
		}
		return parseWechatPayRemoteTrade(resp.StatusCode, resp.Body)
	default:
		return remoteTrade{State: remoteTradeNotFound}, nil
	}
}

func parseAlipayRemoteTrade(body []byte) (remoteTrade, error) {
	var res struct {
		Response struct {
			Code        string `json:"code"`
			SubCode     string `json:"sub_code"`
			TradeNo     string `json:"trade_no"`
			TradeStatus string `json:"trade_status"`
			TotalAmount string `json:"total_amount"`
		} `json:"alipay_trade_query_response"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return remoteTrade{}, err
	}
	if res.Response.Code != "10000" {
		if res.Response.SubCode == "ACQ.TRADE_NOT_EXIST" {
			return remoteTrade{State: remoteTradeNotFound}, nil
		}
		return remoteTrade{}, paymentProviderRemoteError("commerce.alipay_query_failed", i18n.Params{"code": res.Response.SubCode})
	}
	amountCents, err := yuanToCents(res.Response.TotalAmount)
	if err != nil {
		return remoteTrade{}, err
	}
	trade := remoteTrade{AmountCents: amountCents, ProviderTradeNo: res.Response.TradeNo}
	switch res.Response.TradeStatus {
	case "WAIT_BUYER_PAY":
		trade.State = remoteTradeOpen
	case "TRADE_CLOSED":
		// 未付款超时关闭或付款后全额退款，两种情况本地订单都不应再履约。
		trade.State = remoteTradeClosed
	case "TRADE_SUCCESS", "TRADE_FINISHED":
		trade.State = remoteTradePaid
	default:
		return remoteTrade{}, paymentProviderRemoteError("commerce.alipay_trade_status_unknown", i18n.Params{"status": res.Response.TradeStatus})
	}
	return trade, nil
}

func parseWechatPayRemoteTrade(statusCode int, body []byte) (remoteTrade, error) {
	if statusCode == http.StatusNotFound {
		var res struct {
			Code string `json:"code"`
		}
		if err := json.Unmarshal(body, &res); err == nil && res.Code == "ORDER_NOT_EXIST" {
			return remoteTrade{State: remoteTradeNotFound}, nil
		}
	}
	if statusCode != http.StatusOK {
		return remoteTrade{}, paymentProviderRemoteError("commerce.wechat_pay_query_http_status", i18n.Params{"status": statusCode})
	}
	var res struct {
		TransactionId string `json:"transaction_id"`
		TradeState    string `json:"trade_state"`
		Amount        struct {
			Total int64 `json:"total"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return remoteTrade{}, err
	}
	trade := remoteTrade{AmountCents: res.Amount.Total, ProviderTradeNo: res.TransactionId}
	switch res.TradeState {
	case "NOTPAY", "USERPAYING":
		trade.State = remoteTradeOpen
	case "CLOSED", "REVOKED", "PAYERROR":
		trade.State = remoteTradeClosed
	case "SUCCESS":
		trade.State = remoteTradePaid
	default:
		// REFUND（转入退款）等状态说明付过款又退了，需要人工核对。
		return remoteTrade{}, paymentProviderRemoteError("commerce.wechat_pay_trade_status_review", i18n.Params{"status": res.TradeState})
	}
	return trade, nil
}
