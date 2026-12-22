// Package diagnostics 按需采集 Go 性能剖析（pprof）：Server 各实例和 Agent 都能采，一次可以选多种剖析，
// 结果打成一个 zip（每种一个 <类型>.pb.gz）。记录和结果文件存在 PostgreSQL（diagnostic_capture、
// diagnostic_capture_chunk），所有 Server 节点共用，保留 7 天后清理。
//
// 采集请求经 Redis 交给目标：Server 实例每 2 秒查一次发给自己的请求；Agent 网关把发给已连接 Agent 的请求
// 作为控制命令下发，Agent 采完后经诊断通道分片传回，收到分片的网关节点写进数据库。在哪个节点发起、Agent 连在
// 哪个节点、在哪个节点下载都一样。
package diagnostics

import (
	"time"

	"vogo/internal/library/i18n"
)

// ProfileType 是剖析类型。
type ProfileType string

const (
	ProfileCPU       ProfileType = "cpu"
	ProfileHeap      ProfileType = "heap"
	ProfileGoroutine ProfileType = "goroutine"
	ProfileMutex     ProfileType = "mutex"
	ProfileBlock     ProfileType = "block"
)

// ProfileTypes 是支持的剖析类型，按页面上的顺序排列。
var ProfileTypes = []ProfileType{ProfileCPU, ProfileHeap, ProfileGoroutine, ProfileMutex, ProfileBlock}

// Valid 判断是不是支持的剖析类型。
func (t ProfileType) Valid() bool {
	for _, known := range ProfileTypes {
		if t == known {
			return true
		}
	}
	return false
}

// Timed 判断这种剖析是否要采一段时间：CPU、锁竞争、阻塞按时长采集，堆内存和协程取当前快照。
func (t ProfileType) Timed() bool {
	return t == ProfileCPU || t == ProfileMutex || t == ProfileBlock
}

// EntryName 是这种剖析在 zip 里的文件名。
func (t ProfileType) EntryName() string {
	return string(t) + ".pb.gz"
}

// NormalizeTypes 去重并按 ProfileTypes 的顺序排列；有不支持的类型或一个都没有时返回 false。
func NormalizeTypes(types []ProfileType) ([]ProfileType, bool) {
	selected := make(map[ProfileType]bool, len(types))
	for _, profileType := range types {
		if !profileType.Valid() {
			return nil, false
		}
		selected[profileType] = true
	}
	result := make([]ProfileType, 0, len(selected))
	for _, profileType := range ProfileTypes {
		if selected[profileType] {
			result = append(result, profileType)
		}
	}
	return result, len(result) > 0
}

// AnyTimed 判断一组剖析里有没有要采一段时间的。
func AnyTimed(types []ProfileType) bool {
	for _, profileType := range types {
		if profileType.Timed() {
			return true
		}
	}
	return false
}

// TargetType 是采集对象。
type TargetType string

const (
	// TargetServer 是 Server 的一个实例，按雪花节点编号区分；只有平台能采。
	TargetServer TargetType = "server"
	// TargetAgent 是本租户的一台 Agent，按 Agent 记录编号区分。
	TargetAgent TargetType = "agent"
)

// Status 是一次采集的状态。
type Status string

const (
	StatusPending    Status = "pending"
	StatusCollecting Status = "collecting"
	StatusDone       Status = "done"
	StatusFailed     Status = "failed"
	// StatusExpired 不写进说明：等待或采集中的记录过了期限，列表里按超时显示。
	StatusExpired Status = "expired"
)

