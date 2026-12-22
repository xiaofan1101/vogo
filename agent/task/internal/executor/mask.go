package executor

import (
	"bytes"
	"io"
	"sort"
	"strings"
	"sync"
)

// secretMask 是输出里替换加密参数值用的文字。
const secretMask = "******"

// masker 把输出里原样出现的加密参数值替换成 ******。脚本自己拼接、编码后再打印的值认不出来。
type masker struct {
	secrets [][]byte
	longest int
}

// newMasker 收集这次执行的加密参数值；空值不遮（空串会匹配到每个位置）。长的值先匹配，免得只遮掉一部分。
func newMasker(values []string) masker {
	unique := make(map[string]struct{}, len(values))
	for _, value := range values {
		if value != "" {
			unique[value] = struct{}{}
		}
	}
	result := masker{secrets: make([][]byte, 0, len(unique))}
	for value := range unique {
		result.secrets = append(result.secrets, []byte(value))
		result.longest = max(result.longest, len(value))
	}
	sort.Slice(result.secrets, func(i, j int) bool { return len(result.secrets[i]) > len(result.secrets[j]) })
	return result
}

// String 遮掉一整段文字里的加密参数值，用于错误信息和 HTTP 响应。
func (m masker) String(text string) string {
	if len(m.secrets) == 0 || text == "" {
		return text
	}
	for _, secret := range m.secrets {
		text = strings.ReplaceAll(text, string(secret), secretMask)
	}
	return text
}

// Writer 返回一个边写边遮的输出流：一个值被拆在两次写入之间也能遮住，可能是某个值开头的末尾几个字节先留着，
// 等下一次写入或 Close 再决定。Close 之后的写入丢弃，免得超时后仍在运行的 Go 脚本继续往日志里写。
func (m masker) Writer(next io.Writer) *maskedWriter {
	return &maskedWriter{masker: m, next: next}
}

type maskedWriter struct {
	mu      sync.Mutex
	masker  masker
	next    io.Writer
	pending []byte
	closed  bool
}

func (w *maskedWriter) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return len(data), nil
	}
	if len(w.masker.secrets) == 0 {
		_, err := w.next.Write(data)
		return len(data), err
	}
	buffer := append(w.pending, data...)
	var output bytes.Buffer
	index := 0
	for index < len(buffer) {
		if secret := w.masker.matchAt(buffer[index:]); secret > 0 {
			output.WriteString(secretMask)
			index += secret
			continue
		}
		if w.masker.prefixAt(buffer[index:]) {
			break
		}
		output.WriteByte(buffer[index])
		index++
	}
	w.pending = append([]byte(nil), buffer[index:]...)
	if output.Len() > 0 {
		if _, err := w.next.Write(output.Bytes()); err != nil {
			return len(data), err
		}
	}
	return len(data), nil
}

// Close 写出留着的末尾字节（它们没能凑成完整的值），之后的写入都丢弃。
func (w *maskedWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	if len(w.pending) == 0 {
		return nil
	}
	_, err := w.next.Write(w.pending)
	w.pending = nil
	return err
}

// matchAt 返回从 data 开头完整出现的加密参数值的长度，没有返回 0。
func (m masker) matchAt(data []byte) int {
	for _, secret := range m.secrets {
		if bytes.HasPrefix(data, secret) {
			return len(secret)
		}
	}
	return 0
}

// prefixAt 判断 data（已经到这次写入的末尾）是不是某个加密参数值的开头，是的话要等后面的字节。
func (m masker) prefixAt(data []byte) bool {
	if len(data) >= m.longest {
		return false
	}
	for _, secret := range m.secrets {
		if len(data) < len(secret) && bytes.HasPrefix(secret, data) {
			return true
		}
	}
	return false
}
