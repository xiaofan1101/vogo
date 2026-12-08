package configcenter

import (
	"context"
	"errors"
	"maps"
	"sync"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/bizctx"
	"vogo/internal/library/clientip"
	"vogo/internal/library/safelog"
	"vogo/internal/library/tenancy"
	"vogo/internal/model"
	systemopenapi "vogo/internal/service/system/openapi"
)

// 配置长轮询的并发上限，按本进程计数（多实例部署时总容量随实例数增长），超出时立即拒绝、不排队。
//   - 单个凭据：Apollo 客户端每个进程只保持一条长轮询（一个请求带上全部命名空间），同一环境的 Token 通常由该服务的全部实例共用，
//     公开接口的 publicKey 也由所有调用方共用，所以按“一个服务落到本进程的实例数”给足余量。
//   - 单个租户：一个租户通常有多个应用和环境，上限是单凭据的两倍，同时防止一个租户或泄露的凭据占满本进程。
//   - 本进程：限制 goroutine、连接占用和一次发布需要唤醒的等待者规模。
const (
	clientLongPollCredentialLimit = 500
	clientLongPollTenantLimit     = 1000
	clientLongPollProcessLimit    = 5000
)

// 公开接口的 publicKey 任何人都拿得到，公开长轮询另有上限，占满后同租户和其他租户的 Token 客户端仍有名额。
// 来源都按 clientip.Bucket 计数：IPv6 按所在 /64，IPv4 按单个地址，与开放接口限流的 IP 桶一致。
//   - 同一 IP：正常调用方每个进程一条，同一出口 IP 后面的大批服务实例应改用 Token。
//   - 单个租户、本进程：各只给公开长轮询一半的名额。
//   - 同一 publicKey、同一 IP：只有凭据总数和“同一 IP”上限时，10 个来源各挂满 50 条就占满一个公开凭据的 500 条，
//     这个租户其他来源的公开客户端都订阅不了。与开放接口限流的 PerCredentialIP 同样的思路，每个来源最多占用凭据名额的
//     1/clientPublicLongPollSources（500/25 = 20 条），要占满一个公开凭据需要同时控制这么多个 IP 桶。
//   - 同一租户、同一 IP：一个租户可以发布多个 publicKey，租户的公开名额由它们共用；只按凭据限制时，来源轮流使用 10 个
//     publicKey 就能各挂满“同一 IP”的 50 条，10 个来源同样占满租户的 500 条。按与凭据维度相同的比例，每个来源最多占用
//     租户公开名额的 1/clientPublicLongPollSources（500/25 = 20 条），无论租户有多少个 publicKey，占满都需要这么多个 IP 桶。
//     当前两项都是 20 条，“同一租户、同一 IP”先到；凭据一项保证租户公开名额调整后，单个凭据仍按自己的名额计比例。
//   - 同一 publicKey、同一网络；同一租户、同一网络：IP 桶按 /64 计，拿到一个 /48 就能换出 65536 个 /64，上面两项各自凑够
//     25 个 IP 桶不费吹灰之力。两项再按 clientip.NetworkBucket（IPv6 按所在 /48）各限 clientip.NetworkBucketIPShares 个 IP 桶的名额
//     （20 × 4 = 80 条），一个 /48 最多占凭据或租户公开名额的 4/25，占满需要同时控制 7 个 /48。IPv4 的网络桶就是 IP 桶本身，
//     网络桶上限比 IP 桶大，对 IPv4 不起作用。
//
// 被这些上限拒绝的客户端仍能读取配置，只是收不到变更推送，Apollo 客户端会按失败退避重试并靠定时拉取更新。
const (
	clientPublicLongPollIPLimit      = 50
	clientPublicLongPollTenantLimit  = clientLongPollTenantLimit / 2
	clientPublicLongPollProcessLimit = clientLongPollProcessLimit / 2
	// clientPublicLongPollSources 取 25：同一出口 IP（办公室 NAT、CGNAT、节点 SNAT）后面每个 publicKey 还能挂 20 条，
	// 不至于让正常的公开客户端大面积退化成定时拉取；攻击者仍要同时控制 25 个 IP 桶才能占满一个凭据或租户的公开名额。
	clientPublicLongPollSources           = 25
	clientPublicLongPollCredentialIPLimit = clientLongPollCredentialLimit / clientPublicLongPollSources
	clientPublicLongPollTenantIPLimit     = clientPublicLongPollTenantLimit / clientPublicLongPollSources
	// 同一 /48 里同一站点通常只有几个子网订阅同一份公开配置，几个 IP 桶的名额足够；更多实例的部署应改用 Token。
	clientPublicLongPollCredentialNetworkLimit = clientPublicLongPollCredentialIPLimit * clientip.NetworkBucketIPShares
	clientPublicLongPollTenantNetworkLimit     = clientPublicLongPollTenantIPLimit * clientip.NetworkBucketIPShares
)

