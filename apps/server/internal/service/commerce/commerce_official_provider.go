package commerce

import (
	"bytes"
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"vogo/internal/consts"
	"vogo/internal/security/outboundhttp"
)

const (
	defaultAlipayGatewayURL = "https://openapi.alipay.com/gateway.do"
	defaultWechatPayBaseURL = "https://api.mch.weixin.qq.com"
)

// paymentProviderHosts 是支付渠道网关、接口地址允许的主机（含沙箱），写死在代码里。请求带商户签名和 app_auth_token，
// 地址只要能指到别的主机就能把它们送出去，所以不能只靠拦内网。
var paymentProviderHosts = map[string][]string{
	"alipay":     {"openapi.alipay.com", "openapi-sandbox.dl.alipaydev.com", "openapi.alipaydev.com"},
	"wechat_pay": {"api.mch.weixin.qq.com", "api2.mch.weixin.qq.com"},
}

// validatePaymentProviderURL 要求地址是 https、默认端口、主机在 paymentProviderHosts[code] 内；空值表示使用默认地址。
func validatePaymentProviderURL(code, raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Scheme == "https" && parsed.User == nil && (parsed.Port() == "" || parsed.Port() == "443") {
		host := strings.ToLower(parsed.Hostname())
		for _, allowed := range paymentProviderHosts[code] {
			if host == allowed {
				return nil
			}
		}
	}
	return paymentProviderConfigError("支付渠道地址只能是该渠道官方的 https 地址")
}

func alipayGatewayURL(cfg paymentProviderConfig) (string, error) {
	gatewayURL := strings.TrimSpace(cfg.GatewayUrl)
	if gatewayURL == "" {
		gatewayURL = defaultAlipayGatewayURL
	}
	return gatewayURL, validatePaymentProviderURL("alipay", gatewayURL)
}

func wechatPayBaseURL(cfg paymentProviderConfig) (string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseUrl), "/")
	if baseURL == "" {
		baseURL = defaultWechatPayBaseURL
	}
	return baseURL, validatePaymentProviderURL("wechat_pay", baseURL)
}

// paymentProviderHTTPClient 走出站安全策略（拦内网、连接时重新解析并校验 IP），不跟随重定向：
// 307/308 会把带签名的请求体原样发往新地址，3xx 按渠道返回异常处理。
var paymentProviderHTTPClient = newPaymentProviderHTTPClient()

func newPaymentProviderHTTPClient() *http.Client {
	policy, err := outboundhttp.NewPolicy(nil, nil)
	if err != nil {
		return &http.Client{Transport: failedPaymentTransport{err: err}}
	}
	client := outboundhttp.NewClient(policy, 15*time.Second)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

type failedPaymentTransport struct{ err error }

func (t failedPaymentTransport) RoundTrip(*http.Request) (*http.Response, error) { return nil, t.err }

type paymentProviderHTTPRequest struct {
	Method        string
	Url           string
	Body          string
	ContentType   string
	Authorization string
}

type paymentProviderHTTPResponse struct {
	StatusCode int
	Body       []byte
	Header     http.Header
}

type paymentProviderRefundRequest struct {
	OrderNo          string
	ProviderTradeNo  string
	RefundNo         string
	Reason           string
	Currency         string
	Nonce            string
	Timestamp        string
	AmountCents      int64
	OrderAmountCents int64
}

type paymentProviderQueryResult struct {
	Paid            bool
	AmountCents     int64
	ProviderTradeNo string
	Raw             string
}

func isOfficialPaymentProvider(provider string) bool {
	switch normalizePaymentProviderCode(provider) {
	case "alipay", "wechat_pay":
		return true
	default:
		return false
	}
}

func alipayCanonicalString(values url.Values) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		if key == "sign" {
			continue
		}
		value := values.Get(key)
		if strings.TrimSpace(value) == "" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, key+"="+values.Get(key))
	}
	return strings.Join(pairs, "&")
}

func alipayNotifyCanonicalString(values map[string]string) string {
	keys := make([]string, 0, len(values))
	for key, value := range values {
		if key == "sign" || key == "sign_type" || strings.TrimSpace(value) == "" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)

	pairs := make([]string, 0, len(keys))
	for _, key := range keys {
		pairs = append(pairs, key+"="+values[key])
	}
	return strings.Join(pairs, "&")
}

