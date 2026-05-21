package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"

	v1 "vogo/api/admin/v1"
	"vogo/internal/consts"
	"vogo/utility"
)

type sAttachment struct{}

type attachmentStorageDriver interface {
	Save(ctx context.Context, tenantId string, req *v1.AttachmentUploadReq) (*v1.AttachmentUploadReq, error)
}

type localAttachmentStorage struct{}
type s3AttachmentStorage struct {
	driver string
}
type ossAttachmentStorage struct{}

var attachmentService = &sAttachment{}

const eicarTestSignature = "X5O!P%@AP[4\\PZX54(P^)7CC)7}$EICAR-STANDARD-ANTIVIRUS-TEST-FILE!$H+H*"

func Attachment() *sAttachment {
	return attachmentService
}

// ProcessDeleteQueue 处理附件远端对象延迟删除队列。
func (s *sAttachment) ProcessDeleteQueue(ctx context.Context) error {
	scopes, err := Tenant().listTenantScopes(ctx, false)
	if err != nil {
		return err
	}
	for _, scope := range scopes {
		scope := scope
		if err := Tenant().WithTenantContext(ctx, scope.Id, func(ctx context.Context) error {
			return s.processTenantDeleteQueue(ctx, scope.Id)
		}); err != nil {
			return err
		}
	}
	return nil
}

// List 获取附件分页列表
func (s *sAttachment) List(ctx context.Context, req *v1.AttachmentListReq) (*v1.AttachmentListRes, error) {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()

	where := "a.tenant_id = $1 AND a.deleted_at IS NULL"
	args := []interface{}{tenantId}
	argIdx := 2

	if req.Name != "" {
		where += fmt.Sprintf(" AND a.name ILIKE $%d", argIdx)
		args = append(args, "%"+req.Name+"%")
		argIdx++
	}
	if req.Ext != "" {
		where += fmt.Sprintf(" AND a.ext = $%d", argIdx)
		args = append(args, req.Ext)
		argIdx++
	}
	if req.Driver != "" {
		where += fmt.Sprintf(" AND a.driver = $%d", argIdx)
		args = append(args, req.Driver)
		argIdx++
	}
	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}
	creatorJoin := buildCreatorDataScopeJoin("a", "creator")
	dataScopeCondition, dataScopeArgs, nextIdx := buildCreatorDataScopeCondition("creator", dataScope, argIdx)
	where += dataScopeCondition
	args = append(args, dataScopeArgs...)
	argIdx = nextIdx

	// 查询总数
	countArgs := make([]interface{}, len(args))
	copy(countArgs, args)
	totalVal, err := g.DB().Ctx(ctx).Raw("SELECT COUNT(*) FROM sys_attachment a"+creatorJoin+" WHERE "+where, countArgs...).Value()
	if err != nil {
		return nil, err
	}
	total := totalVal.Int()

	// 查询列表
	offset := (req.Page - 1) * req.PageSize
	query := fmt.Sprintf("SELECT a.id, a.name, a.url, a.size, a.ext, a.mime_type, a.driver, a.path, a.status, a.created_by, a.created_at FROM sys_attachment a%s WHERE %s ORDER BY a.created_at DESC, a.id DESC LIMIT $%d OFFSET $%d", creatorJoin, where, argIdx, argIdx+1)
	args = append(args, req.PageSize, offset)

	var result []v1.AttachmentItem
	err = g.DB().Ctx(ctx).Raw(query, args...).Scan(&result)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = []v1.AttachmentItem{}
	}

	return &v1.AttachmentListRes{Items: result, Total: total}, nil
}