const (
	// clientReleaseScanInterval 租户变更观察者查询最新发布通知的周期，与 Apollo ReleaseMessageScanner 默认的 1 秒一致。
	// 发布可能来自别的后端进程，观察者查库发现变化，不依赖本进程的发布事件。
	clientReleaseScanInterval = time.Second
	// clientPermissionRecheckInterval 等待期间复核订阅授权的周期。同一凭据的长轮询共用复核结果，结果在一个周期内有效，
	// Token 停用、过期或缩小命名空间范围后，等待中的长轮询最迟约两个周期内断开。
	clientPermissionRecheckInterval = 10 * time.Second
	// clientPermissionRefreshTimeout 一次授权复核查库的时限，数据库慢时等待中的长轮询不会因此拖过自己的超时太久。
	clientPermissionRefreshTimeout = 5 * time.Second
)

var clientLongPolls = newClientLongPollHub(
	clientLongPollLimits{credential: clientLongPollCredentialLimit, tenant: clientLongPollTenantLimit, process: clientLongPollProcessLimit,
		public: clientPublicPollLimits{perIP: clientPublicLongPollIPLimit, perCredentialIP: clientPublicLongPollCredentialIPLimit,
			perTenantIP: clientPublicLongPollTenantIPLimit, perCredentialNetwork: clientPublicLongPollCredentialNetworkLimit,
			perTenantNetwork: clientPublicLongPollTenantNetworkLimit, tenant: clientPublicLongPollTenantLimit, process: clientPublicLongPollProcessLimit}},
	clientReleaseScanInterval, clientPermissionRecheckInterval, scanTenantLatestReleaseMessages, refreshClientSubscriptionAccess,
)

type clientLongPollLimits struct {
	credential, tenant, process int
	public                      clientPublicPollLimits
}

// clientPublicPollLimits 是公开长轮询额外的上限，不大于 0 的一项不限制。
type clientPublicPollLimits struct {
	perIP, perCredentialIP, perTenantIP, perCredentialNetwork, perTenantNetwork, tenant, process int
}

func reachedLimit(active, limit int) bool { return limit > 0 && active >= limit }

// clientCredentialKey 标识一个调用凭据：Token 按 Key ID 计，公开接口按 publicKey 计。
type clientCredentialKey struct {
	tenantID string
	public   bool
	key      string
}

// clientPermissionKey 是一次授权复核的全部输入，输入完全相同的长轮询才共用复核结果。
type clientPermissionKey struct {
	credential              clientCredentialKey
	code                    string
	registrationID, tokenID int64
}

type (
	clientReleaseScanFunc       func(ctx context.Context, tenantID string) (map[int64]int64, error)
	clientPermissionRefreshFunc func(ctx context.Context, access model.OpenAPIAccess, code string) (model.OpenAPIAccess, error)
)

// clientLongPollHub 登记本进程的配置长轮询：计算并发名额，按租户共享变更观察者，按凭据共享授权复核。
type clientLongPollHub struct {
	limits          clientLongPollLimits
	scanInterval    time.Duration
	recheckInterval time.Duration
	scan            clientReleaseScanFunc
	refresh         clientPermissionRefreshFunc

	mu          sync.Mutex
	total       int
	publicTotal int
	publicIPs   map[string]int // 键是 clientip.Bucket：IPv6 按所在 /64 计数，IPv4 按单个地址计数
	tenants     map[string]*clientTenantPolls
	credentials map[clientCredentialKey]*clientCredentialPolls
}

type clientTenantPolls struct {
	active         int
	public         int
	publicSources  map[string]int // 公开长轮询按 clientip.Bucket 计的来源占用，同租户的全部 publicKey 合计
	publicNetworks map[string]int // 公开长轮询按 clientip.NetworkBucket 计的网络占用，同租户的全部 publicKey 合计
	watch          *clientReleaseWatch
}