func buildAlipayGatewayRequest(cfg paymentProviderConfig, method, bizContent string, now time.Time) (string, url.Values, error) {
	if strings.TrimSpace(cfg.AppId) == "" || strings.TrimSpace(cfg.PrivateKey) == "" {
		return "", nil, paymentProviderConfigError("支付宝配置不完整")
	}
	gatewayURL, err := alipayGatewayURL(cfg)
	if err != nil {
		return "", nil, err
	}
	if now.IsZero() {
		now = time.Now()
	}

	form := url.Values{}
	form.Set("app_id", strings.TrimSpace(cfg.AppId))
	form.Set("method", strings.TrimSpace(method))
	form.Set("format", "json")
	form.Set("charset", "UTF-8")
	form.Set("sign_type", "RSA2")
	form.Set("timestamp", now.Format("2006-01-02 15:04:05"))
	form.Set("version", "1.0")
	form.Set("biz_content", strings.TrimSpace(bizContent))
	if strings.TrimSpace(cfg.NotifyUrl) != "" {
		form.Set("notify_url", strings.TrimSpace(cfg.NotifyUrl))
	}
	if strings.TrimSpace(cfg.AppAuthToken) != "" {
		form.Set("app_auth_token", strings.TrimSpace(cfg.AppAuthToken))
	}

	signature, err := signSHA256WithRSA(cfg.PrivateKey, alipayCanonicalString(form))
	if err != nil {
		return "", nil, err
	}
	form.Set("sign", signature)
	return gatewayURL, form, nil
}

func buildAlipayQueryRequest(cfg paymentProviderConfig, orderNo string) (paymentProviderHTTPRequest, error) {
	bizContent, err := json.Marshal(map[string]string{"out_trade_no": orderNo})
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	requestURL, form, err := buildAlipayGatewayRequest(cfg, "alipay.trade.query", string(bizContent), time.Now())
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	return paymentProviderHTTPRequest{
		Method:      http.MethodPost,
		Url:         requestURL,
		Body:        form.Encode(),
		ContentType: "application/x-www-form-urlencoded",
	}, nil
}

func buildAlipayRefundRequest(cfg paymentProviderConfig, req paymentProviderRefundRequest) (paymentProviderHTTPRequest, error) {
	payload := map[string]string{
		"out_trade_no":   req.OrderNo,
		"refund_amount":  centsToYuan(req.AmountCents),
		"out_request_no": req.RefundNo,
	}
	if strings.TrimSpace(req.Reason) != "" {
		payload["refund_reason"] = strings.TrimSpace(req.Reason)
	}
	if strings.TrimSpace(req.ProviderTradeNo) != "" {
		payload["trade_no"] = strings.TrimSpace(req.ProviderTradeNo)
	}
	bizContent, err := json.Marshal(payload)
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	requestURL, form, err := buildAlipayGatewayRequest(cfg, "alipay.trade.refund", string(bizContent), time.Now())
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	return paymentProviderHTTPRequest{
		Method:      http.MethodPost,
		Url:         requestURL,
		Body:        form.Encode(),
		ContentType: "application/x-www-form-urlencoded",
	}, nil
}

func buildWechatPayAuthorization(cfg paymentProviderConfig, method, canonicalURL, body, nonce, timestamp string) (string, error) {
	if strings.TrimSpace(cfg.MchId) == "" || strings.TrimSpace(cfg.MerchantSerialNo) == "" || strings.TrimSpace(cfg.MerchantPrivateKey) == "" {
		return "", paymentProviderConfigError("微信支付配置不完整")
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	message := method + "\n" + canonicalURL + "\n" + timestamp + "\n" + nonce + "\n" + body + "\n"
	signature, err := signSHA256WithRSA(cfg.MerchantPrivateKey, message)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		`WECHATPAY2-SHA256-RSA2048 mchid="%s",nonce_str="%s",timestamp="%s",serial_no="%s",signature="%s"`,
		strings.TrimSpace(cfg.MchId),
		nonce,
		timestamp,
		strings.TrimSpace(cfg.MerchantSerialNo),
		signature,
	), nil
}

