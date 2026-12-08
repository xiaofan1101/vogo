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

	"vogo/internal/consts"
	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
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
	return paymentProviderConfigError("commerce.provider_url_not_official")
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
		return "", nil, paymentProviderConfigError("commerce.alipay_config_incomplete")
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
		return "", paymentProviderConfigError("commerce.wechat_pay_config_incomplete")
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
			return paymentProviderRefundResult{}, paymentProviderConfigError("commerce.wechat_pay_platform_key_missing")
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
		return inputerror.New(consts.CodeParamInvalid, "commerce.provider_disabled")
	}
	if strings.TrimSpace(cfg.AlipayPublicKey) == "" {
		return paymentProviderConfigError("commerce.alipay_public_key_missing")
	}
	if strings.TrimSpace(cfg.AppId) != "" && strings.TrimSpace(form["app_id"]) != strings.TrimSpace(cfg.AppId) {
		return paymentProviderRemoteError("commerce.alipay_notify_app_id_mismatch")
	}
	if strings.ToUpper(strings.TrimSpace(form["sign_type"])) != "RSA2" {
		return paymentProviderRemoteError("commerce.alipay_notify_sign_type_unsupported")
	}
	if err := verifySHA256WithRSA(cfg.AlipayPublicKey, alipayNotifyCanonicalString(form), form["sign"], "commerce.alipay_notify_signature_invalid"); err != nil {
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
		return paymentProviderConfigError("commerce.wechat_pay_platform_key_missing")
	}
	if err := verifyWechatPaySignedMessage(cfg.PlatformPublicKey, header, body, "commerce.wechat_pay_notify_signature_invalid"); err != nil {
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
		return inputerror.New(consts.CodeParamInvalid, "commerce.provider_disabled")
	}
	if notification.EventType != "TRANSACTION.SUCCESS" && notification.EventType != "REFUND.SUCCESS" && notification.EventType != "REFUND.CLOSED" && notification.EventType != "REFUND.ABNORMAL" {
		return nil
	}
	if notification.Resource.Algorithm != "AEAD_AES_256_GCM" {
		return paymentProviderRemoteError("commerce.wechat_pay_notify_algorithm_unsupported")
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
		return paymentProviderHTTPResponse{}, paymentProviderRemoteError("commerce.provider_http_status",
			i18n.Params{"status": resp.StatusCode, "body": truncatePaymentProviderBody(resp.Body)})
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
		return paymentProviderHTTPResponse{}, paymentProviderRemoteError("commerce.provider_request_failed")
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return paymentProviderHTTPResponse{}, err
	}
	return paymentProviderHTTPResponse{StatusCode: resp.StatusCode, Body: body, Header: resp.Header}, nil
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
		return alipayBusinessError(res.Response.Msg, res.Response.SubCode, res.Response.SubMsg)
	}
	return nil
}

// verifyAlipayGatewayResponse 校验支付宝网关响应的签名；公钥未配置时拒绝，不采信未验签的结果。
func verifyAlipayGatewayResponse(cfg paymentProviderConfig, body []byte, responseKey string) error {
	if strings.TrimSpace(cfg.AlipayPublicKey) == "" {
		return paymentProviderConfigError("commerce.alipay_public_key_missing")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return err
	}
	responseBody, ok := raw[responseKey]
	if !ok || len(responseBody) == 0 {
		return paymentProviderRemoteError("commerce.alipay_response_body_missing")
	}
	signBody, ok := raw["sign"]
	if !ok || len(signBody) == 0 {
		return paymentProviderRemoteError("commerce.alipay_response_sign_missing")
	}
	var signature string
	if err := json.Unmarshal(signBody, &signature); err != nil {
		return err
	}
	return verifySHA256WithRSA(cfg.AlipayPublicKey, string(responseBody), signature, "commerce.alipay_response_signature_invalid")
}

// verifyWechatPayResponse 校验微信支付响应的签名；平台公钥未配置时拒绝，不采信未验签的结果。
func verifyWechatPayResponse(cfg paymentProviderConfig, resp paymentProviderHTTPResponse) error {
	if strings.TrimSpace(cfg.PlatformPublicKey) == "" {
		return paymentProviderConfigError("commerce.wechat_pay_platform_key_missing")
	}
	return verifyWechatPaySignedMessage(cfg.PlatformPublicKey, resp.Header, resp.Body, "commerce.wechat_pay_response_signature_invalid")
}

