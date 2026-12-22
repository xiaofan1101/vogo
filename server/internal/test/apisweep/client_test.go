package apisweep

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// requestTimeout 是一次调用最长等多久：慢到这个程度本身就是要报的问题，不让一个接口卡住整轮巡检。
const requestTimeout = 60 * time.Second

// identity 是调用接口时的身份：后台管理员、会员或匿名，host 决定按域名识别到哪个租户。
type identity struct {
	name    string
	token   string // 仅开放接口
	session browserSession
	host    string
}

// 分开保留服务器下发的两个 Cookie，巡检客户端和浏览器一样，只回送对应站点的会话及证明。
type browserSession struct {
	credential *http.Cookie
	proof      *http.Cookie
}

func (res response) browserSession() browserSession {
	var session browserSession
	for _, cookie := range (&http.Response{Header: res.Header}).Cookies() {
		switch cookie.Name {
		case "__Host-vogo-admin-session", "__Host-vogo-member-session":
			if cookie.HttpOnly && cookie.Secure && cookie.Domain == "" && cookie.Path == "/" {
				session.credential = cookie
			}
		case "__Host-vogo-admin-csrf", "__Host-vogo-member-csrf":
			if !cookie.HttpOnly && cookie.Secure && cookie.Domain == "" && cookie.Path == "/" {
				session.proof = cookie
			}
		}
	}
	return session
}

// response 是统一响应格式：code 为 0 表示成功；Header 是响应头（用例要从里面取 Cookie、跳转地址）。
type response struct {
	Status  int
	Code    int
	Message string
	Reason  string
	TraceID string
	Data    any
	Raw     string
	Header  http.Header
}

type client struct {
	baseURL string
	http    *http.Client
}

func newClient(baseURL string, transport http.RoundTripper) *client {
	return &client{baseURL: baseURL, http: &http.Client{Timeout: requestTimeout, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// call 按接口定义发一次请求；requestID 作为 X-Request-Id 发出，Server 把它当作这次请求的链路编号。
func (c *client) call(op *operation, who identity, req request, requestID string) (response, error) {
	path := fillPath(op.Path, req.query)
	target := c.baseURL + path
	if q := encodeQuery(req.query); q != "" {
		target += "?" + q
	}
	body, contentType, err := encodeBody(op, req)
	if err != nil {
		return response{}, err
	}
	httpReq, err := http.NewRequest(op.Method, target, body)
	if err != nil {
		return response{}, err
	}
	if contentType != "" {
		httpReq.Header.Set("Content-Type", contentType)
	}
	if who.token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+who.token)
	}
	if who.host != "" {
		httpReq.Host = who.host
		httpReq.Header.Set("Origin", httpReq.URL.Scheme+"://"+who.host)
	}
	httpReq.Header.Set("Accept-Language", "zh-CN")
	httpReq.Header.Set("X-Request-Id", requestID)
	for name, value := range req.header {
		httpReq.Header.Set(name, value)
	}
	// 后台、会员和开发者中心的接口带浏览器会话：Cookie、同源 Origin，写请求带 CSRF 证明。
	if strings.HasPrefix(op.Path, apiPrefix+"/admin/") || strings.HasPrefix(op.Path, apiPrefix+"/member/") ||
		strings.HasPrefix(op.Path, apiPrefix+"/developer/") {
		if httpReq.Header.Get("Origin") == "" {
			httpReq.Header.Set("Origin", httpReq.URL.Scheme+"://"+httpReq.Host)
		}
		proof := "anonymous"
		if who.session.credential != nil && who.session.proof != nil {
			httpReq.AddCookie(who.session.credential)
			httpReq.AddCookie(who.session.proof)
			proof = who.session.proof.Value
		}
		if op.Method != http.MethodGet {
			httpReq.Header.Set("X-CSRF-Token", proof)
		}
	}
	if strings.HasSuffix(op.Path, "/stream") {
		return c.openStream(httpReq)
	}
	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return response{}, err
	}
	defer httpResp.Body.Close()
	raw, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return response{}, err
	}
	return decodeResponse(httpResp, raw), nil
}

// streamWait 是流式接口（服务端推送）等响应头的时间：拿到 200 就算调通，不等推送内容。
const streamWait = 3 * time.Second

func (c *client) openStream(httpReq *http.Request) (response, error) {
	ctx, cancel := context.WithTimeout(httpReq.Context(), streamWait)
	defer cancel()
	httpResp, err := c.http.Do(httpReq.WithContext(ctx))
	if err != nil {
		return response{}, err
	}
	defer httpResp.Body.Close()
	if httpResp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(httpResp.Body)
		return decodeResponse(httpResp, raw), nil
	}
	return response{Status: httpResp.StatusCode}, nil
}

