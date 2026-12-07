package system

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"vogo/internal/i18n"
	"vogo/internal/inputerror"
)

// 对象存储分片上传：服务器把浏览器传来的分片逐片转发到桶里，桶在完成时拼成最终对象。S3、MinIO、OSS 的接口形状相同
// （POST ?uploads 开始、PUT ?partNumber=&uploadId= 传片、POST ?uploadId= 完成、DELETE ?uploadId= 放弃），只有签名方式不同。

// emptyPayloadSHA256 是空请求体的 SHA-256，S3 签名的请求体摘要。
const emptyPayloadSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// objectMultipartClient 对一个对象（locator 指定的桶和对象键）执行分片上传。
type objectMultipartClient struct {
	locator AttachmentObjectLocator
	creds   s3Credentials
	client  *http.Client
	now     func() time.Time
}

// objectPart 是已上传的一片：对象存储的分片编号（从 1 开始）和它返回的 ETag。
type objectPart struct {
	Number int
	ETag   string
}

// newObjectMultipartClient 按定位里的存储配置取凭据，使用附件统一的出站 HTTP 客户端。
func newObjectMultipartClient(ctx context.Context, locator AttachmentObjectLocator) (objectMultipartClient, error) {
	creds, err := resolveStorageCredentials(ctx, locator)
	if err != nil {
		return objectMultipartClient{}, err
	}
	client, err := AttachmentOutboundHTTPClient(ctx)
	if err != nil {
		return objectMultipartClient{}, err
	}
	return objectMultipartClient{locator: locator, creds: creds, client: client, now: time.Now}, nil
}

type initiateMultipartUploadResult struct {
	UploadID string `xml:"UploadId"`
}

type completeMultipartUploadPart struct {
	PartNumber int    `xml:"PartNumber"`
	ETag       string `xml:"ETag"`
}

type completeMultipartUploadBody struct {
	XMLName xml.Name                      `xml:"CompleteMultipartUpload"`
	Parts   []completeMultipartUploadPart `xml:"Part"`
}

// errObjectMultipartUploadMissing 表示对象存储里已经没有这次分片上传：已完成（完成请求重试）或已放弃。
var errObjectMultipartUploadMissing = inputerror.Internal("storage.multipart_upload_missing")

// Create 开始一次分片上传，contentType 是最终对象登记的类型。
func (c objectMultipartClient) Create(ctx context.Context, contentType string) (string, error) {
	request, err := c.newRequest(ctx, http.MethodPost, "uploads", nil, 0, emptyPayloadSHA256, contentType)
	if err != nil {
		return "", err
	}
	body, err := c.do(request, "storage.multipart_create_rejected")
	if err != nil {
		return "", err
	}
	var result initiateMultipartUploadResult
	if err := xml.Unmarshal(body, &result); err != nil || strings.TrimSpace(result.UploadID) == "" {
		return "", inputerror.Internal("storage.multipart_create_invalid_response")
	}
	return strings.TrimSpace(result.UploadID), nil
}

// UploadPart 上传一片，number 从 1 开始；payloadHash 是分片内容的 SHA-256（十六进制）。返回对象存储给出的 ETag。
func (c objectMultipartClient) UploadPart(ctx context.Context, uploadID string, number int, body io.Reader, size int64, payloadHash string) (string, error) {
	query := "partNumber=" + strconv.Itoa(number) + "&uploadId=" + s3URIEncode(uploadID)
	request, err := c.newRequest(ctx, http.MethodPut, query, body, size, payloadHash, "")
	if err != nil {
		return "", err
	}
	response, err := c.send(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", c.rejected("storage.multipart_part_rejected", response)
	}
	etag := strings.TrimSpace(response.Header.Get("ETag"))
	if etag == "" {
		return "", inputerror.Internal("storage.multipart_part_invalid_response")
	}
	return etag, nil
}

// Complete 按分片编号顺序提交全部分片，桶里拼成最终对象。对象存储里已经没有这次上传时返回 errObjectMultipartUploadMissing。
func (c objectMultipartClient) Complete(ctx context.Context, uploadID string, parts []objectPart) error {
	sorted := slices.Clone(parts)
	slices.SortFunc(sorted, func(a, b objectPart) int { return a.Number - b.Number })
	payload := completeMultipartUploadBody{Parts: make([]completeMultipartUploadPart, 0, len(sorted))}
	for _, part := range sorted {
		payload.Parts = append(payload.Parts, completeMultipartUploadPart{PartNumber: part.Number, ETag: part.ETag})
	}
	data, err := xml.Marshal(payload)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	request, err := c.newRequest(ctx, http.MethodPost, "uploadId="+s3URIEncode(uploadID), bytes.NewReader(data), int64(len(data)), hex.EncodeToString(sum[:]), "application/xml")
	if err != nil {
		return err
	}
	body, err := c.do(request, "storage.multipart_complete_rejected")
	if err != nil {
		return err
	}
	// S3 的完成请求可能先返回 200，再在响应体里给出错误。
	var failure struct {
		XMLName xml.Name `xml:"Error"`
		Code    string   `xml:"Code"`
	}
	if xml.Unmarshal(body, &failure) == nil && failure.XMLName.Local == "Error" {
		if failure.Code == "NoSuchUpload" {
			return errObjectMultipartUploadMissing
		}
		return inputerror.Internal("storage.multipart_complete_rejected", i18n.Params{"status": http.StatusOK, "detail": storageResponseSummary(body)})
	}
	return nil
}