type clientCredentialPolls struct {
	active   int
	sources  map[string]int // 公开凭据按 clientip.Bucket 计的来源占用；Token 不按来源限制，为 nil
	networks map[string]int // 公开凭据按 clientip.NetworkBucket 计的网络占用；Token 为 nil
	checks   map[clientPermissionKey]*clientPermissionCheck
}

// clientLongPollLease 是一条长轮询占用的名额，release 可重复调用，只归还一次。
type clientLongPollLease struct {
	hub           *clientLongPollHub
	credential    clientCredentialKey
	ipBucket      string
	networkBucket string
	tenant        *clientTenantPolls
	credentials   *clientCredentialPolls
	once          sync.Once
}

func newClientLongPollHub(limits clientLongPollLimits, scanInterval, recheckInterval time.Duration, scan clientReleaseScanFunc, refresh clientPermissionRefreshFunc) *clientLongPollHub {
	return &clientLongPollHub{
		limits: limits, scanInterval: scanInterval, recheckInterval: recheckInterval, scan: scan, refresh: refresh,
		publicIPs: make(map[string]int), tenants: make(map[string]*clientTenantPolls), credentials: make(map[clientCredentialKey]*clientCredentialPolls),
	}
}

// acquire 领取一个长轮询名额；凭据、租户或本进程的名额用完时立即返回“请求过多”，不排队等待。
func (h *clientLongPollHub) acquire(ctx context.Context, identity model.ConfigCenterClientIdentity) (*clientLongPollLease, error) {
	if identity.ManagedAccess == nil {
		return nil, configCenterPermissionError("config_center.managed_access_missing")
	}
	credential := clientCredentialKey{tenantID: identity.TenantId, public: identity.ManagedAccess.Public, key: identity.ManagedAccess.Key}
	// 同一 /64 内的 IPv6 地址可以随意更换，“同一 IP”上限按 clientip.Bucket 计数，否则换地址就能绕过；
	// 同一 /48 内的 /64 也可以随意更换，公开凭据和租户另按 clientip.NetworkBucket 计数。
	clientIP := bizctx.ClientIP(ctx)
	ipBucket, networkBucket := clientip.Bucket(clientIP), clientip.NetworkBucket(clientIP)
	h.mu.Lock()
	tenant, credentials := h.tenants[credential.tenantID], h.credentials[credential]
	tenantActive, tenantPublic, credentialActive := 0, 0, 0
	if tenant != nil {
		tenantActive, tenantPublic = tenant.active, tenant.public
	}
	if credentials != nil {
		credentialActive = credentials.active
	}
	exceeded := ""
	if credential.public {
		exceeded = h.exceededPublicSourceLimit(tenant, credentials, ipBucket, networkBucket)
	}
	switch {
	case exceeded != "": // 已超出公开长轮询的来源上限
	case reachedLimit(credentialActive, h.limits.credential):
		exceeded = "credential"
	case reachedLimit(tenantActive, h.limits.tenant):
		exceeded = "tenant"
	case reachedLimit(h.total, h.limits.process):
		exceeded = "process"
	case credential.public && reachedLimit(h.publicIPs[ipBucket], h.limits.public.perIP):
		exceeded = "public-ip"
	case credential.public && reachedLimit(tenantPublic, h.limits.public.tenant):
		exceeded = "public-tenant"
	case credential.public && reachedLimit(h.publicTotal, h.limits.public.process):
		exceeded = "public-process"
	}
	if exceeded != "" {
		h.mu.Unlock()
		g.Log().Warningf(ctx, "配置长轮询超过并发上限 limit=%s tenant=%s public=%t ip=%s", exceeded, credential.tenantID, credential.public, bizctx.ClientIP(ctx))
		return nil, configCenterError("config_center.longpoll_too_many")
	}
	if tenant == nil {
		tenant = &clientTenantPolls{publicSources: make(map[string]int), publicNetworks: make(map[string]int)}
		h.tenants[credential.tenantID] = tenant
	}
	if credentials == nil {
		credentials = &clientCredentialPolls{checks: make(map[clientPermissionKey]*clientPermissionCheck)}
		if credential.public {
			credentials.sources, credentials.networks = make(map[string]int), make(map[string]int)
		}
		h.credentials[credential] = credentials
	}
	h.total++
	tenant.active++
	credentials.active++
	if credential.public {
		h.publicTotal++
		h.publicIPs[ipBucket]++
		credentials.sources[ipBucket]++
		credentials.networks[networkBucket]++
		tenant.public++
		tenant.publicSources[ipBucket]++
		tenant.publicNetworks[networkBucket]++
	}
	h.mu.Unlock()
	return &clientLongPollLease{hub: h, credential: credential, ipBucket: ipBucket, networkBucket: networkBucket, tenant: tenant, credentials: credentials}, nil
}

