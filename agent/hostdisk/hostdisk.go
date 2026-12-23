// Package hostdisk 列出所在机器要给人看的磁盘分区，Agent 和 Server 共用同一套规则。
// 系统原样返回的分区里有大量重复和虚拟的项（容器里 20 多个、macOS 上同一块盘的多个系统卷），规则见 selectDisks。
package hostdisk

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/shirou/gopsutil/v4/disk"
)

const (
	// MaxDisks 是一台机器最多列出的分区数。一个分区约 100 字节，32 个约 3 KB。
	MaxDisks = 32
	// MaxTextLength 是挂载点和设备名的长度上限（字符），更长的截断。
	MaxTextLength = 255
	// CollectTimeout 是一次采集的最长等待。正常不到 1 毫秒，等到它基本是有盘读不动了。
	CollectTimeout = 5 * time.Second
)

// ErrStuck 表示磁盘读不动：这次等到 CollectTimeout 还没有返回，或者上一次采集到现在还没有返回。
var ErrStuck = errors.New("disk usage did not return in time")

// Disk 是一个磁盘分区，大小是字节数。
type Disk struct {
	MountPoint string `json:"mountPoint"`
	Device     string `json:"device"`
	FSType     string `json:"fsType"`
	Total      int64  `json:"total"`
	Used       int64  `json:"used"`
	// UsedPercent 和 df 的算法一致：已用 ÷（已用 + 普通用户可用）。系统会留一部分空间给 root，所以不等于 Used ÷ Total。
	UsedPercent float64 `json:"usedPercent"`
	// Own 表示程序目录在这个分区上，趋势图的磁盘使用率取它。
	Own bool `json:"own,omitempty"`
}

// Collector 采集程序目录所在机器的磁盘分区。读容量可能一直卡住（例如掉线的网络盘），采集放在单独的协程里等，
// 上一次没返回之前不再启动新的。
type Collector struct {
	directory string
	timeout   time.Duration
	read      func(directory string) ([]Disk, error)
	running   atomic.Bool
}

// NewCollector 返回采集器；directory 是程序写数据的目录，它所在的分区一定会列出来。
func NewCollector(directory string) *Collector {
	return &Collector{directory: directory, timeout: CollectTimeout, read: read}
}

// Collect 返回要显示的分区，按挂载点排序；读不动时返回 ErrStuck。
func (c *Collector) Collect(ctx context.Context) ([]Disk, error) {
	if !c.running.CompareAndSwap(false, true) {
		return nil, ErrStuck
	}
	type result struct {
		disks []Disk
		err   error
	}
	done := make(chan result, 1)
	go func() {
		defer c.running.Store(false)
		disks, err := c.read(c.directory)
		done <- result{disks: disks, err: err}
	}()
	timer := time.NewTimer(c.timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
		return nil, ErrStuck
	case value := <-done:
		return value.disks, value.err
	}
}

