package hostdisk

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/disk"
)

func partition(device, mountPoint, fsType string) disk.PartitionStat {
	return disk.PartitionStat{Device: device, Mountpoint: mountPoint, Fstype: fsType}
}

// macPartitions 是 2026-12-23 在 macOS 上实测的原样结果。
var macPartitions = []disk.PartitionStat{
	partition("/dev/disk3s1s1", "/", "apfs"),
	partition("devfs", "/dev", "devfs"),
	partition("/dev/disk3s6", "/System/Volumes/VM", "apfs"),
	partition("/dev/disk3s2", "/System/Volumes/Preboot", "apfs"),
	partition("/dev/disk3s4", "/System/Volumes/Update", "apfs"),
	partition("/dev/disk1s2", "/System/Volumes/xarts", "apfs"),
	partition("/dev/disk1s1", "/System/Volumes/iSCPreboot", "apfs"),
	partition("/dev/disk1s3", "/System/Volumes/Hardware", "apfs"),
	partition("/dev/disk3s5", "/System/Volumes/Data", "apfs"),
	partition("map auto_home", "/System/Volumes/Data/home", "autofs"),
}

// containerPhysical、containerAll 是同一天在 Linux 容器里实测的物理分区和全部挂载（节选）。
var (
	containerPhysical = []disk.PartitionStat{
		partition("/dev/vda1", "/data", "ext4"),
		partition("/run/host_mark/private", "/spike", "fakeowner"),
	}
	containerAll = []disk.PartitionStat{
		partition("none", "/", "overlay"),
		partition("none", "/proc", "proc"),
		partition("none", "/dev", "tmpfs"),
		partition("/dev/vda1", "/data", "ext4"),
		partition("/run/host_mark/private", "/spike", "fakeowner"),
		partition("/data", "/etc/hostname", "ext4"),
		partition("/etc/hostname", "/etc/hosts", "ext4"),
	}
)

// fixedUsage 让每个分区都是 100 字节用了 40；empty 里的容量为 0。
func fixedUsage(empty ...string) usageFunc {
	return func(mountPoint string) (int64, int64, float64, bool) {
		if slices.Contains(empty, mountPoint) {
			return 0, 0, 0, false
		}
		return 100, 40, 40, true
	}
}

func mountPoints(disks []Disk) string {
	points := make([]string, 0, len(disks))
	for _, item := range disks {
		points = append(points, item.MountPoint)
	}
	return strings.Join(points, " ")
}

func TestSelectDisksKeepsOnlyDisksWorthShowing(t *testing.T) {
	linux := func(items ...disk.PartitionStat) []disk.PartitionStat { return items }
	root := partition("/dev/sda1", "/", "ext4")
	cases := []struct {
		name          string
		goos          string
		physical, all []disk.PartitionStat
		directory     string
		empty         []string
		want          string
	}{
		{"macOS 的系统卷和虚拟文件系统都去掉", "darwin", macPartitions, macPartitions, "/Users/dev/agent", nil, "/"},
		{"macOS 的外接盘要显示", "darwin", append(slices.Clone(macPartitions), partition("/dev/disk4s1", "/Volumes/USB", "exfat")), macPartitions, "/", nil, "/ /Volumes/USB"},
		{"容器里程序在根目录时补上 overlay", "linux", containerPhysical, containerAll, "/app/data", nil, "/ /data"},
		{"容器里程序在数据卷上时只有数据卷", "linux", containerPhysical, containerAll, "/data/agent", nil, "/data"},
		{"同一设备挂多处只留路径最短的", "linux", linux(partition("/dev/sdb1", "/var/lib/docker/volumes", "ext4"), partition("/dev/sdb1", "/srv", "ext4"), root), linux(root), "/opt", nil, "/ /srv"},
		{"程序目录所在分区的设备已列出时不重复", "linux", linux(root, partition("/dev/sda1", "/opt/agent", "ext4")), linux(root, partition("/dev/sda1", "/opt/agent", "ext4")), "/opt/agent/data", nil, "/"},
		{"网络盘和只读镜像不要", "linux", linux(root, partition("nas:/share", "/mnt/nas", "nfs4"), partition("/dev/loop0", "/snap/core", "squashfs")), linux(root), "/opt", nil, "/"},
		{"程序目录就在网络盘上时要显示", "linux", linux(root), linux(root, partition("nas:/share", "/mnt/nas", "nfs4")), "/mnt/nas/agent", nil, "/ /mnt/nas"},
		{"zfs 数据集不以 /dev/ 开头也要显示", "linux", linux(partition("tank/data", "/tank", "zfs"), root), linux(root), "/opt", nil, "/ /tank"},
		{"读不到容量的不要", "linux", linux(root, partition("/dev/sdc1", "/broken", "ext4")), linux(root), "/opt", []string{"/broken"}, "/"},
		{"名字相近的目录不算在挂载点下", "linux", linux(root), linux(root, partition("none", "/data", "tmpfs")), "/data2/agent", nil, "/"},
		{"Windows 盘符不分大小写", "windows", linux(partition("C:", "C:", "NTFS"), partition("D:", "D:", "NTFS")), linux(partition("C:", "C:", "NTFS"), partition("D:", "D:", "NTFS")), `c:\ProgramData\vogo`, nil, "C: D:"},
		{"一个分区都没有", "linux", nil, nil, "/opt", nil, ""},
	}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			disks := selectDisks(item.goos, item.physical, item.all, item.directory, fixedUsage(item.empty...))

			if got := mountPoints(disks); got != item.want {
				t.Fatalf("mount points = %q, want %q", got, item.want)
			}
		})
	}
}

