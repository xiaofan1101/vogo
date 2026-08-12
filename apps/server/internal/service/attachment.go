package service

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gfile"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "vogo/api/admin/common"
	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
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

type s3Credentials struct {
	AccessKey    string
	SecretKey    string
	SessionToken string
}

type awsCredentialResponse struct {
	AccessKeyID     string `json:"AccessKeyId"`
	SecretAccessKey string `json:"SecretAccessKey"`
	Token           string `json:"Token"`
}

var attachmentService = &sAttachment{}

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

	dataScope, err := Role().CurrentDataScope(ctx)
	if err != nil {
		return nil, err
	}

	buildModel := func() *gdb.Model {
		model := dao.SysAttachment.Ctx(ctx).
			As("a").
			LeftJoin("admin_user creator", "creator.id = a.created_by AND creator.tenant_id = a.tenant_id AND creator.deleted_at IS NULL").
			Where("a.tenant_id", tenantId)
		if req.Name != "" {
			model = model.Where("a.name ILIKE ?", "%"+req.Name+"%")
		}
		if req.Ext != "" {
			model = model.Where("a.ext", req.Ext)
		}
		if req.Driver != "" {
			model = model.Where("a.driver", req.Driver)
		}
		return applyDataScopeModelCondition(model, dataScopeColumns{
			Alias:        "creator",
			UserIdColumn: "id",
			DeptIdColumn: "dept_id",
		}, dataScope)
	}

	total, err := buildModel().Count()
	if err != nil {
		return nil, err
	}

	offset := (req.Page - 1) * req.PageSize
	var result []v1.AttachmentItem
	if err := buildModel().
		Fields("a.id, a.name, a.url, a.size, a.ext, a.mime_type, a.driver, a.path, a.status, a.created_by, a.created_at").
		Order("a.created_at DESC, a.id DESC").
		Limit(offset, req.PageSize).
		Scan(&result); err != nil {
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

	for _, id := range ids {
		if err := checkCreatorDataScopeAccess(ctx, "sys_attachment", "a", id); err != nil {
			return err
		}
		var item struct {
			Id       int64  `json:"id"`
			TenantId string `json:"tenant_id"`
			Driver   string `json:"driver"`
			Path     string `json:"path"`
			Url      string `json:"url"`
		}
		if err := dao.SysAttachment.Ctx(ctx).
			Fields("id, tenant_id, driver, path, url").
			Where(do.SysAttachment{Id: id, TenantId: tenantId}).
			Scan(&item); err != nil {
			return err
		}
		if item.Id == 0 {
			continue
		}
		if _, err := dao.SysAttachment.Ctx(ctx).
			Where(do.SysAttachment{Id: id, TenantId: tenantId}).
			Data(do.SysAttachment{DeletedBy: userId}).
			Update(); err != nil {
			return err
		}
		if _, err := dao.SysAttachment.Ctx(ctx).
			Where(do.SysAttachment{Id: id, TenantId: tenantId}).
			Delete(); err != nil {
			return err
		}
		if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).Data(do.SysAttachmentDeleteQueue{
			Id:           utility.GenID(),
			TenantId:     item.TenantId,
			AttachmentId: item.Id,
			Driver:       item.Driver,
			Path:         item.Path,
			Url:          item.Url,
			Status:       "pending",
		}).Insert(); err != nil {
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
	_, err := dao.SysAttachment.Ctx(ctx).Data(do.SysAttachment{
		Id:        id,
		TenantId:  tenantId,
		Name:      req.Name,
		Url:       req.Url,
		Size:      req.Size,
		Ext:       req.Ext,
		MimeType:  req.MimeType,
		Driver:    req.Driver,
		Path:      req.Path,
		CreatedBy: userId,
	}).Insert()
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
	return s.SignUrlForTenant(ctx, tenantId, id)
}

// SignUrlForTenant 获取指定租户附件的临时访问地址，供已完成租户校验的内部服务使用。
func (s *sAttachment) SignUrlForTenant(ctx context.Context, tenantId string, id int64) (*v1.AttachmentSignUrlRes, error) {
	if strings.TrimSpace(tenantId) == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "租户上下文不能为空")
	}
	var attachment struct {
		Id     int64  `json:"id"`
		Driver string `json:"driver"`
		Path   string `json:"path"`
		Url    string `json:"url"`
	}
	if err := dao.SysAttachment.Ctx(ctx).
		Fields("id, driver, path, url").
		Where(do.SysAttachment{Id: id, TenantId: tenantId}).
		Scan(&attachment); err != nil {
		return nil, err
	}
	if attachment.Id == 0 {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamInvalid, "", nil), "附件不存在")
	}

	expires := normalizeAttachmentSignExpires(Config().RuntimeInt64(ctx, "upload.signUrlExpireSeconds", "upload.signUrlExpireSeconds", 300))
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
	if err := dao.SysAttachmentDeleteQueue.Ctx(ctx).
		Fields("id, driver, path, url").
		Where(do.SysAttachmentDeleteQueue{TenantId: tenantId, Status: "pending"}).
		Order("created_at ASC").
		Limit(50).
		Scan(&items); err != nil {
		return err
	}
	for _, item := range items {
		if err := deleteAttachmentObject(ctx, item.Driver, item.Path, item.Url); err != nil {
			_, _ = dao.SysAttachmentDeleteQueue.Ctx(ctx).
				Where(do.SysAttachmentDeleteQueue{Id: item.Id, TenantId: tenantId}).
				Data(do.SysAttachmentDeleteQueue{
					Status:     gdb.Raw("CASE WHEN retry_count >= 4 THEN 'failed' ELSE 'pending' END"),
					RetryCount: gdb.Raw("retry_count + 1"),
					Error:      err.Error(),
				}).
				Update()
			continue
		}
		if _, err := dao.SysAttachmentDeleteQueue.Ctx(ctx).
			Where(do.SysAttachmentDeleteQueue{Id: item.Id, TenantId: tenantId}).
			Data(do.SysAttachmentDeleteQueue{
				Status:      "done",
				Error:       "",
				ProcessedAt: gtime.Now(),
			}).
			Update(); err != nil {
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
		endpoint := uploadConfigString(ctx, driver, "endpoint", "")
		bucket := uploadConfigString(ctx, driver, "bucket", "")
		region := uploadConfigString(ctx, driver, "region", "us-east-1")
		creds, err := resolveS3Credentials(ctx, driver)
		if err != nil {
			publicURL := objectStoragePublicURL(uploadConfigString(ctx, driver, "publicBaseUrl", ""), path)
			if publicURL != path {
				return publicURL, nil
			}
			return "", err
		}
		return buildS3PresignedGetURLWithToken(endpoint, bucket, path, region, creds.AccessKey, creds.SecretKey, creds.SessionToken, expires, now)
	case "oss":
		endpoint := uploadConfigString(ctx, "oss", "endpoint", "")
		bucket := uploadConfigString(ctx, "oss", "bucket", "")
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
	driver := strings.ToLower(strings.TrimSpace(Config().RuntimeString(ctx, "upload.driver", "upload.driver", "local")))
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

func uploadConfigString(ctx context.Context, driver, key, fallback string) string {
	configKey := "upload." + driver + "." + key
	return Config().RuntimeString(ctx, configKey, configKey, fallback)
}

func (localAttachmentStorage) Save(ctx context.Context, tenantId string, req *v1.AttachmentUploadReq) (*v1.AttachmentUploadReq, error) {
	maxSizeMb := Config().RuntimeInt64(ctx, "upload.maxSizeMb", "upload.maxSizeMb", 100)
	if err := validateUploadSize(req.File.Size, maxSizeMb); err != nil {
		return nil, err
	}

	originalName := sanitizeUploadFilename(req.File.Filename)
	if err := validateUploadExtension(originalName, uploadAllowedExtensions(ctx)); err != nil {
		return nil, err
	}

	uploadRoot := Config().RuntimeString(ctx, "upload.localPath", "upload.localPath", "./resource/upload")
	publicPrefix := strings.TrimRight(Config().RuntimeString(ctx, "upload.publicPrefix", "upload.publicPrefix", "/api/v1/upload"), "/")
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
	endpoint := strings.TrimRight(uploadConfigString(ctx, s.driver, "endpoint", ""), "/")
	bucket := strings.TrimSpace(uploadConfigString(ctx, s.driver, "bucket", ""))
	region := strings.TrimSpace(uploadConfigString(ctx, s.driver, "region", "us-east-1"))
	creds, err := resolveS3Credentials(ctx, s.driver)
	if err != nil {
		return nil, err
	}
	if endpoint == "" || bucket == "" {
		return nil, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "对象存储配置不完整")
	}

	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(object.Key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL, bytes.NewReader(object.Body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", object.MimeType)
	httpReq.Header.Set("Content-Length", fmt.Sprintf("%d", len(object.Body)))
	signS3RequestWithToken(httpReq, object.Body, region, creds.AccessKey, creds.SecretKey, creds.SessionToken, time.Now().UTC())
	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("对象存储上传失败: %s %s", resp.Status, string(raw))
	}

	object.Url = objectStoragePublicURL(uploadConfigString(ctx, s.driver, "publicBaseUrl", ""), object.Key)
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
	endpoint := strings.TrimRight(uploadConfigString(ctx, "oss", "endpoint", ""), "/")
	bucket := strings.TrimSpace(uploadConfigString(ctx, "oss", "bucket", ""))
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

	object.Url = objectStoragePublicURL(uploadConfigString(ctx, "oss", "publicBaseUrl", ""), object.Key)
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
	maxSizeMb := Config().RuntimeInt64(ctx, "upload.maxSizeMb", "upload.maxSizeMb", 100)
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
	return buildS3PresignedGetURLWithToken(endpoint, bucket, key, region, accessKey, secretKey, "", expires, now)
}

func buildS3PresignedGetURLWithToken(endpoint, bucket, key, region, accessKey, secretKey, sessionToken string, expires int64, now time.Time) (string, error) {
	endpoint = strings.TrimRight(strings.TrimSpace(endpoint), "/")
	bucket = strings.TrimSpace(bucket)
	region = strings.TrimSpace(region)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	sessionToken = strings.TrimSpace(sessionToken)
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
	if sessionToken != "" {
		query.Set("X-Amz-Security-Token", sessionToken)
	}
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
	endpoint := strings.TrimRight(uploadConfigString(ctx, driver, "endpoint", ""), "/")
	bucket := strings.TrimSpace(uploadConfigString(ctx, driver, "bucket", ""))
	region := strings.TrimSpace(uploadConfigString(ctx, driver, "region", "us-east-1"))
	if endpoint == "" || bucket == "" || key == "" {
		return nil
	}
	creds, err := resolveS3Credentials(ctx, driver)
	if err != nil {
		return nil
	}
	targetURL := fmt.Sprintf("%s/%s/%s", endpoint, bucket, escapeObjectKey(key))
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL, nil)
	if err != nil {
		return err
	}
	signS3RequestWithToken(httpReq, nil, region, creds.AccessKey, creds.SecretKey, creds.SessionToken, time.Now().UTC())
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

func resolveS3Credentials(ctx context.Context, driver string) (s3Credentials, error) {
	creds := s3Credentials{
		AccessKey:    strings.TrimSpace(uploadConfigString(ctx, driver, "accessKey", "")),
		SecretKey:    strings.TrimSpace(uploadConfigString(ctx, driver, "secretKey", "")),
		SessionToken: strings.TrimSpace(uploadConfigString(ctx, driver, "sessionToken", "")),
	}
	if creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	if creds = s3CredentialsFromEnv(); creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	if creds, err := s3CredentialsFromContainer(ctx); err == nil && creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	if creds, err := s3CredentialsFromIMDS(ctx); err == nil && creds.AccessKey != "" && creds.SecretKey != "" {
		return creds, nil
	}
	return s3Credentials{}, gerror.NewCode(gcode.New(consts.CodeParamMissing, "", nil), "S3 凭证不存在，请配置 AK/SK 或使用云上 Role")
}

func s3CredentialsFromEnv() s3Credentials {
	return s3Credentials{
		AccessKey:    strings.TrimSpace(os.Getenv("AWS_ACCESS_KEY_ID")),
		SecretKey:    strings.TrimSpace(os.Getenv("AWS_SECRET_ACCESS_KEY")),
		SessionToken: strings.TrimSpace(os.Getenv("AWS_SESSION_TOKEN")),
	}
}

func s3CredentialsFromContainer(ctx context.Context) (s3Credentials, error) {
	uri := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_FULL_URI"))
	if uri == "" {
		relative := strings.TrimSpace(os.Getenv("AWS_CONTAINER_CREDENTIALS_RELATIVE_URI"))
		if relative == "" {
			return s3Credentials{}, gerror.New("container credential uri empty")
		}
		uri = "http://169.254.170.2" + relative
	}
	return fetchS3CredentialJSON(ctx, uri, map[string]string{
		"Authorization": strings.TrimSpace(os.Getenv("AWS_CONTAINER_AUTHORIZATION_TOKEN")),
	})
}

func s3CredentialsFromIMDS(ctx context.Context) (s3Credentials, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	tokenReq, err := http.NewRequestWithContext(requestCtx, http.MethodPut, "http://169.254.169.254/latest/api/token", nil)
	if err != nil {
		return s3Credentials{}, err
	}
	tokenReq.Header.Set("X-aws-ec2-metadata-token-ttl-seconds", "21600")
	tokenResp, err := http.DefaultClient.Do(tokenReq)
	if err != nil {
		return s3Credentials{}, err
	}
	defer tokenResp.Body.Close()
	if tokenResp.StatusCode < 200 || tokenResp.StatusCode >= 300 {
		return s3Credentials{}, fmt.Errorf("IMDS token 获取失败: %s", tokenResp.Status)
	}
	tokenBytes, err := io.ReadAll(io.LimitReader(tokenResp.Body, 2048))
	if err != nil {
		return s3Credentials{}, err
	}
	token := strings.TrimSpace(string(tokenBytes))

	roleReq, err := http.NewRequestWithContext(requestCtx, http.MethodGet, "http://169.254.169.254/latest/meta-data/iam/security-credentials/", nil)
	if err != nil {
		return s3Credentials{}, err
	}
	roleReq.Header.Set("X-aws-ec2-metadata-token", token)
	roleResp, err := http.DefaultClient.Do(roleReq)
	if err != nil {
		return s3Credentials{}, err
	}
	defer roleResp.Body.Close()
	if roleResp.StatusCode < 200 || roleResp.StatusCode >= 300 {
		return s3Credentials{}, fmt.Errorf("IMDS role 获取失败: %s", roleResp.Status)
	}
	roleBytes, err := io.ReadAll(io.LimitReader(roleResp.Body, 2048))
	if err != nil {
		return s3Credentials{}, err
	}
	roleName := strings.TrimSpace(strings.Split(string(roleBytes), "\n")[0])
	if roleName == "" {
		return s3Credentials{}, gerror.New("IMDS role 为空")
	}
	return fetchS3CredentialJSON(requestCtx, "http://169.254.169.254/latest/meta-data/iam/security-credentials/"+url.PathEscape(roleName), map[string]string{
		"X-aws-ec2-metadata-token": token,
	})
}

func fetchS3CredentialJSON(ctx context.Context, uri string, headers map[string]string) (s3Credentials, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, uri, nil)
	if err != nil {
		return s3Credentials{}, err
	}
	for key, value := range headers {
		if strings.TrimSpace(value) != "" {
			req.Header.Set(key, value)
		}
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return s3Credentials{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return s3Credentials{}, fmt.Errorf("S3 临时凭证获取失败: %s", resp.Status)
	}
	var body awsCredentialResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body); err != nil {
		return s3Credentials{}, err
	}
	return s3Credentials{
		AccessKey:    strings.TrimSpace(body.AccessKeyID),
		SecretKey:    strings.TrimSpace(body.SecretAccessKey),
		SessionToken: strings.TrimSpace(body.Token),
	}, nil
}

func deleteOssObject(ctx context.Context, key string) error {
	endpoint := strings.TrimRight(uploadConfigString(ctx, "oss", "endpoint", ""), "/")
	bucket := strings.TrimSpace(uploadConfigString(ctx, "oss", "bucket", ""))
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
	value := strings.TrimSpace(Config().RuntimeString(ctx, "upload.allowedExt", "upload.allowedExt", ".jpg,.jpeg,.png,.gif,.pdf,.txt,.doc,.docx,.xls,.xlsx,.zip"))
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