// Delete 删除附件
func (s *sAttachment) Delete(ctx context.Context, ids []int64) error {
	tenantId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyTenantId).String()
	userId := g.RequestFromCtx(ctx).GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now()

	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_attachment", "a", id); err != nil {
			return err
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx,
			`WITH deleted AS (
				UPDATE sys_attachment
				   SET deleted_by=$1, deleted_at=$2
				 WHERE id=$3 AND tenant_id=$4 AND deleted_at IS NULL
			 RETURNING id, tenant_id, driver, path, url
			)
			INSERT INTO sys_attachment_delete_queue
				(id, tenant_id, attachment_id, driver, path, url, status, created_at)
			SELECT $5, tenant_id, id, driver, path, url, 'pending', $2 FROM deleted`,
			userId, now, id, tenantId, utility.GenID(),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// Upload 上传附件（保存元数据）
func (s *sAttachment) Upload(ctx context.Context, req *v1.AttachmentUploadReq) (int64, error) {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := r.GetCtxVar(consts.CtxKeyTenantId).String()
	userId := r.GetCtxVar(consts.CtxKeyUserId).Int64()
	now := time.Now().Format("2006-01-02 15:04:05")

	if req.File != nil {
		driver, err := attachmentDriver(ctx)
		if err != nil {
			return 0, err
		}
		fileReq, err := driver.Save(ctx, tenantId, req)
		if err != nil {
			return 0, err
		}
		req = fileReq
	}
	if req.Name == "" || req.Url == "" {
		return 0, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "文件名和文件地址不能为空")
	}

	if err := Tenant().EnsureQuotaAvailable(ctx, tenantId, "max_storage", bytesToMegabytes(req.Size)); err != nil {
		return 0, err
	}

	id := utility.GenID()
	_, err := g.DB().Ctx(ctx).Exec(ctx,
		`INSERT INTO sys_attachment (id, tenant_id, name, url, size, ext, mime_type, driver, path, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		id, tenantId, req.Name, req.Url, req.Size, req.Ext, req.MimeType, req.Driver, req.Path, userId, now,
	)
	if err != nil {
		return 0, err
	}
	if err := Tenant().NotifyQuotaThreshold(ctx, tenantId, "max_storage"); err != nil {
		g.Log().Warningf(ctx, "生成存储配额通知失败: %v", err)
	}
	return id, nil
}

// SignUrl 获取附件临时访问地址。
func (s *sAttachment) SignUrl(ctx context.Context, id int64) (*v1.AttachmentSignUrlRes, error) {
	r := ghttp.RequestFromCtx(ctx)
	tenantId := ""
	if r != nil {
		tenantId = r.GetCtxVar(consts.CtxKeyTenantId).String()
	}
	if tenantId == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "租户上下文不能为空")
	}
	var attachment struct {
		Id     int64  `json:"id"`
		Driver string `json:"driver"`
		Path   string `json:"path"`
		Url    string `json:"url"`
	}
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT id, driver, path, url
		  FROM sys_attachment
		 WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL
	`, id, tenantId).Scan(&attachment); err != nil {
		return nil, err
	}
	if attachment.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件不存在")
	}

	expires := normalizeAttachmentSignExpires(g.Cfg().MustGet(ctx, "upload.signUrlExpireSeconds", 300).Int64())
	now := time.Now().UTC()
	signedURL, err := signAttachmentObjectURL(ctx, attachment.Driver, attachment.Path, attachment.Url, expires, now)
	if err != nil {
		return nil, err
	}
	return &v1.AttachmentSignUrlRes{
		Url:       signedURL,
		ExpiresAt: now.Add(time.Duration(expires) * time.Second).Unix(),
	}, nil
}