func buildWechatPayQueryRequest(cfg paymentProviderConfig, orderNo, nonce, timestamp string) (paymentProviderHTTPRequest, error) {
	baseURL, err := wechatPayBaseURL(cfg)
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	canonicalURL := "/v3/pay/transactions/out-trade-no/" + url.PathEscape(orderNo) + "?mchid=" + url.QueryEscape(strings.TrimSpace(cfg.MchId))
	authorization, err := buildWechatPayAuthorization(cfg, http.MethodGet, canonicalURL, "", nonce, timestamp)
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	return paymentProviderHTTPRequest{
		Method:        http.MethodGet,
		Url:           baseURL + canonicalURL,
		Authorization: authorization,
	}, nil
}

func buildWechatPayRefundRequest(cfg paymentProviderConfig, req paymentProviderRefundRequest) (paymentProviderHTTPRequest, error) {
	baseURL, err := wechatPayBaseURL(cfg)
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	currency := strings.ToUpper(strings.TrimSpace(req.Currency))
	if currency == "" {
		currency = "CNY"
	}
	payload := map[string]interface{}{
		"out_trade_no":  req.OrderNo,
		"out_refund_no": req.RefundNo,
		"reason":        strings.TrimSpace(req.Reason),
		"notify_url":    strings.TrimSpace(cfg.NotifyUrl),
		"amount":        map[string]interface{}{"refund": req.AmountCents, "total": req.OrderAmountCents, "currency": currency},
	}
	for key, value := range payload {
		switch v := value.(type) {
		case string:
			if strings.TrimSpace(v) == "" {
				delete(payload, key)
			}
		case []interface{}:
			if len(v) == 0 {
				delete(payload, key)
			}
		}
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	body := string(bodyBytes)
	canonicalURL := "/v3/refund/domestic/refunds"
	authorization, err := buildWechatPayAuthorization(cfg, http.MethodPost, canonicalURL, body, req.Nonce, req.Timestamp)
	if err != nil {
		return paymentProviderHTTPRequest{}, err
	}
	return paymentProviderHTTPRequest{
		Method:        http.MethodPost,
		Url:           baseURL + canonicalURL,
		Body:          body,
		ContentType:   "application/json",
		Authorization: authorization,
	}, nil
}

func queryPaymentProvider(ctx context.Context, cfg paymentProviderConfig, orderNo string) (paymentProviderQueryResult, error) {
	switch normalizePaymentProviderCode(cfg.Code) {
	case "alipay":
		req, err := buildAlipayQueryRequest(cfg, orderNo)
		if err != nil {
			return paymentProviderQueryResult{}, err
		}
		resp, err := doPaymentProviderHTTPRequest(ctx, req)
		if err != nil {
			return paymentProviderQueryResult{}, err
		}
		if err := verifyAlipayGatewayResponse(cfg, resp.Body, "alipay_trade_query_response"); err != nil {
			return paymentProviderQueryResult{}, err
		}
		return parseAlipayTradeQueryResponse(resp.Body)
	case "wechat_pay":
		req, err := buildWechatPayQueryRequest(cfg, orderNo, newPaymentProviderNonce(), strconv.FormatInt(time.Now().Unix(), 10))
		if err != nil {
			return paymentProviderQueryResult{}, err
		}
		resp, err := doPaymentProviderHTTPRequest(ctx, req)
		if err != nil {
			return paymentProviderQueryResult{}, err
		}
		if err := verifyWechatPayResponse(cfg, resp); err != nil {
			return paymentProviderQueryResult{}, err
		}
		return parseWechatPayTradeQueryResponse(resp.Body)
	default:
		return paymentProviderQueryResult{}, nil
	}
}

func refundPaymentProvider(ctx context.Context, cfg paymentProviderConfig, req paymentProviderRefundRequest) (paymentProviderRefundResult, error) {
	req.Currency = normalizeCommerceCurrency(req.Currency)
	req.Nonce = strings.TrimSpace(req.Nonce)
	if req.Nonce == "" {
		req.Nonce = newPaymentProviderNonce()
	}
	req.Timestamp = strings.TrimSpace(req.Timestamp)
	if req.Timestamp == "" {
		req.Timestamp = strconv.FormatInt(time.Now().Unix(), 10)
	}

	switch normalizePaymentProviderCode(cfg.Code) {
	case "alipay":
		httpReq, err := buildAlipayRefundRequest(cfg, req)
		if err != nil {
			return paymentProviderRefundResult{}, err
		}
		resp, err := doPaymentProviderHTTPRequest(ctx, httpReq)
		if err != nil {
			return paymentProviderRefundResult{}, err
		}
		if err := verifyAlipayGatewayResponse(cfg, resp.Body, "alipay_trade_refund_response"); err != nil {
			return paymentProviderRefundResult{}, err
		}
		if err := assertAlipayTradeRefundResponse(resp.Body); err != nil {
			return paymentProviderRefundResult{}, err
		}
		return successfulRefundResult(req), nil
	case "wechat_pay":
		if strings.TrimSpace(cfg.PlatformPublicKey) == "" {
			return paymentProviderRefundResult{}, paymentProviderConfigError("微信支付平台公钥未配置")
		}
		httpReq, err := buildWechatPayRefundRequest(cfg, req)
		if err != nil {
			return paymentProviderRefundResult{}, err
		}
		resp, err := doPaymentProviderHTTPRequest(ctx, httpReq)
		if err != nil {
			return paymentProviderRefundResult{}, err
		}
		if err := verifyWechatPayResponse(cfg, resp); err != nil {
			return paymentProviderRefundResult{}, err
		}
		return parseWechatPayRefundResponse(resp.Body, false)
	default:
		return successfulRefundResult(req), nil
	}
}

func (s *sCommerce) AlipayCallback(ctx context.Context, form map[string]string) error {
	cfg, err := paymentProviderConfigFromCtx(ctx, "alipay")
	if err != nil {
		return err
	}
	if !cfg.Enabled {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付渠道未启用")
	}
	if strings.TrimSpace(cfg.AlipayPublicKey) == "" {
		return paymentProviderConfigError("支付宝公钥未配置")
	}
	if strings.TrimSpace(cfg.AppId) != "" && strings.TrimSpace(form["app_id"]) != strings.TrimSpace(cfg.AppId) {
		return paymentProviderRemoteError("支付宝通知 app_id 不匹配")
	}
	if strings.ToUpper(strings.TrimSpace(form["sign_type"])) != "RSA2" {
		return paymentProviderRemoteError("支付宝通知签名算法不支持")
	}
	if err := verifySHA256WithRSA(cfg.AlipayPublicKey, alipayNotifyCanonicalString(form), form["sign"], "支付宝通知签名无效"); err != nil {
		return err
	}
	tradeStatus := strings.TrimSpace(form["trade_status"])
	if tradeStatus != "TRADE_SUCCESS" && tradeStatus != "TRADE_FINISHED" {
		return nil
	}
	amountCents, err := yuanToCents(form["total_amount"])
	if err != nil {
		return err
	}
	_, err = s.completeOrderPaymentByOrderNo(ctx, cfg.Code, form["out_trade_no"], form["trade_no"], amountCents)
	return err
}

func (s *sCommerce) WechatPayCallback(ctx context.Context, header http.Header, body []byte) error {
	cfg, err := paymentProviderConfigFromCtx(ctx, "wechat_pay")
	if err != nil {
		return err
	}
	if strings.TrimSpace(cfg.PlatformPublicKey) == "" {
		return paymentProviderConfigError("微信支付平台公钥未配置")
	}
	if err := verifyWechatPaySignedMessage(cfg.PlatformPublicKey, header, body, "微信支付通知签名无效"); err != nil {
		return err
	}

	var notification struct {
		EventType string `json:"event_type"`
		Resource  struct {
			Algorithm      string `json:"algorithm"`
			Ciphertext     string `json:"ciphertext"`
			Nonce          string `json:"nonce"`
			AssociatedData string `json:"associated_data"`
		} `json:"resource"`
	}
	if err := json.Unmarshal(body, &notification); err != nil {
		return err
	}
	if !cfg.Enabled && notification.EventType == "TRANSACTION.SUCCESS" {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "支付渠道未启用")
	}
	if notification.EventType != "TRANSACTION.SUCCESS" && notification.EventType != "REFUND.SUCCESS" && notification.EventType != "REFUND.CLOSED" && notification.EventType != "REFUND.ABNORMAL" {
		return nil
	}
	if notification.Resource.Algorithm != "AEAD_AES_256_GCM" {
		return paymentProviderRemoteError("微信支付通知加密算法不支持")
	}
	plainBody, err := decryptWechatPayResource(cfg.ApiV3Key, notification.Resource.Ciphertext, notification.Resource.Nonce, notification.Resource.AssociatedData)
	if err != nil {
		return err
	}
	if strings.HasPrefix(notification.EventType, "REFUND.") {
		result, err := parseWechatRefundNotification(cfg, notification.EventType, plainBody)
		if err != nil {
			return err
		}
		return acceptWechatRefundNotification(ctx, result)
	}
	var trade struct {
		OutTradeNo    string `json:"out_trade_no"`
		TransactionId string `json:"transaction_id"`
		TradeState    string `json:"trade_state"`
		Amount        struct {
			Total int64 `json:"total"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(plainBody, &trade); err != nil {
		return err
	}
	if trade.TradeState != "SUCCESS" {
		return nil
	}
	_, err = s.completeOrderPaymentByOrderNo(ctx, cfg.Code, trade.OutTradeNo, trade.TransactionId, trade.Amount.Total)
	return err
}

// doPaymentProviderHTTPRequest 发送渠道请求，非 2xx 响应按渠道异常返回错误。
func doPaymentProviderHTTPRequest(ctx context.Context, req paymentProviderHTTPRequest) (paymentProviderHTTPResponse, error) {
	resp, err := exchangePaymentProviderHTTP(ctx, req)
	if err != nil {
		return paymentProviderHTTPResponse{}, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return paymentProviderHTTPResponse{}, paymentProviderRemoteError(fmt.Sprintf("支付渠道返回异常状态: %d, %s", resp.StatusCode, truncatePaymentProviderBody(resp.Body)))
	}
	return resp, nil
}

// exchangePaymentProviderHTTP 发送渠道请求并原样返回状态码、正文和响应头（正文最多 1MB），由调用方按渠道协议解释非 2xx 响应。
func exchangePaymentProviderHTTP(ctx context.Context, req paymentProviderHTTPRequest) (paymentProviderHTTPResponse, error) {
	httpReq, err := http.NewRequestWithContext(ctx, req.Method, req.Url, strings.NewReader(req.Body))
	if err != nil {
		return paymentProviderHTTPResponse{}, err
	}
	if strings.TrimSpace(req.ContentType) != "" {
		httpReq.Header.Set("Content-Type", req.ContentType)
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "vogo-payment-provider/1.0")
	if strings.TrimSpace(req.Authorization) != "" {
		httpReq.Header.Set("Authorization", req.Authorization)
	}

	resp, err := paymentProviderHTTPClient.Do(httpReq)
	if err != nil {
		return paymentProviderHTTPResponse{}, paymentProviderRemoteError("支付渠道请求失败")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return paymentProviderHTTPResponse{}, err
	}
	return paymentProviderHTTPResponse{StatusCode: resp.StatusCode, Body: body, Header: resp.Header}, nil
}

func parseAlipayTradeQueryResponse(body []byte) (paymentProviderQueryResult, error) {
	var res struct {
		Response struct {
			Code        string `json:"code"`
			Msg         string `json:"msg"`
			SubCode     string `json:"sub_code"`
			SubMsg      string `json:"sub_msg"`
			TradeNo     string `json:"trade_no"`
			TradeStatus string `json:"trade_status"`
			TotalAmount string `json:"total_amount"`
		} `json:"alipay_trade_query_response"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return paymentProviderQueryResult{}, err
	}
	if res.Response.Code != "10000" {
		return paymentProviderQueryResult{}, paymentProviderRemoteError(alipayBusinessErrorMessage(res.Response.Msg, res.Response.SubCode, res.Response.SubMsg))
	}
	amountCents, err := yuanToCents(res.Response.TotalAmount)
	if err != nil {
		return paymentProviderQueryResult{}, err
	}
	paid := res.Response.TradeStatus == "TRADE_SUCCESS" || res.Response.TradeStatus == "TRADE_FINISHED"
	return paymentProviderQueryResult{
		Paid:            paid,
		AmountCents:     amountCents,
		ProviderTradeNo: res.Response.TradeNo,
		Raw:             string(body),
	}, nil
}

func assertAlipayTradeRefundResponse(body []byte) error {
	var res struct {
		Response struct {
			Code    string `json:"code"`
			Msg     string `json:"msg"`
			SubCode string `json:"sub_code"`
			SubMsg  string `json:"sub_msg"`
		} `json:"alipay_trade_refund_response"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return err
	}
	if res.Response.Code != "10000" {
		return paymentProviderRemoteError(alipayBusinessErrorMessage(res.Response.Msg, res.Response.SubCode, res.Response.SubMsg))
	}
	return nil
}

func parseWechatPayTradeQueryResponse(body []byte) (paymentProviderQueryResult, error) {
	var res struct {
		TransactionId string `json:"transaction_id"`
		TradeState    string `json:"trade_state"`
		Amount        struct {
			Total int64 `json:"total"`
		} `json:"amount"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return paymentProviderQueryResult{}, err
	}
	return paymentProviderQueryResult{
		Paid:            res.TradeState == "SUCCESS",
		AmountCents:     res.Amount.Total,
		ProviderTradeNo: res.TransactionId,
		Raw:             string(body),
	}, nil
}

// verifyAlipayGatewayResponse 校验支付宝网关响应的签名；公钥未配置时拒绝，不采信未验签的结果。
func verifyAlipayGatewayResponse(cfg paymentProviderConfig, body []byte, responseKey string) error {
	if strings.TrimSpace(cfg.AlipayPublicKey) == "" {
		return paymentProviderConfigError("支付宝公钥未配置")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return err
	}
	responseBody, ok := raw[responseKey]
	if !ok || len(responseBody) == 0 {
		return paymentProviderRemoteError("支付宝响应缺少业务报文")
	}
	signBody, ok := raw["sign"]
	if !ok || len(signBody) == 0 {
		return paymentProviderRemoteError("支付宝响应缺少签名")
	}
	var signature string
	if err := json.Unmarshal(signBody, &signature); err != nil {
		return err
	}
	return verifySHA256WithRSA(cfg.AlipayPublicKey, string(responseBody), signature, "支付宝响应签名无效")
}

// verifyWechatPayResponse 校验微信支付响应的签名；平台公钥未配置时拒绝，不采信未验签的结果。
func verifyWechatPayResponse(cfg paymentProviderConfig, resp paymentProviderHTTPResponse) error {
	if strings.TrimSpace(cfg.PlatformPublicKey) == "" {
		return paymentProviderConfigError("微信支付平台公钥未配置")
	}
	return verifyWechatPaySignedMessage(cfg.PlatformPublicKey, resp.Header, resp.Body, "微信支付响应签名无效")
}

func verifyWechatPaySignedMessage(publicKey string, header http.Header, body []byte, errorMessage string) error {
	timestamp := strings.TrimSpace(header.Get("Wechatpay-Timestamp"))
	nonce := strings.TrimSpace(header.Get("Wechatpay-Nonce"))
	signature := strings.TrimSpace(header.Get("Wechatpay-Signature"))
	if timestamp == "" || nonce == "" || signature == "" {
		return paymentProviderRemoteError(errorMessage)
	}
	message := timestamp + "\n" + nonce + "\n" + string(body) + "\n"
	return verifySHA256WithRSA(publicKey, message, signature, errorMessage)
}

func signSHA256WithRSA(rawKey, message string) (string, error) {
	privateKey, err := parseRSAPrivateKey(rawKey)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256([]byte(message))
	signature, err := rsa.SignPKCS1v15(rand.Reader, privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(signature), nil
}

func verifySHA256WithRSA(rawKey, message, rawSignature, errorMessage string) error {
	publicKey, err := parseRSAPublicKey(rawKey)
	if err != nil {
		return err
	}
	signature, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rawSignature))
	if err != nil {
		return paymentProviderRemoteError(errorMessage)
	}
	digest := sha256.Sum256([]byte(message))
	if err := rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, digest[:], signature); err != nil {
		return paymentProviderRemoteError(errorMessage)
	}
	return nil
}