// exceededPublicSourceLimit 返回公开长轮询超出的来源上限：同一凭据或同一租户在同一 IP 桶、同一网络桶里的占用，
// 都没有超出时返回空。调用方持有 h.mu。
func (h *clientLongPollHub) exceededPublicSourceLimit(tenant *clientTenantPolls, credentials *clientCredentialPolls, ipBucket, networkBucket string) string {
	limits := h.limits.public
	tenantSource, tenantNetwork, credentialSource, credentialNetwork := 0, 0, 0, 0
	if tenant != nil {
		tenantSource, tenantNetwork = tenant.publicSources[ipBucket], tenant.publicNetworks[networkBucket]
	}
	if credentials != nil {
		credentialSource, credentialNetwork = credentials.sources[ipBucket], credentials.networks[networkBucket]
	}
	switch {
	case reachedLimit(credentialSource, limits.perCredentialIP):
		return "public-credential-ip"
	case reachedLimit(tenantSource, limits.perTenantIP):
		return "public-tenant-ip"
	case reachedLimit(credentialNetwork, limits.perCredentialNetwork):
		return "public-credential-network"
	case reachedLimit(tenantNetwork, limits.perTenantNetwork):
		return "public-tenant-network"
	default:
		return ""
	}
}

// release 归还名额；租户最后一条长轮询离开时停止该租户的变更观察者。
func (l *clientLongPollLease) release() {
	l.once.Do(func() {
		h := l.hub
		h.mu.Lock()
		defer h.mu.Unlock()
		h.total--
		l.tenant.active--
		if l.credential.public {
			h.publicTotal--
			l.tenant.public--
			releaseSourceCount(h.publicIPs, l.ipBucket)
			releaseSourceCount(l.credentials.sources, l.ipBucket)
			releaseSourceCount(l.credentials.networks, l.networkBucket)
			releaseSourceCount(l.tenant.publicSources, l.ipBucket)
			releaseSourceCount(l.tenant.publicNetworks, l.networkBucket)
		}
		if l.tenant.active == 0 {
			if l.tenant.watch != nil {
				l.tenant.watch.cancel()
			}
			delete(h.tenants, l.credential.tenantID)
		}
		l.credentials.active--
		if l.credentials.active == 0 {
			delete(h.credentials, l.credential)
		}
	})
}

// releaseSourceCount 归还一个来源的占用，来源没有长轮询时删除计数，计数表只保留在用的来源。
func releaseSourceCount(counts map[string]int, source string) {
	if counts[source] <= 1 {
		delete(counts, source)
		return
	}
	counts[source]--
}

// watch 返回租户的变更观察者：第一条长轮询进入等待时启动，之后同租户的长轮询共用。
func (l *clientLongPollLease) watch() *clientReleaseWatch {
	h := l.hub
	h.mu.Lock()
	defer h.mu.Unlock()
	if l.tenant.watch == nil {
		tenantID := l.credential.tenantID
		ctx, cancel := context.WithCancel(bizctx.WithValues(context.Background(), bizctx.Values{TenantID: tenantID}))
		l.tenant.watch = &clientReleaseWatch{cancel: cancel, changed: make(chan struct{})}
		go h.runReleaseWatch(ctx, tenantID, l.tenant.watch)
	}
	return l.tenant.watch
}

// recheckPermission 复核订阅授权。相同输入的复核结果在 recheckInterval 内共用：过期后第一个到达的长轮询查库，
// 同时到达的其他长轮询等它的结果；失败结果不复用，下一次复核会重新查库。
func (l *clientLongPollLease) recheckPermission(ctx context.Context, access model.OpenAPIAccess, code string) (model.OpenAPIAccess, error) {
	h := l.hub
	key := clientPermissionKey{credential: l.credential, code: code, registrationID: access.RegistrationId, tokenID: access.TokenId}
	h.mu.Lock()
	check := l.credentials.checks[key]
	owner := check == nil || !check.reusable(time.Now(), h.recheckInterval)
	if owner {
		check = &clientPermissionCheck{done: make(chan struct{})}
		l.credentials.checks[key] = check
	}
	h.mu.Unlock()
	if owner {
		h.runPermissionCheck(ctx, check, access, code)
	}
	select {
	case <-check.done:
		return check.access, check.err
	case <-ctx.Done():
		return access, ctx.Err()
	}
}