func read(directory string) ([]Disk, error) {
	physical, err := disk.Partitions(false)
	if err != nil {
		return nil, fmt.Errorf("list physical partitions: %w", err)
	}
	all, err := disk.Partitions(true)
	if err != nil {
		return nil, fmt.Errorf("list mounted partitions: %w", err)
	}
	if directory, err = filepath.Abs(directory); err != nil {
		return nil, fmt.Errorf("resolve program directory: %w", err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(directory); resolveErr == nil {
		directory = resolved
	}
	local := slices.DeleteFunc(physical, func(item disk.PartitionStat) bool { return !isLocalDrive(item.Mountpoint) })
	return selectDisks(runtime.GOOS, local, all, directory, usage), nil
}

func usage(mountPoint string) (total, used int64, percent float64, ok bool) {
	stat, err := disk.Usage(mountPoint)
	if err != nil || stat.Total == 0 || stat.Total > math.MaxInt64 || stat.Used > stat.Total {
		return 0, 0, 0, false
	}
	return int64(stat.Total), int64(stat.Used), stat.UsedPercent, true
}

type usageFunc func(mountPoint string) (total, used int64, percent float64, ok bool)

// selectDisks 从系统返回的分区里挑出要显示的，并标出程序目录在哪一个上：
//  1. physical 里只留本机磁盘（isLocalDisk）；同一设备挂了多处，只留路径最短的一处；读不到容量或容量为 0 的不要。
//  2. 程序目录所在的分区一定要有，不受上一条限制（容器的根目录是 overlay，靠这条补上）；它的设备已经列出来时不重复列。
//  3. 最多 MaxDisks 个：程序目录所在的分区先占一个，其余按使用率从高到低取。
func selectDisks(goos string, physical, all []disk.PartitionStat, directory string, read usageFunc) []Disk {
	byDevice := make(map[string]disk.PartitionStat, len(physical))
	for _, item := range physical {
		if !isLocalDisk(goos, item) {
			continue
		}
		if known, exists := byDevice[item.Device]; !exists || len(item.Mountpoint) < len(known.Mountpoint) {
			byDevice[item.Device] = item
		}
	}
	own, hasOwn := partitionOf(goos, all, directory)
	if _, listed := byDevice[own.Device]; hasOwn && !listed {
		byDevice[own.Device] = own
	}
	disks := make([]Disk, 0, len(byDevice))
	for _, item := range byDevice {
		total, used, percent, ok := read(item.Mountpoint)
		if !ok || total <= 0 {
			continue
		}
		disks = append(disks, Disk{
			MountPoint: truncate(item.Mountpoint), Device: truncate(item.Device), FSType: truncate(item.Fstype),
			Total: total, Used: used, UsedPercent: math.Round(min(max(percent, 0), 100)*10) / 10,
			Own: hasOwn && item.Device == own.Device,
		})
	}
	if len(disks) > MaxDisks {
		slices.SortFunc(disks, func(a, b Disk) int {
			if a.Own != b.Own {
				if a.Own {
					return -1
				}
				return 1
			}
			return cmp.Or(cmp.Compare(b.UsedPercent, a.UsedPercent), cmp.Compare(a.MountPoint, b.MountPoint))
		})
		disks = disks[:MaxDisks]
	}
	slices.SortFunc(disks, func(a, b Disk) int { return cmp.Compare(a.MountPoint, b.MountPoint) })
	return disks
}

// isLocalDisk 判断是不是本机磁盘：不要网络盘（掉线时读容量会一直卡住）、只读镜像、虚拟文件系统和 macOS 的系统卷。
func isLocalDisk(goos string, item disk.PartitionStat) bool {
	switch item.Fstype {
	case "squashfs", "erofs", "iso9660", "udf":
		return false
	}
	switch goos {
	case "linux":
		return strings.HasPrefix(item.Device, "/dev/") || item.Fstype == "zfs"
	case "darwin":
		return strings.HasPrefix(item.Device, "/dev/") && !strings.HasPrefix(item.Mountpoint, "/System/Volumes/")
	default:
		return true
	}
}

// partitionOf 返回目录所在的分区：挂载点是它的上级目录里路径最长的一个；同一处挂了几层时取最后挂上的。
func partitionOf(goos string, partitions []disk.PartitionStat, directory string) (disk.PartitionStat, bool) {
	var own disk.PartitionStat
	found := false
	for _, item := range partitions {
		if isUnder(goos, directory, item.Mountpoint) && (!found || len(item.Mountpoint) >= len(own.Mountpoint)) {
			own, found = item, true
		}
	}
	return own, found
}

func isUnder(goos, directory, mountPoint string) bool {
	separator := "/"
	if goos == "windows" {
		separator = `\`
		directory, mountPoint = strings.ToLower(directory), strings.ToLower(mountPoint)
	}
	if mountPoint == "" {
		return false
	}
	return directory == mountPoint || strings.HasPrefix(directory, strings.TrimSuffix(mountPoint, separator)+separator)
}

func truncate(value string) string {
	if utf8.RuneCountInString(value) <= MaxTextLength {
		return value
	}
	return string([]rune(value)[:MaxTextLength])
}