const (
	// MinSeconds、MaxSeconds、DefaultSeconds 是按时长采集的剖析的时长范围：默认与 go tool pprof 的 30 秒一致。
	MinSeconds     = 5
	MaxSeconds     = 120
	DefaultSeconds = 30
	// MaxFileBytes 是一次采集打包后的 zip 上限；正常的剖析文件远小于这个数，超过时采集端直接报失败。
	MaxFileBytes int64 = 32 << 20
	// ChunkBytes 是 Agent 回传时每片的大小：诊断通道单条消息上限 512 KB，base64 后约 342 KB，留出余量。
	ChunkBytes = 256 << 10
	// Retention 是文件和说明的保留时间。
	Retention = 7 * 24 * time.Hour
	// PickupTimeout 是等待目标领取请求的时间，UploadTimeout 是采完后写文件或回传的余量；
	// 两者加上采集时长就是这次采集的期限，过了期限还没完成的按超时显示，迟到的分片不再接收。
	PickupTimeout = 2 * time.Minute
	UploadTimeout = 2 * time.Minute
	// MaxInFlightPerTenant 是一个租户同时进行（等待或采集中）的采集数。
	MaxInFlightPerTenant = 5
	// MaxListed 是采集列表最多返回的条数（最近的在前）。记录只保留 Retention（7 天），人工发起的采集一周远到不了这个数；
	// 有人用脚本反复发起时，列表不随之无限变长（列表不分页，一次全部返回）。统计进行中的采集也读这份列表：进行中的
	// 采集都是期限内（等待领取、采集时长和回传余量之和，最长约 6 分钟）发起的，只有这几分钟里发起超过 MaxListed 次
	// 才会漏数。
	MaxListed = 1000
	// MutexProfileFraction、BlockProfileRate 是采集窗口里临时打开的锁竞争、阻塞采样率：锁竞争每 5 次记 1 次，
	// 阻塞平均每 10 微秒记 1 次；窗口结束后关闭，平时不采。
	MutexProfileFraction = 5
	BlockProfileRate     = 10000
)

// Record 是一次采集的记录（表 diagnostic_capture）；结果文件另存在分片表。
type Record struct {
	ID           string        `json:"id"`
	TenantID     string        `json:"tenantId"`
	TargetType   TargetType    `json:"targetType"`
	TargetID     string        `json:"targetId"`
	TargetName   string        `json:"targetName"`
	ProfileTypes []ProfileType `json:"profileTypes"`
	// Seconds 是 CPU、锁竞争、阻塞共用的采集时长；只选堆内存、协程时为 0。
	Seconds int    `json:"seconds"`
	Status  Status `json:"status"`
	// ErrorKey、ErrorParams 是按编码记的失败原因，读出时按查看人的语言翻译；ErrorText 是 Agent 报回的原文。
	ErrorKey    string      `json:"errorKey,omitempty"`
	ErrorParams i18n.Params `json:"errorParams,omitempty"`
	ErrorText   string      `json:"errorText,omitempty"`
	Size        int64       `json:"size"`
	SHA256      string      `json:"sha256,omitempty"`
	// Received、NextSeq 是 Agent 回传进度：已收到的字节数和下一片的序号。
	Received      int64      `json:"received,omitempty"`
	NextSeq       int        `json:"nextSeq,omitempty"`
	CreatedBy     int64      `json:"createdBy"`
	CreatedByName string     `json:"createdByName"`
	CreatedAt     time.Time  `json:"createdAt"`
	StartedAt     *time.Time `json:"startedAt,omitempty"`
	FinishedAt    *time.Time `json:"finishedAt,omitempty"`
	Deadline      time.Time  `json:"deadline"`
}

// DisplayStatus 是列表里显示的状态：等待或采集中的记录过了期限按超时显示。
func (r Record) DisplayStatus(now time.Time) Status {
	if (r.Status == StatusPending || r.Status == StatusCollecting) && now.After(r.Deadline) {
		return StatusExpired
	}
	return r.Status
}

// InFlight 判断记录是否仍在进行（等待或采集中，且没过期限）。
func (r Record) InFlight(now time.Time) bool {
	status := r.DisplayStatus(now)
	return status == StatusPending || status == StatusCollecting
}

// HasType 判断这次采集是否包含某种剖析。
func (r Record) HasType(profileType ProfileType) bool {
	for _, selected := range r.ProfileTypes {
		if selected == profileType {
			return true
		}
	}
	return false
}

// DeadlineFor 返回一次采集的期限：等待领取的时间、采集时长和回传余量之和。几种按时长采集的剖析共用同一个窗口，
// 时长只算一次。
func DeadlineFor(createdAt time.Time, types []ProfileType, seconds int) time.Time {
	deadline := createdAt.Add(PickupTimeout + UploadTimeout)
	if AnyTimed(types) {
		deadline = deadline.Add(time.Duration(seconds) * time.Second)
	}
	return deadline
}
