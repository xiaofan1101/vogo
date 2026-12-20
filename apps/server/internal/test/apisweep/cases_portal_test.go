package apisweep

import (
	"fmt"
	"net/url"
	"sync"

	"vogo/internal/library/memberoauth"
)

// portal 组的用例：会员端（/member）、官网门户（/cms、/docs）、附件下载凭证、配置中心客户端（/configs、/configfiles、
// /notifications）、开放接口（/job/trigger）和支付回调（/payment）。按主题分在 cases_portal_*_test.go 里，
// 本文件放通用的取值工具、门户和附件的用例，以及共用的数据准备。
//
// 会员端的写接口大多要先拿一次性凭证：重新验证密码得到的 grant、发起流程时自己生成的 verifier/challenge。
// 会改会话版本或账号状态的流程（关二次验证、改密码、注销、解绑）用用例自己注册的会员，巡检的会员登录不受影响。

func init() {
	registerCases(map[string]caseFunc{
		"GET /cms/article/detail":  caseArticleDetail,
		"GET /docs/documents":      caseDocDocuments,
		"GET /docs/detail":         caseDocDetail,
		"GET /attachment/download": caseAttachmentDownload,
	})
}

// dataMap 把响应的 data 当对象读；不是对象时返回空表，取字段时得到空值。
func dataMap(v any) map[string]any {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// dataString 取对象里的字段并转成文本（数字按原样的文本），没有时返回空字符串。
func dataString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// firstItem 取对象里列表字段的第一项。
func firstItem(m map[string]any, key string) map[string]any {
	items, _ := m[key].([]any)
	if len(items) == 0 {
		return map[string]any{}
	}
	return dataMap(items[0])
}

// newVerifier 生成会员认证流程里浏览器自己保管的随机凭证，返回凭证和交给服务端的摘要（challenge）。
func newVerifier() (string, string) {
	verifier, err := memberoauth.Random()
	if err != nil {
		panic(err)
	}
	return verifier, memberoauth.Hash(verifier)
}

// perSweep 按巡检保存用例之间共用的状态（例如同一个开启二次验证的会员），同一进程跑两轮巡检时互不影响。
type perSweep[T any] struct {
	mu     sync.Mutex
	states map[*sweep]*T
}

// get 返回这轮巡检的状态，第一次用时调用 create 建出来。
func (p *perSweep[T]) get(c *caseCtx, create func() *T) *T {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.states == nil {
		p.states = map[*sweep]*T{}
	}
	if st := p.states[c.s]; st != nil {
		return st
	}
	st := create()
	p.states[c.s] = st
	return st
}

// caseArticleDetail 取官网文章列表的第一篇：按 slug 查详情，没有 slug 时按编号查（自动填的 host 是乱填的，会查不到租户的文章）。
func caseArticleDetail(c *caseCtx, req *request) {
	e := c.env()
	item := firstItem(dataMap(c.call("GET /cms/articles", e.tenantAn, request{}).Data), "items")
	req.query = map[string]any{"slug": dataString(item, "slug")}
	if req.query["slug"] == "" {
		req.query = map[string]any{"id": dataString(item, "id")}
	}
	req.as = &e.tenantAn
}

// firstDocCategory 取公开文档目录前两层里第一个有已发布文档的分类的编号：目录按层取，只带分类和文档数，文档要按分类再取。
func firstDocCategory(c *caseCtx) string {
	e := c.env()
	level := func(pid string) []any {
		items, _ := dataMap(c.call("GET /docs/tree", e.tenantAn, request{query: map[string]any{"pid": pid}}).Data)["items"].([]any)
		return items
	}
	top := level("0")
	for _, items := range [][]any{top, childrenOfFirstParent(top, level)} {
		for _, category := range items {
			// 响应按 json.Number 解码，dataString 取到的是原样的数字文本。
			if count := dataString(dataMap(category), "documentCount"); count != "" && count != "0" {
				return dataString(dataMap(category), "id")
			}
		}
	}
	return ""
}

// childrenOfFirstParent 取一层里第一个有子分类的分类的下一层。
func childrenOfFirstParent(items []any, level func(pid string) []any) []any {
	for _, category := range items {
		if hasChildren, _ := dataMap(category)["hasChildren"].(bool); hasChildren {
			return level(dataString(dataMap(category), "id"))
		}
	}
	return nil
}

// caseDocDocuments 取公开文档目录里第一个有文档的分类的第一页（自动填的分类编号可能不是文档分类，只会取到空列表）。
func caseDocDocuments(c *caseCtx, req *request) {
	e := c.env()
	req.query = map[string]any{"categoryId": firstDocCategory(c), "page": 1, "pageSize": 20}
	req.as = &e.tenantAn
}

// caseDocDetail 取公开文档目录里第一个有文档的分类的第一篇文档的 slug。
func caseDocDetail(c *caseCtx, req *request) {
	e := c.env()
	query := map[string]any{"categoryId": firstDocCategory(c)}
	item := firstItem(dataMap(c.call("GET /docs/documents", e.tenantAn, request{query: query}).Data), "items")
	req.query = map[string]any{"slug": dataString(item, "slug")}
	req.as = &e.tenantAn
}

// caseAttachmentDownload 走后台真实流程：上传一个附件（文件落在本地存储），再取它的临时访问地址，下载凭证在地址的 token 参数里。
// 测试数据里的附件只有记录、本地没有文件，下载不到。
func caseAttachmentDownload(c *caseCtx, req *request) {
	e := c.env()
	uploaded := c.call("POST /admin/attachment/upload", e.tenant, request{files: map[string]string{"file": "png"}})
	id := dataString(dataMap(uploaded.Data), "id")
	signed := c.call("GET /admin/attachment/sign-url", e.tenant, request{query: map[string]any{"id": id}})
	token := ""
	if u, err := url.Parse(dataString(dataMap(signed.Data), "url")); err == nil {
		token = u.Query().Get("token")
	}
	req.query = map[string]any{"token": token}
	req.as = &e.tenantAn
}