func (s *sAttachment) processTenantDeleteQueue(ctx context.Context, tenantId string) error {
	type deleteItem struct {
		Id     int64  `json:"id"`
		Driver string `json:"driver"`
		Path   string `json:"path"`
		Url    string `json:"url"`
	}
	var items []deleteItem
	if err := g.DB().Ctx(ctx).Raw(`
		SELECT id, driver, path, url
		  FROM sys_attachment_delete_queue
		 WHERE tenant_id = $1 AND status = 'pending'
		 ORDER BY created_at ASC
		 LIMIT 50
	`, tenantId).Scan(&items); err != nil {
		return err
	}
	for _, item := range items {
		if err := deleteAttachmentObject(ctx, item.Driver, item.Path, item.Url); err != nil {
			_, _ = g.DB().Ctx(ctx).Exec(ctx, `
				UPDATE sys_attachment_delete_queue
				   SET status = CASE WHEN retry_count >= 4 THEN 'failed' ELSE 'pending' END,
				       retry_count = retry_count + 1,
				       error = $1
				 WHERE id = $2 AND tenant_id = $3
			`, err.Error(), item.Id, tenantId)
			continue
		}
		_, err := g.DB().Ctx(ctx).Exec(ctx, `
			UPDATE sys_attachment_delete_queue
			   SET status = 'done', error = '', processed_at = NOW()
			 WHERE id = $1 AND tenant_id = $2
		`, item.Id, tenantId)
		if err != nil {
			return err
		}
	}
	return nil
}

func signAttachmentObjectURL(ctx context.Context, driver, path, rawURL string, expires int64, now time.Time) (string, error) {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "", "local":
		return rawURL, nil
	case "s3", "minio":
		endpoint := g.Cfg().MustGet(ctx, "upload."+driver+".endpoint", "").String()
		bucket := g.Cfg().MustGet(ctx, "upload."+driver+".bucket", "").String()
		region := g.Cfg().MustGet(ctx, "upload."+driver+".region", "us-east-1").String()
		accessKey := g.Cfg().MustGet(ctx, "upload."+driver+".accessKey", "").String()
		secretKey := g.Cfg().MustGet(ctx, "upload."+driver+".secretKey", "").String()
		return buildS3PresignedGetURL(endpoint, bucket, path, region, accessKey, secretKey, expires, now)
	case "oss":
		endpoint := g.Cfg().MustGet(ctx, "upload.oss.endpoint", "").String()
		bucket := g.Cfg().MustGet(ctx, "upload.oss.bucket", "").String()
		accessKey := g.Cfg().MustGet(ctx, "upload.oss.accessKey", "").String()
		secretKey := g.Cfg().MustGet(ctx, "upload.oss.secretKey", "").String()
		return buildOssPresignedGetURL(endpoint, bucket, path, accessKey, secretKey, expires, now)
	default:
		if strings.TrimSpace(rawURL) != "" {
			return rawURL, nil
		}
		return "", gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
	}
}

func attachmentDriver(ctx context.Context) (attachmentStorageDriver, error) {
	driver := strings.ToLower(strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.driver", "local").String()))
	switch driver {
	case "", "local":
		return localAttachmentStorage{}, nil
	case "s3", "minio":
		return s3AttachmentStorage{driver: driver}, nil
	case "oss":
		return ossAttachmentStorage{}, nil
	default:
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
	}
}

func (localAttachmentStorage) Save(ctx context.Context, tenantId string, req *v1.AttachmentUploadReq) (*v1.AttachmentUploadReq, error) {
	maxSizeMb := g.Cfg().MustGet(ctx, "upload.maxSizeMb", 100).Int64()
	if err := validateUploadSize(req.File.Size, maxSizeMb); err != nil {
		return nil, err
	}

	originalName := sanitizeUploadFilename(req.File.Filename)
	if err := validateUploadExtension(originalName, uploadAllowedExtensions(ctx)); err != nil {
		return nil, err
	}
	file, err := req.File.Open()
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil {
		return nil, err
	}
	if err := scanUploadContent(ctx, body); err != nil {
		return nil, err
	}

	uploadRoot := g.Cfg().MustGet(ctx, "upload.localPath", "./resource/upload").String()
	publicPrefix := strings.TrimRight(g.Cfg().MustGet(ctx, "upload.publicPrefix", "/api/v1/upload").String(), "/")
	dateDir := time.Now().Format("20060102")
	dstDir := gfile.Join(uploadRoot, tenantId, dateDir)
	savedName, err := req.File.Save(dstDir, true)
	if err != nil {
		return nil, err
	}

	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(originalName)), ".")
	path := gfile.Join(dstDir, savedName)
	url := fmt.Sprintf("%s/%s/%s/%s", publicPrefix, tenantId, dateDir, savedName)

	return &v1.AttachmentUploadReq{
		Name:     originalName,
		Url:      url,
		Size:     req.File.Size,
		Ext:      ext,
		MimeType: req.File.Header.Get("Content-Type"),
		Driver:   "local",
		Path:     path,
	}, nil
}