// 趋势图的磁盘使用率取程序目录所在的分区；它的设备以别的挂载点列出时，标在列出来的那一行上。
func TestSelectDisksMarksTheProgramPartition(t *testing.T) {
	root, data := partition("/dev/sda1", "/", "ext4"), partition("/dev/sdb1", "/data", "ext4")
	bind := partition("/dev/sdb1", "/data/agent/volume", "ext4")
	cases := []struct {
		directory string
		all       []disk.PartitionStat
		want      string
	}{
		{"/opt/agent", []disk.PartitionStat{root, data}, "/"},
		{"/data/agent", []disk.PartitionStat{root, data}, "/data"},
		{"/data/agent/volume/x", []disk.PartitionStat{root, data, bind}, "/data"},
		{"/app", []disk.PartitionStat{partition("none", "/", "overlay"), data}, "/"},
	}
	for _, item := range cases {
		physical := slices.DeleteFunc(slices.Clone(item.all), func(p disk.PartitionStat) bool { return p.Fstype == "overlay" })
		own := slices.DeleteFunc(selectDisks("linux", physical, item.all, item.directory, fixedUsage()), func(d Disk) bool { return !d.Own })
		if got := mountPoints(own); got != item.want {
			t.Errorf("%s is on %q, want %q", item.directory, got, item.want)
		}
	}
}

func TestSelectDisksKeepsTheFullestWhenThereAreTooMany(t *testing.T) {
	root := partition("/dev/sda1", "/", "ext4")
	physical := []disk.PartitionStat{root}
	for index := range MaxDisks + 8 {
		physical = append(physical, partition(fmt.Sprintf("/dev/sd%d", index), fmt.Sprintf("/disk%02d", index), "ext4"))
	}
	// 根目录用得最少，其余编号越大用得越多。
	read := func(mountPoint string) (int64, int64, float64, bool) {
		var index int
		if _, err := fmt.Sscanf(mountPoint, "/disk%d", &index); err != nil {
			return 1000, 1, 0.1, true
		}
		return 1000, int64(index), float64(index), true
	}

	disks := selectDisks("linux", physical, physical, "/opt", read)

	if len(disks) != MaxDisks {
		t.Fatalf("disks = %d, want %d", len(disks), MaxDisks)
	}
	if disks[0].MountPoint != "/" || disks[1].MountPoint != "/disk09" || disks[len(disks)-1].MountPoint != "/disk39" {
		t.Fatalf("kept %s", mountPoints(disks))
	}
}

func TestSelectDisksTruncatesLongMountPoints(t *testing.T) {
	long := "/" + strings.Repeat("长", MaxTextLength+10)
	item := partition("/dev/sda1", long, "ext4")

	disks := selectDisks("linux", []disk.PartitionStat{item}, []disk.PartitionStat{item}, "/opt", fixedUsage())

	if len(disks) != 1 || len([]rune(disks[0].MountPoint)) != MaxTextLength {
		t.Fatalf("disks = %+v", disks)
	}
}

func TestCollectListsTheProgramDirectoryPartition(t *testing.T) {
	disks, err := NewCollector(t.TempDir()).Collect(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(disks) == 0 {
		t.Fatal("the partition holding the program directory is missing")
	}
	for _, item := range disks {
		if item.Total <= 0 || item.Used < 0 || item.Used > item.Total || item.UsedPercent < 0 || item.UsedPercent > 100 {
			t.Fatalf("invalid usage: %+v", item)
		}
	}
}

func TestCollectGivesUpOnAStuckDiskWithoutPilingUp(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	collector := NewCollector("/")
	collector.timeout = 20 * time.Millisecond
	collector.read = func(string) ([]Disk, error) {
		started <- struct{}{}
		<-release
		return []Disk{{MountPoint: "/", Total: 1}}, nil
	}

	for range 3 {
		if _, err := collector.Collect(t.Context()); !errors.Is(err, ErrStuck) {
			t.Fatalf("error = %v, want ErrStuck", err)
		}
	}
	if len(started) != 1 {
		t.Fatalf("reads started = %d, want 1", len(started))
	}

	close(release)
	collector.timeout = time.Second
	deadline := time.Now().Add(5 * time.Second)
	for {
		disks, err := collector.Collect(t.Context())
		if err == nil && len(disks) == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("collection did not recover: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCollectStopsWhenTheCallerIsCancelled(t *testing.T) {
	collector := NewCollector("/")
	release := make(chan struct{})
	defer close(release)
	collector.read = func(string) ([]Disk, error) { <-release; return nil, nil }
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := collector.Collect(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
