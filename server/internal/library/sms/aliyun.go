package sms

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

// 阿里云短信 SendSms（API 版本 2017-05-25），使用 V3 签名 ACS3-HMAC-SHA256。
// 签名：https://help.aliyun.com/zh/sdk/product-overview/v3-request-structure-and-signature
// 接口：https://help.aliyun.com/zh/sms/developer-reference/api-dysmsapi-2017-05-25-sendsms
const (
	aliyunSMSAction      = "SendSms"
	aliyunSMSVersion     = "2017-05-25"
	aliyunSMSSuccessCode = "OK"
	// aliyunSMSThrottledPrefix 开头的错误码表示调用接口太频繁，请求没有处理。
	aliyunSMSThrottledPrefix = "Throttling"
	acs3SignatureAlgorithm   = "ACS3-HMAC-SHA256"
	acs3DateLayout           = "2006-01-02T15:04:05Z"
)

// aliyunSMSUncertainCodes 是阿里云表示服务端内部错误的返回码，无法确定短信是否已发出。
var aliyunSMSUncertainCodes = map[string]bool{"isp.SYSTEM_ERROR": true, "InternalError": true, "ServiceUnavailable": true}

// acs3Request 是参与阿里云 V3 签名的请求。Headers 是除 host 外参与签名的请求头（x-acs-*、content-type）。
type acs3Request struct {
	Method  string
	Host    string
	Path    string
	Query   map[string]string
	Headers map[string]string
	Body    []byte
}

// withContentHash 返回加上 x-acs-content-sha256 请求头的副本，不修改原请求。
func (r acs3Request) withContentHash() acs3Request {
	headers := make(map[string]string, len(r.Headers)+1)
	for key, value := range r.Headers {
		headers[strings.ToLower(key)] = value
	}
	headers["x-acs-content-sha256"] = sha256Hex(r.Body)
	r.Headers = headers
	return r
}

// acs3PercentEncode 按 RFC 3986 编码：字母、数字和 -_.~ 不编码，其余字节编码为 %XX（大写十六进制），空格为 %20。
func acs3PercentEncode(value string) string {
	var builder strings.Builder
	for _, char := range []byte(value) {
		if char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' ||
			char == '-' || char == '_' || char == '.' || char == '~' {
			builder.WriteByte(char)
			continue
		}
		fmt.Fprintf(&builder, "%%%02X", char)
	}
	return builder.String()
}

// acs3CanonicalQuery 按参数名升序排列，名称和值分别编码后以 = 连接、& 分隔。实际请求也使用这个查询串。
func acs3CanonicalQuery(query map[string]string) string {
	keys := make([]string, 0, len(query))
	for key := range query {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, acs3PercentEncode(key)+"="+acs3PercentEncode(query[key]))
	}
	return strings.Join(parts, "&")
}

// acs3CanonicalRequest 返回规范请求和 SignedHeaders。请求头需已含 x-acs-content-sha256。
func acs3CanonicalRequest(req acs3Request) (string, string) {
	headers := map[string]string{"host": req.Host}
	for key, value := range req.Headers {
		headers[strings.ToLower(key)] = strings.TrimSpace(value)
	}
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var builder strings.Builder
	builder.WriteString(req.Method + "\n" + req.Path + "\n" + acs3CanonicalQuery(req.Query) + "\n")
	for _, key := range keys {
		builder.WriteString(key + ":" + headers[key] + "\n")
	}
	signedHeaders := strings.Join(keys, ";")
	builder.WriteString("\n" + signedHeaders + "\n" + sha256Hex(req.Body))
	return builder.String(), signedHeaders
}

// acs3Authorization 计算 Authorization 请求头。请求头需已含 x-acs-content-sha256。
func acs3Authorization(accessKeyID, accessKeySecret string, req acs3Request) string {
	canonical, signedHeaders := acs3CanonicalRequest(req)
	stringToSign := acs3SignatureAlgorithm + "\n" + sha256Hex([]byte(canonical))
	signature := hex.EncodeToString(hmacSHA256([]byte(accessKeySecret), stringToSign))
	return acs3SignatureAlgorithm + " Credential=" + accessKeyID + ",SignedHeaders=" + signedHeaders + ",Signature=" + signature
}

func sendAliyunSMSWithConfig(ctx context.Context, prepared Message, phone string, channel Config, timeout time.Duration) (string, error) {
	if channel.AccessKeyID == "" || channel.AccessKeySecret == "" || channel.APIHost == "" {
		return "", smsProviderError("sms.provider_config_incomplete", smsProviderNameAliyun)
	}
	baseURL := "https://" + channel.APIHost + "/"
	return sendAliyunSMSRequest(ctx, smsOutboundClient(timeout), baseURL, channel.AccessKeyID, channel.AccessKeySecret, prepared, phone)
}