func (s s3AttachmentStorage) Save(ctx context.Context, tenantId string, req *v1.AttachmentUploadReq) (*v1.AttachmentUploadReq, error) {
	object, err := readRemoteUploadObject(ctx, tenantId, req, s.driver)
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(g.Cfg().MustGet(ctx, "upload."+s.driver+".endpoint", "").String(), "/")
	bucket := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+s.driver+".bucket", "").String())
	region := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+s.driver+".region", "us-east-1").String())
	accessKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+s.driver+".accessKey", "").String())
	secretKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+s.driver+".secretKey", "").String())
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "对象存储配置不完整")
	}

	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(object.Key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(object.Body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", object.MimeType)
	httpReq.Header.Set("Content-Length", fmt.Sprintf("%d", len(object.Body)))
	signS3Request(httpReq, object.Body, region, accessKey, secretKey, time.Now().UTC())
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("对象存储上传失败: %s %s", resp.Status, string(raw))
	}

	object.Url = objectStoragePublicURL(g.Cfg().MustGet(ctx, "upload."+s.driver+".publicBaseUrl", "").String(), object.Key)
	if object.Url == object.Key {
		object.Url = targetURL
	}
	return object.toUploadReq(), nil
}

func (ossAttachmentStorage) Save(ctx context.Context, tenantId string, req *v1.AttachmentUploadReq) (*v1.AttachmentUploadReq, error) {
	object, err := readRemoteUploadObject(ctx, tenantId, req, "oss")
	if err != nil {
		return nil, err
	}
	endpoint := strings.TrimRight(g.Cfg().MustGet(ctx, "upload.oss.endpoint", "").String(), "/")
	bucket := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.bucket", "").String())
	accessKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.accessKey", "").String())
	secretKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.secretKey", "").String())
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "OSS 配置不完整")
	}

	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(object.Key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(object.Body))
	if err != nil {
		return nil, err
	}
	date := time.Now().UTC().Format(http.TimeFormat)
	httpReq.Header.Set("Date", date)
	httpReq.Header.Set("Content-Type", object.MimeType)
	signOssRequest(httpReq, bucket, object.Key, object.MimeType, date, accessKey, secretKey)
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("OSS 上传失败: %s %s", resp.Status, string(raw))
	}

	object.Url = objectStoragePublicURL(g.Cfg().MustGet(ctx, "upload.oss.publicBaseUrl", "").String(), object.Key)
	if object.Url == object.Key {
		object.Url = targetURL
	}
	return object.toUploadReq(), nil
}

type remoteUploadObject struct {
	Name     string
	Key      string
	Url      string
	Body     []byte
	Size     int64
	Ext      string
	MimeType string
	Driver   string
}

func (o remoteUploadObject) toUploadReq() *v1.AttachmentUploadReq {
	return &v1.AttachmentUploadReq{
		Name:     o.Name,
		Url:      o.Url,
		Size:     o.Size,
		Ext:      o.Ext,
		MimeType: o.MimeType,
		Driver:   o.Driver,
		Path:     o.Key,
	}
}