// Abort 放弃分片上传，删除已上传的分片；对象存储里已经没有这次上传时视为成功。
func (c objectMultipartClient) Abort(ctx context.Context, uploadID string) error {
	request, err := c.newRequest(ctx, http.MethodDelete, "uploadId="+s3URIEncode(uploadID), nil, 0, emptyPayloadSHA256, "")
	if err != nil {
		return err
	}
	_, err = c.do(request, "storage.multipart_abort_rejected")
	if errors.Is(err, errObjectMultipartUploadMissing) {
		return nil
	}
	return err
}

// ObjectSize 返回最终对象的大小；对象不存在时 exists 为 false。完成请求重试时用它确认上次已拼好。
func (c objectMultipartClient) ObjectSize(ctx context.Context) (size int64, exists bool, err error) {
	request, err := c.newRequest(ctx, http.MethodHead, "", nil, 0, emptyPayloadSHA256, "")
	if err != nil {
		return 0, false, err
	}
	response, err := c.send(request)
	if err != nil {
		return 0, false, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return 0, false, nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return 0, false, c.rejected("storage.object_head_rejected", response)
	}
	return response.ContentLength, true, nil
}

// newRequest 构造并签名请求；query 是已编码的查询串，S3 按规范化的查询串签名，OSS 把分片上传的子资源计入签名。
func (c objectMultipartClient) newRequest(ctx context.Context, method, query string, body io.Reader, size int64, payloadHash, contentType string) (*http.Request, error) {
	target := fmt.Sprintf("%s/%s/%s", c.locator.Endpoint, c.locator.Bucket, EscapeObjectKey(c.locator.Path))
	if query != "" {
		target += "?" + query
	}
	request, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return nil, err
	}
	request.ContentLength = size
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	now := c.now().UTC()
	switch strings.ToLower(c.locator.Driver) {
	case "s3", "minio":
		signS3RequestWithPayloadHash(request, payloadHash, c.locator.Region, c.creds.AccessKey, c.creds.SecretKey, c.creds.SessionToken, now)
	case "oss":
		date := now.Format(http.TimeFormat)
		request.Header.Set("Date", date)
		SignOssRequest(request, c.locator.Bucket, c.locator.Path, contentType, date, c.creds.AccessKey, c.creds.SecretKey)
	default:
		return nil, inputerror.Invalid("storage.driver_unknown")
	}
	return request, nil
}

func (c objectMultipartClient) send(request *http.Request) (*http.Response, error) {
	return c.client.Do(request)
}

// do 发送请求并读出有限长度的响应体；404 NoSuchUpload 返回 errObjectMultipartUploadMissing，其余失败按 rejectedKey 报错。
func (c objectMultipartClient) do(request *http.Request, rejectedKey string) ([]byte, error) {
	response, err := c.send(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, storageResponseBodyLimit))
		if bytes.Contains(raw, []byte("NoSuchUpload")) {
			return nil, errObjectMultipartUploadMissing
		}
		return nil, inputerror.Internal(rejectedKey, i18n.Params{"status": response.StatusCode, "detail": storageResponseSummary(raw)})
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, c.rejected(rejectedKey, response)
	}
	return io.ReadAll(io.LimitReader(response.Body, multipartResponseBodyLimit))
}

func (c objectMultipartClient) rejected(key string, response *http.Response) error {
	return storageRejectedError(key, response)
}

// multipartResponseBodyLimit 是开始、完成分片上传的响应体上限；正常响应只有几百字节。
const multipartResponseBodyLimit = 64 << 10

// s3CanonicalQuery 返回 S3 签名第 4 版的规范查询串：参数按名称、值排序，按 RFC 3986 编码，没有值的参数写成 name=。
func s3CanonicalQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return rawQuery
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		items := slices.Clone(values[key])
		slices.Sort(items)
		for _, item := range items {
			parts = append(parts, s3URIEncode(key)+"="+s3URIEncode(item))
		}
	}
	return strings.Join(parts, "&")
}

// s3URIEncode 按 S3 签名要求编码：只保留 A-Z a-z 0-9 - _ . ~，其余按字节写成 %XX（大写十六进制）。
func s3URIEncode(value string) string {
	var builder strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			builder.WriteByte(c)
			continue
		}
		fmt.Fprintf(&builder, "%%%02X", c)
	}
	return builder.String()
}

// ossSignedSubresourceNames 是分片上传用到、必须计入 OSS 签名的子资源。
var ossSignedSubresourceNames = []string{"partNumber", "uploadId", "uploads"}

// ossSignedSubresources 返回 OSS 签名资源串里的子资源部分（按名称排序，值不编码），没有时返回空串。
func ossSignedSubresources(query url.Values) string {
	parts := make([]string, 0, len(ossSignedSubresourceNames))
	for _, name := range ossSignedSubresourceNames {
		values, ok := query[name]
		if !ok {
			continue
		}
		if len(values) == 0 || values[0] == "" {
			parts = append(parts, name)
			continue
		}
		parts = append(parts, name+"="+values[0])
	}
	if len(parts) == 0 {
		return ""
	}
	return "?" + strings.Join(parts, "&")
}