func parseRSAPrivateKey(rawKey string) (*rsa.PrivateKey, error) {
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		return nil, paymentProviderConfigError("支付私钥不能为空")
	}
	var keyBytes []byte
	if block, _ := pem.Decode([]byte(rawKey)); block != nil {
		keyBytes = block.Bytes
	} else {
		compact := strings.NewReplacer("\r", "", "\n", "", "\t", "", " ", "").Replace(rawKey)
		decoded, err := base64.StdEncoding.DecodeString(compact)
		if err != nil {
			return nil, paymentProviderConfigError("支付私钥格式无效")
		}
		keyBytes = decoded
	}

	if key, err := x509.ParsePKCS1PrivateKey(keyBytes); err == nil {
		return key, nil
	}
	key, err := x509.ParsePKCS8PrivateKey(keyBytes)
	if err != nil {
		return nil, paymentProviderConfigError("支付私钥格式无效")
	}
	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, paymentProviderConfigError("支付私钥必须是 RSA 私钥")
	}
	return rsaKey, nil
}

func parseRSAPublicKey(rawKey string) (*rsa.PublicKey, error) {
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		return nil, paymentProviderConfigError("支付平台公钥不能为空")
	}
	var keyBytes []byte
	var blockType string
	if block, _ := pem.Decode([]byte(rawKey)); block != nil {
		keyBytes = block.Bytes
		blockType = block.Type
	} else {
		compact := strings.NewReplacer("\r", "", "\n", "", "\t", "", " ", "").Replace(rawKey)
		decoded, err := base64.StdEncoding.DecodeString(compact)
		if err != nil {
			return nil, paymentProviderConfigError("支付平台公钥格式无效")
		}
		keyBytes = decoded
	}
	if blockType == "CERTIFICATE" {
		cert, err := x509.ParseCertificate(keyBytes)
		if err != nil {
			return nil, paymentProviderConfigError("支付平台证书格式无效")
		}
		publicKey, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok {
			return nil, paymentProviderConfigError("支付平台证书必须是 RSA 证书")
		}
		return publicKey, nil
	}
	if key, err := x509.ParsePKIXPublicKey(keyBytes); err == nil {
		publicKey, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, paymentProviderConfigError("支付平台公钥必须是 RSA 公钥")
		}
		return publicKey, nil
	}
	if key, err := x509.ParsePKCS1PublicKey(keyBytes); err == nil {
		return key, nil
	}
	return nil, paymentProviderConfigError("支付平台公钥格式无效")
}