func readRemoteUploadObject(ctx context.Context, tenantId string, req *v1.AttachmentUploadReq, driver string) (*remoteUploadObject, error) {
	maxSizeMb := g.Cfg().MustGet(ctx, "upload.maxSizeMb", 100).Int64()
	if err := validateUploadSize(req.File.Size, maxSizeMb); err != nil {
		return nil, err
	}
	originalName := sanitizeUploadFilename(req.File.Filename)
	if err := validateUploadExtension(originalName, uploadAllowedExtensions(ctx)); err != nil {
		return nil, err
	}
	file, err := req.File.Open()
	if err != nil {
		return nil, err
	}
	defer file.Close()
	body, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	if err := scanUploadContent(ctx, body); err != nil {
		return nil, err
	}
	extWithDot := strings.ToLower(filepath.Ext(originalName))
	ext := strings.TrimPrefix(extWithDot, ".")
	dateDir := time.Now().Format("20060102")
	savedName := fmt.Sprintf("%d%s", utility.GenID(), extWithDot)
	key := fmt.Sprintf("%s/%s/%s", tenantId, dateDir, savedName)
	return &remoteUploadObject{
		Name:     originalName,
		Key:      key,
		Body:     body,
		Size:     req.File.Size,
		Ext:      ext,
		MimeType: req.File.Header.Get("Content-Type"),
		Driver:   driver,
	}, nil
}

func objectStoragePublicURL(baseURL, key string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if baseURL == "" {
		return key
	}
	return baseURL + "/" + key
}

func escapeObjectKey(key string) string {
	parts := strings.Split(key, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}

func normalizeAttachmentSignExpires(expires int64) int64 {
	if expires <= 0 {
		return 300
	}
	if expires > 3600 {
		return 3600
	}
	return expires
}

func buildS3PresignedGetURL(endpoint, bucket, key, region, accessKey, secretKey string, expires int64, now time.Time) (string, error) {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	bucket = strings.TrimSpace(bucket)
	region = strings.TrimSpace(region)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if endpoint == "" || bucket == "" || key == "" || region == "" || accessKey == "" || secretKey == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "对象存储签名配置不完整")
	}
	expires = normalizeAttachmentSignExpires(expires)
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return "", err
	}
	date := now.UTC().Format("20060102")
	amzDate := now.UTC().Format("20060102T150405Z")
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", date, region)
	query := url.Values{}
	query.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	query.Set("X-Amz-Credential", accessKey+"/"+scope)
	query.Set("X-Amz-Date", amzDate)
	query.Set("X-Amz-Expires", fmt.Sprintf("%d", expires))
	query.Set("X-Amz-SignedHeaders", "host")
	parsed.RawQuery = query.Encode()

	canonicalHeaders := fmt.Sprintf("host:%s\n", parsed.Host)
	canonicalRequest := strings.Join([]string{
		http.MethodGet,
		parsed.EscapedPath(),
		parsed.RawQuery,
		canonicalHeaders,
		"host",
		"UNSIGNED-PAYLOAD",
	}, "\n")
	canonicalHash := sha256.Sum256([]byte(canonicalRequest))
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(canonicalHash[:]),
	}, "\n")
	signature := hex.EncodeToString(hmacSha256(s3SigningKey(secretKey, date, region), stringToSign))
	query.Set("X-Amz-Signature", signature)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func buildOssPresignedGetURL(endpoint, bucket, key, accessKey, secretKey string, expires int64, now time.Time) (string, error) {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	bucket = strings.TrimSpace(bucket)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	key = strings.TrimLeft(strings.TrimSpace(key), "/")
	if endpoint == "" || bucket == "" || key == "" || accessKey == "" || secretKey == "" {
		return "", gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "OSS 签名配置不完整")
	}
	expiresAt := now.UTC().Unix() + normalizeAttachmentSignExpires(expires)
	resource := fmt.Sprintf("/%s/%s", bucket, key)
	stringToSign := strings.Join([]string{http.MethodGet, "", "", fmt.Sprintf("%d", expiresAt), resource}, "\n")
	mac := hmac.New(sha1.New, []byte(secretKey))
	mac.Write([]byte(stringToSign))

	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	parsed, err := url.Parse(targetURL)
	if err != nil {
		return "", err
	}
	query := url.Values{}
	query.Set("OSSAccessKeyId", accessKey)
	query.Set("Expires", fmt.Sprintf("%d", expiresAt))
	query.Set("Signature", base64.StdEncoding.EncodeToString(mac.Sum(nil)))
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func signS3Request(req *http.Request, body []byte, region, accessKey, secretKey string, now time.Time) {
	signS3RequestWithToken(req, body, region, accessKey, secretKey, "", now)
}

