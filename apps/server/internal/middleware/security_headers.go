package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	systemconfig "vogo/internal/service/system/config"
)

// DefaultContentSecurityPolicy 是后台 /admin/ 与门户 / 入口页的默认 CSP，后台「系统配置」的入口页 CSP
// 留空时使用。逐项理由：
//   - script-src 'self'：两个前端只加载同源脚本；后台加载页的主题脚本是内联的，服务端按入口页内容追加它的 sha256。
//   - style-src 'unsafe-inline'：Ant Design Vue 的 CSS-in-JS、主题变量、加载页都在运行时插入 <style>。
//   - img-src data: blob: http: https:：租户 Logo、门户内容图片是任意外链；对象存储（S3/MinIO/OSS）的附件、头像
//     用预签名直链显示，域名由存储配置决定；裁剪、上传预览用 data:/blob:。生产环境的 http: 图片会被浏览器按混合内容升级或拦截。
//   - connect-src 'self'：接口、通知流（fetch 读取的 SSE）都在同源 /api/v1；上传都经 Server 中转，不直传对象存储；
//     CSP3 的 'self' 也覆盖同源的 ws:/wss:。图标已离线打包，不访问 Iconify 公网接口。
//   - frame-src 'self' https:：后台菜单可以配置内嵌任意外部页面（iframe）。
//   - frame-ancestors 'self'：与 X-Frame-Options: SAMEORIGIN 一致，只允许同源嵌入。
//   - form-action 'self'：第三方登录、支付都用页面跳转，不提交表单到外部。
const DefaultContentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: http: https:; font-src 'self' data:; connect-src 'self'; frame-src 'self' https:; " +
	"frame-ancestors 'self'; form-action 'self'; base-uri 'self'; object-src 'none'"

const (
	// hstsHeaderValue 只在确认是 HTTPS 访问时发送；不加 includeSubDomains，免得影响同一主域下还没有 HTTPS 的其他站点。
	hstsHeaderValue = "max-age=31536000"
	// permissionsPolicyHeaderValue 关闭两个前端都不用的设备和支付能力；全屏、剪贴板仍可用（后台有全屏和复制按钮）。
	permissionsPolicyHeaderValue = "accelerometer=(), camera=(), geolocation=(), gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=()"
)

var (
	pageContentSecurityPolicy    atomic.Pointer[string]
	configureSecurityHeadersOnce sync.Once
	inlineScriptPattern          = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	scriptSrcAttributePattern    = regexp.MustCompile(`(?i)(?:^|\s)src\s*=`)
)

// ConfigureSecurityHeaders 按后台「系统配置」的入口页 CSP（只有平台能改）设置入口页的 Content-Security-Policy，之后值变化时
// 重新设置，不用重启。在开始处理请求前调用：这时还没读到库里的值，先用默认值，ApplyRuntime 读到库里的值后再按它设置。
// 多次调用只登记一次。
func ConfigureSecurityHeaders(ctx context.Context) {
	configureSecurityHeadersOnce.Do(func() {
		systemconfig.Config().OnPlatformRuntimeChange(ctx, []string{systemconfig.ContentSecurityPolicyKey}, applyContentSecurityPolicy)
	})
}

// applyContentSecurityPolicy 按入口页 CSP 的当前值设置策略。值保存时已校验；库里的值仍无效时（例如从旧备份恢复）
// 沿用当前策略并记警告，不让服务因此停下。
func applyContentSecurityPolicy(ctx context.Context) {
	policy, ok := normalizeContentSecurityPolicy(systemconfig.Config().PlatformRuntimeString(systemconfig.ContentSecurityPolicyKey))
	if !ok {
		g.Log().Warningf(ctx, "后台配置的入口页 CSP 含换行或其他控制字符，沿用当前策略")
		return
	}
	pageContentSecurityPolicy.Store(&policy)
}

