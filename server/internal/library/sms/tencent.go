package sms

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"vogo/internal/library/i18n"
	"vogo/internal/library/inputerror"
	"vogo/internal/library/outboundhttp"
)

// 腾讯云短信 SendSms（Version 2021-01-11），使用签名方法 v3 TC3-HMAC-SHA256。
// 签名：https://cloud.tencent.com/document/api/382/52072
// 接口：https://cloud.tencent.com/document/api/382/55981
const (
	tencentSMSHost        = "sms.tencentcloudapi.com"
	tencentSMSService     = "sms"
	tencentSMSAction      = "SendSms"
	tencentSMSVersion     = "2021-01-11"
	tencentSMSContentType = "application/json; charset=utf-8"
	tencentSMSSuccessCode = "Ok"
	// tencentSMSThrottledPrefix 开头的错误码表示调用接口太频繁，请求没有处理。
	tencentSMSThrottledPrefix = "RequestLimitExceeded"
	tc3SignatureAlgorithm     = "TC3-HMAC-SHA256"
	tc3SignedHeaders          = "content-type;host;x-tc-action"
)

// tencentSMSUncertainCodes 是腾讯云表示超时或未知错误的返回码，无法确定短信是否已发出。
var tencentSMSUncertainCodes = map[string]bool{
	"InternalError": true, "InternalError.Timeout": true, "InternalError.SendAndRecvFail": true, "InternalError.UnknownError": true,
}

// tc3Request 是参与腾讯云 TC3 签名的 POST 请求。签名的请求头固定为 content-type、host 和 x-tc-action。
type tc3Request struct {
	Service     string
	Host        string
	Action      string
	ContentType string
	Payload     []byte
	Timestamp   int64
}

// tc3CanonicalRequest 返回规范请求串：请求头的键和值统一转小写并去掉首尾空格。
func tc3CanonicalRequest(req tc3Request) string {
	canonicalHeaders := "content-type:" + strings.ToLower(strings.TrimSpace(req.ContentType)) + "\n" +
		"host:" + strings.ToLower(strings.TrimSpace(req.Host)) + "\n" +
		"x-tc-action:" + strings.ToLower(strings.TrimSpace(req.Action)) + "\n"
	return http.MethodPost + "\n/\n\n" + canonicalHeaders + "\n" + tc3SignedHeaders + "\n" + sha256Hex(req.Payload)
}

// tc3Authorization 计算 Authorization 请求头。日期取时间戳对应的 UTC 日期。
func tc3Authorization(secretID, secretKey string, req tc3Request) string {
	date := time.Unix(req.Timestamp, 0).UTC().Format("2006-01-02")
	credentialScope := date + "/" + req.Service + "/tc3_request"
	stringToSign := tc3SignatureAlgorithm + "\n" + strconv.FormatInt(req.Timestamp, 10) + "\n" + credentialScope + "\n" +
		sha256Hex([]byte(tc3CanonicalRequest(req)))
	secretDate := hmacSHA256([]byte("TC3"+secretKey), date)
	secretService := hmacSHA256(secretDate, req.Service)
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secretSigning, stringToSign))
	return tc3SignatureAlgorithm + " Credential=" + secretID + "/" + credentialScope + ", SignedHeaders=" + tc3SignedHeaders +
		", Signature=" + signature
}

func sendTencentSMSWithConfig(ctx context.Context, prepared Message, phone string, channel Config, timeout time.Duration) (string, error) {
	if channel.AccessKeyID == "" || channel.AccessKeySecret == "" || channel.SdkAppID == "" || channel.Region == "" {
		return "", smsProviderError("sms.provider_config_incomplete", smsProviderNameTencent)
	}
	baseURL := "https://" + tencentSMSHost + "/"
	return sendTencentSMSRequest(ctx, smsOutboundClient(timeout), baseURL, channel, prepared, phone)
}

// tencentSendSmsPayload 组装 SendSms 请求体：号码用 E.164 格式，模板参数按模板内容里变量首次出现的顺序排列。
func tencentSendSmsPayload(prepared Message, phone, sdkAppID string) ([]byte, error) {
	e164, err := smsE164Phone(phone)
	if err != nil {
		return nil, err
	}
	if len(prepared.VariableOrder) != len(prepared.Variables) {
		return nil, inputerror.Internal("sms.template_variables_mismatch")
	}
	params := make([]string, 0, len(prepared.VariableOrder))
	for _, code := range prepared.VariableOrder {
		value, ok := prepared.Variables[code]
		if !ok {
			return nil, inputerror.Internal("sms.variable_missing", i18n.Params{"name": code})
		}
		params = append(params, value)
	}
	payload, err := json.Marshal(struct {
		PhoneNumberSet   []string `json:"PhoneNumberSet"`
		SmsSdkAppId      string   `json:"SmsSdkAppId"`
		SignName         string   `json:"SignName,omitempty"`
		TemplateId       string   `json:"TemplateId"`
		TemplateParamSet []string `json:"TemplateParamSet,omitempty"`
		// SessionContext 带上发送请求标识，腾讯云原样返回，便于结果未确认时对账。
		SessionContext string `json:"SessionContext,omitempty"`
	}{[]string{e164}, sdkAppID, prepared.Signature, prepared.ProviderTemplateID, params, prepared.RequestID})
	if err != nil {
		return nil, inputerror.Wrap(err, "sms.request_build_failed")
	}
	return payload, nil
}