func signS3RequestWithToken(req *http.Request, body []byte, region, accessKey, secretKey, sessionToken string, now time.Time) {
	payloadHashBytes := sha256.Sum256(body)
	payloadHash := hex.EncodeToString(payloadHashBytes[:])
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	if strings.TrimSpace(sessionToken) != "" {
		req.Header.Set("X-Amz-Security-Token", strings.TrimSpace(sessionToken))
	}

	canonicalHeaderParts := []string{
		fmt.Sprintf("host:%s", req.URL.Host),
		fmt.Sprintf("x-amz-content-sha256:%s", payloadHash),
		fmt.Sprintf("x-amz-date:%s", amzDate),
	}
	signedHeaderParts := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	if strings.TrimSpace(sessionToken) != "" {
		canonicalHeaderParts = append(canonicalHeaderParts, "x-amz-security-token:"+strings.TrimSpace(sessionToken))
		signedHeaderParts = append(signedHeaderParts, "x-amz-security-token")
	}
	canonicalHeaders := strings.Join(canonicalHeaderParts, "\n") + "\n"
	signedHeaders := strings.Join(signedHeaderParts, ";")
	canonicalRequest := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.RawQuery,
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")
	canonicalHash := sha256.Sum256([]byte(canonicalRequest))
	scope := fmt.Sprintf("%s/%s/s3/aws4_request", date, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hex.EncodeToString(canonicalHash[:]),
	}, "\n")
	signingKey := s3SigningKey(secretKey, date, region)
	signature := hex.EncodeToString(hmacSha256(signingKey, stringToSign))
	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKey, scope, signedHeaders, signature,
	))
}

func s3SigningKey(secretKey, date, region string) []byte {
	kDate := hmacSha256([]byte("AWS4"+secretKey), date)
	kRegion := hmacSha256(kDate, region)
	kService := hmacSha256(kRegion, "s3")
	return hmacSha256(kService, "aws4_request")
}

func hmacSha256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))
	return mac.Sum(nil)
}

func signOssRequest(req *http.Request, bucket, key, contentType, date, accessKey, secretKey string) {
	resource := fmt.Sprintf("/%s/%s", bucket, key)
	stringToSign := strings.Join([]string{req.Method, "", contentType, date, resource}, "\n")
	mac := hmac.New(sha1.New, []byte(secretKey))
	mac.Write([]byte(stringToSign))
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	req.Header.Set("Authorization", "OSS "+accessKey+":"+signature)
}

func deleteAttachmentObject(ctx context.Context, driver, path, rawURL string) error {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "", "local":
		if strings.TrimSpace(path) == "" {
			return nil
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	case "s3", "minio":
		return deleteS3Object(ctx, driver, path)
	case "oss":
		return deleteOssObject(ctx, path)
	default:
		if rawURL == "" {
			return nil
		}
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "未知的存储驱动")
	}
}

func deleteS3Object(ctx context.Context, driver, key string) error {
	endpoint := strings.TrimRight(g.Cfg().MustGet(ctx, "upload."+driver+".endpoint", "").String(), "/")
	bucket := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+driver+".bucket", "").String())
	region := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+driver+".region", "us-east-1").String())
	accessKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+driver+".accessKey", "").String())
	secretKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload."+driver+".secretKey", "").String())
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" || key == "" {
		return nil
	}
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL, nil)
	if err != nil {
		return err
	}
	signS3Request(httpReq, nil, region, accessKey, secretKey, time.Now().UTC())
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("对象存储删除失败: %s %s", resp.Status, string(raw))
}