func decryptWechatPayResource(apiV3Key, ciphertext, nonce, associatedData string) ([]byte, error) {
	if len([]byte(apiV3Key)) != 32 {
		return nil, paymentProviderConfigError("微信支付 APIv3 密钥长度必须为32字节")
	}
	cipherBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(ciphertext))
	if err != nil {
		return nil, paymentProviderRemoteError("微信支付通知密文格式无效")
	}
	block, err := aes.NewCipher([]byte(apiV3Key))
	if err != nil {
		return nil, err
	}
	aesGCM, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	plain, err := aesGCM.Open(nil, []byte(nonce), cipherBytes, []byte(associatedData))
	if err != nil {
		return nil, paymentProviderRemoteError("微信支付通知解密失败")
	}
	return plain, nil
}

func centsToYuan(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

func yuanToCents(amount string) (int64, error) {
	amount = strings.TrimSpace(amount)
	if amount == "" {
		return 0, paymentProviderRemoteError("支付渠道金额为空")
	}
	parts := strings.Split(amount, ".")
	if len(parts) > 2 {
		return 0, paymentProviderRemoteError("支付渠道金额格式无效")
	}
	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, paymentProviderRemoteError("支付渠道金额格式无效")
	}
	centPart := "00"
	if len(parts) == 2 {
		if len(parts[1]) > 2 {
			return 0, paymentProviderRemoteError("支付渠道金额精度超过分")
		}
		centPart = parts[1] + strings.Repeat("0", 2-len(parts[1]))
	}
	cents, err := strconv.ParseInt(centPart, 10, 64)
	if err != nil {
		return 0, paymentProviderRemoteError("支付渠道金额格式无效")
	}
	return yuan*100 + cents, nil
}

func newPaymentProviderNonce() string {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return fmt.Sprintf("%x", buf)
}

func paymentProviderConfigError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), message)
}

func paymentProviderRemoteError(message string) error {
	return gerror.NewCode(gcode.New(consts.CodeError, "", nil), message)
}

func alipayBusinessErrorMessage(msg, subCode, subMsg string) string {
	parts := []string{"支付宝返回失败"}
	if strings.TrimSpace(msg) != "" {
		parts = append(parts, strings.TrimSpace(msg))
	}
	if strings.TrimSpace(subCode) != "" {
		parts = append(parts, strings.TrimSpace(subCode))
	}
	if strings.TrimSpace(subMsg) != "" {
		parts = append(parts, strings.TrimSpace(subMsg))
	}
	return strings.Join(parts, ": ")
}

func truncatePaymentProviderBody(body []byte) string {
	body = bytes.TrimSpace(body)
	if len(body) > 256 {
		body = body[:256]
	}
	return string(body)
}