func sendTencentSMSRequest(ctx context.Context, client *http.Client, baseURL string, channel Config, prepared Message, phone string) (string, error) {
	payload, err := tencentSendSmsPayload(prepared, phone, channel.SdkAppID)
	if err != nil {
		return "", err
	}
	endpoint, err := url.Parse(baseURL)
	if err != nil {
		return "", smsProviderError("sms.provider_endpoint_invalid", smsProviderNameTencent)
	}
	signed := tc3Request{Service: tencentSMSService, Host: endpoint.Host, Action: tencentSMSAction,
		ContentType: tencentSMSContentType, Payload: payload, Timestamp: time.Now().Unix()}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL, bytes.NewReader(payload))
	if err != nil {
		return "", inputerror.Wrap(err, "sms.request_build_failed")
	}
	request.Header.Set("Content-Type", tencentSMSContentType)
	request.Header.Set("X-TC-Action", tencentSMSAction)
	request.Header.Set("X-TC-Version", tencentSMSVersion)
	request.Header.Set("X-TC-Timestamp", strconv.FormatInt(signed.Timestamp, 10))
	request.Header.Set("X-TC-Region", channel.Region)
	request.Header.Set("Authorization", tc3Authorization(channel.AccessKeyID, channel.AccessKeySecret, signed))
	response, err := outboundhttp.Do(client, request)
	if err != nil {
		return "", smsRequestFailed(smsProviderNameTencent, err)
	}
	if outboundhttp.IsRedirect(response.StatusCode) {
		_ = response.Body.Close()
		return "", smsRedirected(smsProviderNameTencent, response.StatusCode)
	}
	body, err := readSMSResponse(response)
	if err != nil {
		return "", smsUnknownDelivery(smsProviderError("sms.provider_response_invalid", smsProviderNameTencent))
	}
	return parseTencentSendSmsResponse(response.StatusCode, body)
}

// parseTencentSendSmsResponse 判定发送结果：SendStatusSet[0].Code 为 Ok 才算成功并返回 SerialNo；
// 明确的错误码记为失败，5xx、无法解析的响应和超时类错误码记为结果未确认。
func parseTencentSendSmsResponse(status int, body []byte) (string, error) {
	if status >= http.StatusInternalServerError {
		return "", smsUnknownDelivery(smsProviderHTTPStatus(smsProviderNameTencent, status))
	}
	var result struct {
		Response struct {
			Error *struct {
				Code string `json:"Code"`
			} `json:"Error"`
			SendStatusSet []struct {
				SerialNo string `json:"SerialNo"`
				Code     string `json:"Code"`
			} `json:"SendStatusSet"`
		} `json:"Response"`
	}
	parseErr := json.Unmarshal(body, &result)
	if status < http.StatusOK || status >= http.StatusMultipleChoices {
		if parseErr == nil && result.Response.Error != nil && strings.TrimSpace(result.Response.Error.Code) != "" && status != http.StatusTooManyRequests {
			return "", smsSendFailed(smsProviderNameTencent, strings.TrimSpace(result.Response.Error.Code), tencentSMSThrottledPrefix)
		}
		return "", smsSendFailedHTTP(smsProviderNameTencent, status)
	}
	if parseErr != nil {
		return "", smsUnknownDelivery(smsProviderError("sms.provider_response_unparsable", smsProviderNameTencent))
	}
	code := ""
	serialNo := ""
	switch {
	case result.Response.Error != nil:
		code = strings.TrimSpace(result.Response.Error.Code)
	case len(result.Response.SendStatusSet) == 1:
		code = strings.TrimSpace(result.Response.SendStatusSet[0].Code)
		serialNo = strings.TrimSpace(result.Response.SendStatusSet[0].SerialNo)
	}
	if code == "" {
		return "", smsUnknownDelivery(smsProviderError("sms.provider_response_unparsable", smsProviderNameTencent))
	}
	if code == tencentSMSSuccessCode && result.Response.Error == nil {
		return serialNo, nil
	}
	if tencentSMSUncertainCodes[code] {
		return "", smsUnknownDelivery(smsResultUnconfirmed(smsProviderNameTencent, code))
	}
	return "", smsSendFailed(smsProviderNameTencent, code, tencentSMSThrottledPrefix)
}