func deleteOssObject(ctx context.Context, key string) error {
	endpoint := strings.TrimRight(g.Cfg().MustGet(ctx, "upload.oss.endpoint", "").String(), "/")
	bucket := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.bucket", "").String())
	accessKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.accessKey", "").String())
	secretKey := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.oss.secretKey", "").String())
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" || key == "" {
		return nil
	}
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL, nil)
	if err != nil {
		return err
	}
	date := time.Now().UTC().Format(http.TimeFormat)
	httpReq.Header.Set("Date", date)
	signOssRequest(httpReq, bucket, key, "", date, accessKey, secretKey)
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound || (resp.StatusCode >= 200 && resp.StatusCode < 300) {
		return nil
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("OSS 删除失败: %s %s", resp.Status, string(raw))
}

func uploadAllowedExtensions(ctx context.Context) []string {
	value := strings.TrimSpace(g.Cfg().MustGet(ctx, "upload.allowedExt", ".jpg,.jpeg,.png,.gif,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip").String())
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		ext := strings.ToLower(strings.TrimSpace(part))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		result = append(result, ext)
	}
	return result
}

func scanUploadContentBytes(body []byte) error {
	if bytes.Contains(body, []byte(eicarTestSignature)) {
		return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文件安全扫描未通过")
	}
	return nil
}

func scanUploadContent(ctx context.Context, body []byte) error {
	if err := scanUploadContentBytes(body); err != nil {
		return err
	}
	if !g.Cfg().MustGet(ctx, "upload.scan.clamav.enabled", false).Bool() {
		return nil
	}
	return scanUploadContentByCommand(ctx, body)
}

func buildUploadScanCommand(command, filePath string) (string, []string, error) {
	parts := strings.Fields(strings.TrimSpace(command))
	if len(parts) == 0 {
		return "", nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "文件扫描命令不能为空")
	}
	args := append([]string{}, parts[1:]...)
	args = append(args, filePath)
	return parts[0], args, nil
}

func scanUploadContentByCommand(ctx context.Context, body []byte) error {
	tempFile, err := os.CreateTemp("", "vogo-upload-scan-*")
	if err != nil {
		return err
	}
	tempPath := tempFile.Name()
	defer os.Remove(tempPath)
	if _, err := tempFile.Write(body); err != nil {
		_ = tempFile.Close()
		return err
	}
	if err := tempFile.Close(); err != nil {
		return err
	}

	command := g.Cfg().MustGet(ctx, "upload.scan.clamav.command", "clamscan --no-summary").String()
	timeoutSeconds := g.Cfg().MustGet(ctx, "upload.scan.clamav.timeoutSeconds", 30).Int()
	if timeoutSeconds <= 0 {
		timeoutSeconds = 30
	}
	cmdCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSeconds)*time.Second)
	defer cancel()
	name, args, err := buildUploadScanCommand(command, tempPath)
	if err != nil {
		return err
	}
	output, err := exec.CommandContext(cmdCtx, name, args...).CombinedOutput()
	if err == nil {
		return nil
	}
	message := strings.TrimSpace(string(output))
	if len(message) > 512 {
		message = message[:512]
	}
	if message == "" {
		message = err.Error()
	}
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文件安全扫描未通过: "+message)
}

func bytesToMegabytes(size int64) int64 {
	if size <= 0 {
		return 0
	}
	return (size + 1048575) / 1048576
}

func sanitizeUploadFilename(filename string) string {
	filename = strings.TrimSpace(filepath.Base(filename))
	if filename == "." || filename == string(filepath.Separator) || filename == "" {
		return "file"
	}
	return filename
}

func validateUploadSize(size, maxSizeMb int64) error {
	if maxSizeMb <= 0 || size <= maxSizeMb*1048576 {
		return nil
	}
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文件大小超过限制")
}

func validateUploadExtension(filename string, allowed []string) error {
	if len(allowed) == 0 {
		return nil
	}
	ext := strings.ToLower(filepath.Ext(filename))
	for _, item := range allowed {
		if ext == strings.ToLower(strings.TrimSpace(item)) {
			return nil
		}
	}
	return gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "文件类型不允许上传")
}