// normalizeContentSecurityPolicy 去掉首尾空白，留空用默认值；含控制字符（换行等，可拆出额外的响应头）时返回 false。
func normalizeContentSecurityPolicy(raw string) (string, bool) {
	policy := strings.TrimSpace(raw)
	if policy == "" {
		return DefaultContentSecurityPolicy, true
	}
	for _, char := range policy {
		if (char < 0x20 && char != '\t') || char == 0x7f {
			return "", false
		}
	}
	return policy, true
}

// SecurityHeaders 给所有响应加通用安全头，作为 HookBeforeServe 钩子注册：静态文件不经过中间件，钩子对它们同样生效。
// 处理器之后再设置的同名头（例如登录回调页的 Referrer-Policy: no-referrer）覆盖这里的默认值。
func SecurityHeaders(r *ghttp.Request) {
	header := r.Response.Header()
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "SAMEORIGIN")
	header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	header.Set("Permissions-Policy", permissionsPolicyHeaderValue)
	if clientIPResolver.Load().Scheme(r.Request) == "https" {
		header.Set("Strict-Transport-Security", hstsHeaderValue)
	}
	if page, ok := staticHTMLPage(r); ok {
		SetPageContentSecurityPolicy(r, page)
	}
}

// SetPageContentSecurityPolicy 给前端入口页设置 CSP：配置的策略加上入口页内联脚本的 sha256（追加到 script-src）。
func SetPageContentSecurityPolicy(r *ghttp.Request, page []byte) {
	r.Response.Header().Set("Content-Security-Policy", contentSecurityPolicyForPage(currentContentSecurityPolicy(), page))
}

func currentContentSecurityPolicy() string {
	if policy := pageContentSecurityPolicy.Load(); policy != nil {
		return *policy
	}
	return DefaultContentSecurityPolicy
}

// staticHTMLPage 返回静态文件服务将要直接返回的 HTML 文件内容（例如 /admin/ 的 index.html）；
// 读不到内容时仍返回 true，按不含内联脚本的页面设置 CSP。
func staticHTMLPage(r *ghttp.Request) ([]byte, bool) {
	file := r.StaticFile
	if file == nil || file.IsDir {
		return nil, false
	}
	if file.File != nil {
		if !isHTMLFile(file.File.Name()) {
			return nil, false
		}
		return file.File.Content(), true
	}
	if !isHTMLFile(file.Path) {
		return nil, false
	}
	content, err := os.ReadFile(file.Path)
	if err != nil {
		return nil, true
	}
	return content, true
}

func isHTMLFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return ext == ".html" || ext == ".htm"
}

// contentSecurityPolicyForPage 把页面内联脚本的哈希追加到 script-src。策略里没有 script-src 时原样返回
// （内联脚本按 default-src 处理）；自定义策略要放行后台加载页的主题脚本，就保留 script-src 指令。
func contentSecurityPolicyForPage(policy string, page []byte) string {
	hashes := inlineScriptHashes(page)
	if len(hashes) == 0 {
		return policy
	}
	directives := make([]string, 0, strings.Count(policy, ";")+1)
	extended := false
	for _, directive := range strings.Split(policy, ";") {
		fields := strings.Fields(directive)
		if len(fields) == 0 {
			continue
		}
		if !extended && strings.EqualFold(fields[0], "script-src") {
			fields = append(fields, hashes...)
			extended = true
		}
		directives = append(directives, strings.Join(fields, " "))
	}
	if !extended {
		return policy
	}
	return strings.Join(directives, "; ")
}

// inlineScriptHashes 计算页面中每个内联 <script> 正文的 CSP 哈希（去重，保持出现顺序）；带 src 的外部脚本跳过。
func inlineScriptHashes(page []byte) []string {
	var hashes []string
	seen := map[string]bool{}
	for _, match := range inlineScriptPattern.FindAllSubmatch(page, -1) {
		if scriptSrcAttributePattern.Match(match[1]) || len(match[2]) == 0 {
			continue
		}
		sum := sha256.Sum256(match[2])
		hash := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		if !seen[hash] {
			seen[hash] = true
			hashes = append(hashes, hash)
		}
	}
	return hashes
}