// aliyunSendSmsQuery 组装 SendSms 参数：按官方示例放在查询串中，请求体为空。
func aliyunSendSmsQuery(prepared Message, phone string) (map[string]string, error) {
	e164, err := smsE164Phone(phone)
	if err != nil {
		return nil, err
	}
	// 阿里云国内号码接受 86 前缀，国际号码格式为“国际区号+号码”，都不带 +。
	query := map[string]string{"PhoneNumbers": strings.TrimPrefix(e164, "+"), "SignName": prepared.Signature,
		"TemplateCode": prepared.ProviderTemplateID}
	if len(prepared.Variables) > 0 {
		param, err := json.Marshal(prepared.Variables)
		if err != nil {
			return nil, inputerror.Wrap(err, "sms.request_build_failed")
		}
		query["TemplateParam"] = string(param)
	}
	// 外部流水号带上发送请求标识，便于结果未确认时与阿里云对账。
	if prepared.RequestID != "" {
		query["OutId"] = prepared.RequestID
	}
	return query, nil
}

func sendAliyunSMSRequest(ctx context.Context, client *http.Client, baseURL, accessKeyID, accessKeySecret string, prepared Message, phone string) (string, error) {
	query, err := aliyunSendSmsQuery(prepared, phone)
	if err != nil {
		return "", err
	}
	endpoint, err := url.Parse(baseURL)
	if err != nil {
		return "", smsProviderError("sms.provider_endpoint_invalid", smsProviderNameAliyun)
	}
	nonce, err := smsSignatureNonce()
	if err != nil {
		return "", err
	}
	signed := acs3Request{Method: http.MethodPost, Host: endpoint.Host, Path: "/", Query: query, Headers: map[string]string{
		"x-acs-action": aliyunSMSAction, "x-acs-version": aliyunSMSVersion,
		"x-acs-date": time.Now().UTC().Format(acs3DateLayout), "x-acs-signature-nonce": nonce,
	}}.withContentHash()
	authorization := acs3Authorization(accessKeyID, accessKeySecret, signed)
	requestURL := url.URL{Scheme: endpoint.Scheme, Host: endpoint.Host, Path: "/", RawQuery: acs3CanonicalQuery(query)}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL.String(), nil)
	if err != nil {
		return "", inputerror.Wrap(err, "sms.request_build_failed")
	}
	for key, value := range signed.Headers {
		request.Header.Set(key, value)
	}
	request.Header.Set("Authorization", authorization)
	response, err := outboundhttp.Do(client, request)
	if err != nil {
		return "", smsRequestFailed(smsProviderNameAliyun, err)
	}
	if outboundhttp.IsRedirect(response.StatusCode) {
		_ = response.Body.Close()
		return "", smsRedirected(smsProviderNameAliyun, response.StatusCode)
	}
	body, err := readSMSResponse(response)
	if err != nil {
		return "", smsUnknownDelivery(smsProviderError("sms.provider_response_invalid", smsProviderNameAliyun))
	}
	return parseAliyunSendSmsResponse(response.StatusCode, body)
}

// parseAliyunSendSmsResponse 判定发送结果：Code 为 OK 才算成功并返回 BizId；明确的失败码记为失败，
// 5xx、无法解析的响应和服务端内部错误码记为结果未确认。
func parseAliyunSendSmsResponse(status int, body []byte) (string, error) {
	if status >= http.StatusInternalServerError {
		return "", smsUnknownDelivery(smsProviderHTTPStatus(smsProviderNameAliyun, status))
	}
	var result struct {
		Code  string `json:"Code"`
		BizId string `json:"BizId"`
	}
	parseErr := json.Unmarshal(body, &result)
	code := strings.TrimSpace(result.Code)
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		if parseErr == nil && code != "" && status != http.StatusTooManyRequests {
			return "", smsSendFailed(smsProviderNameAliyun, code, aliyunSMSThrottledPrefix)
		}
		return "", smsSendFailedHTTP(smsProviderNameAliyun, status)
	}
	if parseErr != nil || code == "" {
		return "", smsUnknownDelivery(smsProviderError("sms.provider_response_unparsable", smsProviderNameAliyun))
	}
	if code == aliyunSMSSuccessCode {
		return strings.TrimSpace(result.BizId), nil
	}
	if aliyunSMSUncertainCodes[code] {
		return "", smsUnknownDelivery(smsResultUnconfirmed(smsProviderNameAliyun, code))
	}
	return "", smsSendFailed(smsProviderNameAliyun, code, aliyunSMSThrottledPrefix)
}

// smsSignatureNonce 生成签名用的一次性随机数（32 位十六进制）。
func smsSignatureNonce() (string, error) {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		return "", inputerror.Wrap(err, "sms.request_build_failed")
	}
	return hex.EncodeToString(buffer), nil
}
