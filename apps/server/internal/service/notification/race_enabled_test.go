//go:build race

package notification

// raceEnabled 竞态检测下 sync.Pool 会主动丢弃对象，正则匹配状态反复新建，按分配量断言的测试不可靠。
const raceEnabled = true
