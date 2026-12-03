package antivirus

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	// z 前缀的命令以 NUL 结尾，clamd 的回复也以 NUL 结尾。
	commandInstream = "zINSTREAM\x00"
	commandPing     = "zPING\x00"

	replyPong         = "PONG"
	replyClean        = "stream: OK"
	replyStreamPrefix = "stream: "
	replyFoundSuffix  = " FOUND"

	// chunkHeaderBytes 是 INSTREAM 每块前的长度字段：4 字节无符号整数，网络字节序（大端）。
	chunkHeaderBytes = 4
	// chunkBytes 是每块的数据量；clamd 只要求单块不超过 StreamMaxLength。
	chunkBytes = 64 << 10
	// maxReplyBytes 限制读取的回复长度，异常的对端不会让服务端读入无限数据。
	maxReplyBytes = 4096
	// replyPreviewBytes 是写进错误信息的回复长度。
	replyPreviewBytes = 200
)

var (
	// ErrUnavailable 表示没有得到扫描结论：连不上 clamd、超时、clamd 报错（包括 INSTREAM size limit exceeded）或回复无法识别。
	ErrUnavailable = errors.New("clamd 扫描不可用")
	// ErrTooLarge 表示文件超过配置的扫描大小上限，没有交给 clamd 扫描。
	ErrTooLarge = errors.New("文件超过病毒扫描大小上限")
)

// Verdict 是一次扫描的结论。
type Verdict struct {
	Infected bool
	// Signature 是 clamd 报告的病毒签名名称，只在 Infected 时有值。
	Signature string
}

// Scanner 扫描一个文件。size 是调用方已知的文件大小，超过上限时不发送就返回 ErrTooLarge。
type Scanner interface {
	Scan(ctx context.Context, reader io.Reader, size int64) (Verdict, error)
}

// Clamd 是 clamd 客户端；每次扫描或 PING 使用一个新连接。
type Clamd struct {
	network  string
	target   string
	timeout  time.Duration
	maxBytes int64
}

// NewClamd 按配置创建客户端，不会连接 clamd。
func NewClamd(config Config) (*Clamd, error) {
	network, target, err := parseAddress(config.Address)
	if err != nil {
		return nil, err
	}
	if config.Timeout <= 0 || config.MaxBytes <= 0 {
		return nil, errors.New("clamd 客户端的超时和扫描大小上限必须大于 0")
	}
	return &Clamd{network: network, target: target, timeout: config.Timeout, maxBytes: config.MaxBytes}, nil
}

// Ping 发送 zPING，clamd 正常时回复 PONG。
func (c *Clamd) Ping(ctx context.Context) error {
	conn, release, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer release()
	if _, err := io.WriteString(conn, commandPing); err != nil {
		return unavailable("发送 PING 失败", err)
	}
	reply, err := readReply(conn)
	if err != nil {
		return unavailable("读取 PING 回复失败", err)
	}
	if reply != replyPong {
		return fmt.Errorf("%w: PING 回复 %q", ErrUnavailable, preview(reply))
	}
	return nil
}

// Scan 用 zINSTREAM 把文件分块发给 clamd，返回扫描结论。只有回复 stream: OK 算干净，
// stream: <签名> FOUND 算感染，其他回复都按扫描失败处理。
func (c *Clamd) Scan(ctx context.Context, reader io.Reader, size int64) (Verdict, error) {
	if size > c.maxBytes {
		return Verdict{}, ErrTooLarge
	}
	conn, release, err := c.connect(ctx)
	if err != nil {
		return Verdict{}, err
	}
	defer release()
	if _, err := io.WriteString(conn, commandInstream); err != nil {
		return Verdict{}, unavailable("发送 INSTREAM 失败", err)
	}
	if err := c.streamChunks(conn, reader); err != nil {
		return Verdict{}, err
	}
	reply, err := readReply(conn)
	if err != nil {
		return Verdict{}, unavailable("读取扫描结果失败", err)
	}
	return parseScanReply(reply)
}

// connect 连接 clamd，并给整个会话设置截止时间：取配置超时与 ctx 截止时间中较早的一个；ctx 取消时立即中断读写。
func (c *Clamd) connect(ctx context.Context) (net.Conn, func(), error) {
	deadline := time.Now().Add(c.timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.DialContext(ctx, c.network, c.target)
	if err != nil {
		return nil, nil, unavailable("连接 clamd 失败", err)
	}
	if err := conn.SetDeadline(deadline); err != nil {
		_ = conn.Close()
		return nil, nil, unavailable("设置 clamd 连接截止时间失败", err)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
	release := func() {
		stop()
		_ = conn.Close()
	}
	return conn, release, nil
}

// streamChunks 按 INSTREAM 格式发送文件：每块前加 4 字节大端长度，最后发一个 0 长度块表示结束。
// 实际读到的内容超过扫描上限时停止发送并返回 ErrTooLarge。
func (c *Clamd) streamChunks(conn net.Conn, reader io.Reader) error {
	buffer := make([]byte, chunkHeaderBytes+chunkBytes)
	limited := io.LimitReader(reader, c.maxBytes+1)
	var sent int64
	for {
		n, readErr := io.ReadFull(limited, buffer[chunkHeaderBytes:])
		if n > 0 {
			sent += int64(n)
			if sent > c.maxBytes {
				return ErrTooLarge
			}
			binary.BigEndian.PutUint32(buffer[:chunkHeaderBytes], uint32(n))
			if _, err := conn.Write(buffer[:chunkHeaderBytes+n]); err != nil {
				return writeFailure(conn, err)
			}
		}
		if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
			break
		}
		if readErr != nil {
			return fmt.Errorf("读取待扫描文件失败: %w", readErr)
		}
	}
	if _, err := conn.Write(make([]byte, chunkHeaderBytes)); err != nil {
		return writeFailure(conn, err)
	}
	return nil
}

// writeFailure 在发送失败时尽量读出 clamd 的回复：数据超过 StreamMaxLength 时，clamd 先回复错误再断开连接。
func writeFailure(conn net.Conn, cause error) error {
	if reply, err := readReply(conn); err == nil && reply != "" {
		return fmt.Errorf("%w: 发送文件时 clamd 回复 %q", ErrUnavailable, preview(reply))
	}
	return unavailable("发送文件失败", cause)
}

// readReply 读取一条以 NUL 结尾的回复，最多 maxReplyBytes 字节；连接在 NUL 之前关闭时返回已读到的内容。
func readReply(conn net.Conn) (string, error) {
	raw, err := bufio.NewReader(io.LimitReader(conn, maxReplyBytes)).ReadString(0)
	if err != nil && !(errors.Is(err, io.EOF) && raw != "") {
		return "", err
	}
	return strings.TrimSpace(strings.TrimSuffix(raw, "\x00")), nil
}

func parseScanReply(reply string) (Verdict, error) {
	if reply == replyClean {
		return Verdict{}, nil
	}
	if body, ok := strings.CutPrefix(reply, replyStreamPrefix); ok {
		if signature, found := strings.CutSuffix(body, replyFoundSuffix); found {
			if signature = strings.TrimSpace(signature); signature != "" {
				return Verdict{Infected: true, Signature: signature}, nil
			}
		}
	}
	return Verdict{}, fmt.Errorf("%w: clamd 回复 %q", ErrUnavailable, preview(reply))
}

func unavailable(action string, cause error) error {
	return fmt.Errorf("%w: %s: %w", ErrUnavailable, action, cause)
}

func preview(reply string) string {
	if len(reply) > replyPreviewBytes {
		return reply[:replyPreviewBytes]
	}
	return reply
}