func verifyWechatPaySignedMessage(publicKey string, header http.Header, body []byte, errorKey string) error {
	timestamp := strings.TrimSpace(header.Get("Wechatpay-Timestamp"))
	nonce := strings.TrimSpace(header.Get("Wechatpay-Nonce"))
	signature := strings.TrimSpace(header.Get("Wechatpay-Signature"))
	if timestamp == "" || nonce == "" || signature == "" {
		return paymentProviderRemoteError(errorKey)
	}
	message := timestamp + "\n" + nonce + "\n" + string(body) + "\n"
	return verifySHA256WithRSA(publicKey, message, signature, errorKey)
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

func verifySHA256WithRSA(rawKey, message, rawSignature, errorKey string) error {
	publicKey, err := parseRSAPublicKey(rawKey)
	if err != nil {
		return err
	}
	signature, err := base64.StdEncoding.DecodeString(strings.TrimSpace(rawSignature))
	if err != nil {
		return paymentProviderRemoteError(errorKey)
	}
	digest := sha256.Sum256([]byte(message))
	if err := rsa.VerifyPKCS1v15(publicKey, crypto.SHA256, digest[:], signature); err != nil {
		return paymentProviderRemoteError(errorKey)
	}
	return nil
}

func parseRSAPrivateKey(rawKey string) (*rsa.PrivateKey, error) {
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		return nil, paymentProviderConfigError("commerce.private_key_required")
	}
	var keyBytes []byte
	if block, _ := pem.Decode([]byte(rawKey)); block != nil {
		keyBytes = block.Bytes
	} else {
		compact := strings.NewReplacer("\r", "", "\n", "", "\t", "", " ", "").Replace(rawKey)
		decoded, err := base64.StdEncoding.DecodeString(compact)
		if err != nil {
			return nil, paymentProviderConfigError("commerce.private_key_invalid")
		}
		keyBytes = decoded
	}

	if key, err := x509.ParsePKCS1PrivateKey(keyBytes); err == nil {
		return key, nil
	}
	key, err := x509.ParsePKCS8PrivateKey(keyBytes)
	if err != nil {
		return nil, paymentProviderConfigError("commerce.private_key_invalid")
	}
	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, paymentProviderConfigError("commerce.private_key_not_rsa")
	}
	return rsaKey, nil
}

func parseRSAPublicKey(rawKey string) (*rsa.PublicKey, error) {
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" {
		return nil, paymentProviderConfigError("commerce.platform_public_key_required")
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
			return nil, paymentProviderConfigError("commerce.platform_public_key_invalid")
		}
		keyBytes = decoded
	}
	if blockType == "CERTIFICATE" {
		cert, err := x509.ParseCertificate(keyBytes)
		if err != nil {
			return nil, paymentProviderConfigError("commerce.platform_certificate_invalid")
		}
		publicKey, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok {
			return nil, paymentProviderConfigError("commerce.platform_certificate_not_rsa")
		}
		return publicKey, nil
	}
	if key, err := x509.ParsePKIXPublicKey(keyBytes); err == nil {
		publicKey, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, paymentProviderConfigError("commerce.platform_public_key_not_rsa")
		}
		return publicKey, nil
	}
	if key, err := x509.ParsePKCS1PublicKey(keyBytes); err == nil {
		return key, nil
	}
	return nil, paymentProviderConfigError("commerce.platform_public_key_invalid")
}

func decryptWechatPayResource(apiV3Key, ciphertext, nonce, associatedData string) ([]byte, error) {
	if len([]byte(apiV3Key)) != 32 {
		return nil, paymentProviderConfigError("commerce.wechat_pay_api_v3_key_length")
	}
	cipherBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(ciphertext))
	if err != nil {
		return nil, paymentProviderRemoteError("commerce.wechat_pay_notify_ciphertext_invalid")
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
		return nil, paymentProviderRemoteError("commerce.wechat_pay_notify_decrypt_failed")
	}
	return plain, nil
}

func centsToYuan(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

func yuanToCents(amount string) (int64, error) {
	amount = strings.TrimSpace(amount)
	if amount == "" {
		return 0, paymentProviderRemoteError("commerce.provider_amount_empty")
	}
	parts := strings.Split(amount, ".")
	if len(parts) > 2 {
		return 0, paymentProviderRemoteError("commerce.provider_amount_invalid")
	}
	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, paymentProviderRemoteError("commerce.provider_amount_invalid")
	}
	centPart := "00"
	if len(parts) == 2 {
		if len(parts[1]) > 2 {
			return 0, paymentProviderRemoteError("commerce.provider_amount_precision")
		}
		centPart = parts[1] + strings.Repeat("0", 2-len(parts[1]))
	}
	cents, err := strconv.ParseInt(centPart, 10, 64)
	if err != nil {
		return 0, paymentProviderRemoteError("commerce.provider_amount_invalid")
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

// paymentProviderConfigError 创建支付渠道配置不对的报错；key 是翻译表里的编码（commerce.*）。
func paymentProviderConfigError(key string) error {
	return inputerror.Invalid(key)
}

// paymentProviderRemoteError 创建支付渠道返回异常的报错；key 是翻译表里的编码（commerce.*），params 是文案参数。
// 这类报错不返回给调用方（按内部错误处理），只进服务器日志。
func paymentProviderRemoteError(key string, params ...i18n.Params) error {
	return inputerror.New(consts.CodeError, key, params...)
}

// alipayBusinessError 把支付宝的业务失败（msg、sub_code、sub_msg）放进报错参数。
func alipayBusinessError(msg, subCode, subMsg string) error {
	parts := make([]string, 0, 3)
	for _, part := range []string{msg, subCode, subMsg} {
		if strings.TrimSpace(part) != "" {
			parts = append(parts, strings.TrimSpace(part))
		}
	}
	if len(parts) == 0 {
		return paymentProviderRemoteError("commerce.alipay_failed")
	}
	return paymentProviderRemoteError("commerce.alipay_failed_detail", i18n.Params{"detail": strings.Join(parts, ": ")})
}

func truncatePaymentProviderBody(body []byte) string {
	body = bytes.TrimSpace(body)
	if len(body) > 256 {
		body = body[:256]
	}
	return string(body)
}