// decodeResponse 读统一响应格式；不是统一格式的（健康检查、回调应答、文件下载）按 HTTP 状态判断成败。
func decodeResponse(httpResp *http.Response, raw []byte) response {
	out := response{Status: httpResp.StatusCode, Raw: string(raw), Header: httpResp.Header}
	if httpResp.StatusCode >= http.StatusBadRequest {
		out.Code = httpResp.StatusCode
	}
	if !strings.Contains(httpResp.Header.Get("Content-Type"), "json") {
		return out
	}
	var envelope map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if decoder.Decode(&envelope) != nil {
		return out
	}
	if code, ok := envelope["code"].(json.Number); ok {
		n, _ := code.Int64()
		out.Code = int(n)
		out.Reason, _ = envelope["reason"].(string)
		out.Message, _ = envelope["message"].(string)
		out.TraceID, _ = envelope["traceId"].(string)
		out.Data = envelope["data"]
	}
	return out
}

// fillPath 把路径里的 {name} 换成参数值（用过的参数从查询参数里拿掉）。
func fillPath(path string, query map[string]any) string {
	for strings.Contains(path, "{") {
		start := strings.Index(path, "{")
		end := strings.Index(path[start:], "}") + start
		name := path[start+1 : end]
		value := fmt.Sprint(query[name])
		delete(query, name)
		path = path[:start] + url.PathEscape(value) + path[end+1:]
	}
	return path
}

// encodeQuery 写查询参数：数组按 name[]=a&name[]=b 写（后台只接受这一种数组写法）。
func encodeQuery(query map[string]any) string {
	values := url.Values{}
	names := make([]string, 0, len(query))
	for name := range query {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		switch v := query[name].(type) {
		case []any:
			for _, item := range v {
				values.Add(name+"[]", fmt.Sprint(item))
			}
		default:
			values.Set(name, fmt.Sprint(v))
		}
	}
	return values.Encode()
}

func encodeBody(op *operation, req request) (io.Reader, string, error) {
	if op.Method == http.MethodGet || req.body == nil && len(req.files) == 0 {
		return nil, "", nil
	}
	switch op.bodyKind {
	case "multipart":
		return encodeMultipart(req)
	case "form":
		values := url.Values{}
		for name, v := range req.body {
			values.Set(name, fmt.Sprint(v))
		}
		return strings.NewReader(values.Encode()), "application/x-www-form-urlencoded", nil
	}
	raw, err := json.Marshal(req.body)
	if err != nil {
		return nil, "", err
	}
	return bytes.NewReader(raw), "application/json", nil
}

func encodeMultipart(req request) (io.Reader, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	for name, v := range req.body {
		text := fmt.Sprint(v)
		if raw, ok := v.([]any); ok {
			encoded, err := json.Marshal(raw)
			if err != nil {
				return nil, "", err
			}
			text = string(encoded)
		}
		if err := writer.WriteField(name, text); err != nil {
			return nil, "", err
		}
	}
	for name, kind := range req.files {
		file := fileContent(kind)
		part, err := writer.CreateFormFile(name, file.name)
		if err != nil {
			return nil, "", err
		}
		if _, err = part.Write(file.data); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return &buf, writer.FormDataContentType(), nil
}

type uploadFile struct {
	name string
	data []byte
}

// onePixelPNG 是 1×1 的透明 PNG，头像、图库、附件上传都用它。
const onePixelPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

// fileKindFor 按接口挑上传文件的种类：导入接口传 CSV，其余传图片。
func fileKindFor(path, _ string) string {
	if strings.HasSuffix(path, "/import") {
		return "csv:" + path
	}
	return "png"
}

// importCSV 是导入接口的示例文件：表头按导入模板，导入一行新数据。
var importCSV = map[string]string{
	// 后台用户导入的列名见 service/system/user/user_import.go：username、password 必填，其余用下划线写法。
	"/api/v1/admin/user/import": "username,password,real_name,phone,email\napisweep_import," + sweepPassword +
		",接口巡检导入,13900000001,apisweep_import@example.com\n",
	"/api/v1/admin/member/import": "username,password,nickname,phone,email\napisweep_member," + sweepPassword +
		",接口巡检导入,13900000002,apisweep_member@example.com\n",
}

func fileContent(kind string) uploadFile {
	if path, ok := strings.CutPrefix(kind, "csv:"); ok {
		return uploadFile{name: "apisweep.csv", data: []byte(importCSV[path])}
	}
	data, _ := base64.StdEncoding.DecodeString(onePixelPNG)
	return uploadFile{name: "apisweep.png", data: data}
}