// runPermissionCheck 执行一次授权复核。结果由同一凭据的其他长轮询共用，不随发起复核的连接断开而中断，但有自己的时限；
// 查库出错或 panic 时这次复核同样结束（done 一定关闭），等待者拿到失败结果，下一次复核重新查库。
func (h *clientLongPollHub) runPermissionCheck(ctx context.Context, check *clientPermissionCheck, access model.OpenAPIAccess, code string) {
	check.err = errClientPermissionRecheckInterrupted
	defer func() {
		check.checkedAt = time.Now()
		close(check.done)
	}()
	refreshCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), clientPermissionRefreshTimeout)
	defer cancel()
	check.access, check.err = h.refresh(refreshCtx, access, code)
}

var errClientPermissionRecheckInterrupted = errors.New("配置订阅授权复核中断")

type clientPermissionCheck struct {
	done      chan struct{}
	checkedAt time.Time
	access    model.OpenAPIAccess
	err       error
}

// reusable 进行中的复核可以等待；已完成的成功结果在有效期内可以复用。
func (c *clientPermissionCheck) reusable(now time.Time, ttl time.Duration) bool {
	select {
	case <-c.done:
		return c.err == nil && now.Sub(c.checkedAt) < ttl
	default:
		return true
	}
}

// clientReleaseWatch 是一个租户的变更观察者：每个周期查一次该租户各命名空间的最新发布通知 ID，有变化时唤醒全部等待者。
type clientReleaseWatch struct {
	cancel  context.CancelFunc
	mu      sync.Mutex
	latest  map[int64]int64
	changed chan struct{}
}

// current 返回最近一次查询结果和它之后的变化信号；首次查询完成前结果为 nil。
func (w *clientReleaseWatch) current() (map[int64]int64, <-chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.latest, w.changed
}

// publish 保存新的查询结果；首次结果或与上次不同时唤醒等待者。结果整体替换，发布后不再修改。
func (w *clientReleaseWatch) publish(latest map[int64]int64) {
	if latest == nil {
		latest = map[int64]int64{}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.latest != nil && maps.Equal(w.latest, latest) {
		return
	}
	w.latest = latest
	close(w.changed)
	w.changed = make(chan struct{})
}

func (h *clientLongPollHub) runReleaseWatch(ctx context.Context, tenantID string, watch *clientReleaseWatch) {
	ticker := time.NewTicker(h.scanInterval)
	defer ticker.Stop()
	failing := false
	for {
		latest, err := h.scan(ctx, tenantID)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			// 查询失败时保留上次结果，等待中的长轮询仍会按超时返回；连续失败只记一次日志。
			if !failing {
				g.Log().Warningf(ctx, "配置变更观察者查询发布通知失败 tenant=%s error=%s", tenantID, safelog.DiagnosticError(err))
			}
			failing = true
		default:
			failing = false
			watch.publish(latest)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func scanTenantLatestReleaseMessages(ctx context.Context, tenantID string) (map[int64]int64, error) {
	var latest map[int64]int64
	err := tenancy.Service().WithTenantContext(ctx, tenantID, func(ctx context.Context, tx gdb.TX) error {
		var err error
		latest, err = loadTenantLatestReleaseMessageIDs(ctx, tx, tenantID)
		return err
	})
	return latest, err
}

// refreshClientSubscriptionAccess 在独立的租户事务里重新解析凭据的授权和范围。
func refreshClientSubscriptionAccess(ctx context.Context, access model.OpenAPIAccess, code string) (model.OpenAPIAccess, error) {
	var refreshed model.OpenAPIAccess
	err := tenancy.Service().WithTenantContext(ctx, access.TenantId, func(ctx context.Context, tx gdb.TX) error {
		var err error
		refreshed, err = systemopenapi.RefreshManagedOpenAPIAccessTx(ctx, tx, access, code)
		return err
	})
	return refreshed, err
}
