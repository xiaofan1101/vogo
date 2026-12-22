package antivirus

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

const testMaxBytes = 1 << 20

// receivedStream 是假 clamd 按 INSTREAM 协议收到的内容。
type receivedStream struct {
	command    string
	headers    [][chunkHeaderBytes]byte
	data       []byte
	terminated bool
}

// startFakeClamd 在 network/address 上监听，每个连接交给 serve 处理，返回 Clamd 配置用的地址。
func startFakeClamd(t *testing.T, network, address string, serve func(conn net.Conn)) string {
	t.Helper()
	listener, err := net.Listen(network, address)
	if err != nil {
		t.Fatalf("listen fake clamd: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				serve(conn)
			}()
		}
	}()
	if network == "unix" {
		return unixAddressPrefix + address
	}
	return listener.Addr().String()
}

// replyAfterStream 收完整个 INSTREAM 后把收到的内容交给 received，再回复 reply。
func replyAfterStream(reply string, received chan<- receivedStream) func(net.Conn) {
	return func(conn net.Conn) {
		reader := bufio.NewReader(conn)
		stream, err := readInstream(reader)
		if err != nil {
			return
		}
		received <- stream
		_, _ = io.WriteString(conn, reply+"\x00")
	}
}

func readInstream(reader *bufio.Reader) (receivedStream, error) {
	command, err := reader.ReadString(0)
	if err != nil {
		return receivedStream{}, err
	}
	stream := receivedStream{command: command}
	for {
		var header [chunkHeaderBytes]byte
		if _, err := io.ReadFull(reader, header[:]); err != nil {
			return stream, err
		}
		length := binary.BigEndian.Uint32(header[:])
		if length == 0 {
			stream.terminated = true
			return stream, nil
		}
		stream.headers = append(stream.headers, header)
		chunk := make([]byte, length)
		if _, err := io.ReadFull(reader, chunk); err != nil {
			return stream, err
		}
		stream.data = append(stream.data, chunk...)
	}
}

func newTestClamd(t *testing.T, address string, timeout time.Duration) *Clamd {
	t.Helper()
	client, err := NewClamd(Config{Enabled: true, Address: address, Timeout: timeout, MaxBytes: testMaxBytes})
	if err != nil {
		t.Fatalf("new clamd client: %v", err)
	}
	return client
}

// closedTCPAddress 返回一个刚释放、没有进程监听的本机端口。
func closedTCPAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	_ = listener.Close()
	return address
}

func TestClamdScanReportsCleanFile(t *testing.T) {
	received := make(chan receivedStream, 1)
	address := startFakeClamd(t, "tcp", "127.0.0.1:0", replyAfterStream("stream: OK", received))
	content := []byte("hello clean file")

	verdict, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), bytes.NewReader(content), int64(len(content)))

	if err != nil || verdict.Infected || verdict.Signature != "" {
		t.Fatalf("clean reply must mean a clean file, got %+v err=%v", verdict, err)
	}
	if stream := <-received; !bytes.Equal(stream.data, content) {
		t.Fatalf("clamd must receive the whole file, got %q", stream.data)
	}
}

func TestClamdScanReportsInfectedFileWithSignature(t *testing.T) {
	received := make(chan receivedStream, 1)
	address := startFakeClamd(t, "tcp", "127.0.0.1:0", replyAfterStream("stream: Win.Test.EICAR_HDB-1 FOUND", received))

	verdict, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), strings.NewReader("pretend malware"), 15)

	if err != nil || !verdict.Infected || verdict.Signature != "Win.Test.EICAR_HDB-1" {
		t.Fatalf("FOUND reply must report the signature, got %+v err=%v", verdict, err)
	}
}

// INSTREAM 协议：命令 zINSTREAM\0，每块前 4 字节大端长度，最后一个 0 长度块结束。
func TestClamdScanSendsChunksWithBigEndianLengthsAndTerminator(t *testing.T) {
	received := make(chan receivedStream, 1)
	address := startFakeClamd(t, "tcp", "127.0.0.1:0", replyAfterStream("stream: OK", received))
	content := bytes.Repeat([]byte("0123456789abcdef"), (2*chunkBytes+123)/16+1)[:2*chunkBytes+123]

	if _, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), bytes.NewReader(content), int64(len(content))); err != nil {
		t.Fatalf("scan: %v", err)
	}

	stream := <-received
	if stream.command != commandInstream {
		t.Fatalf("command must be zINSTREAM terminated by NUL, got %q", stream.command)
	}
	wantHeaders := [][chunkHeaderBytes]byte{{0x00, 0x01, 0x00, 0x00}, {0x00, 0x01, 0x00, 0x00}, {0x00, 0x00, 0x00, 0x7b}}
	if len(stream.headers) != len(wantHeaders) {
		t.Fatalf("want %d chunks, got %d", len(wantHeaders), len(stream.headers))
	}
	for i, header := range stream.headers {
		if header != wantHeaders[i] {
			t.Fatalf("chunk %d length must be 4-byte big-endian, got % x want % x", i, header, wantHeaders[i])
		}
	}
	if !stream.terminated {
		t.Fatal("stream must end with a zero-length chunk")
	}
	if !bytes.Equal(stream.data, content) {
		t.Fatal("chunks must carry the file content in order")
	}
}

func TestClamdScanEmptyFileSendsOnlyTerminator(t *testing.T) {
	received := make(chan receivedStream, 1)
	address := startFakeClamd(t, "tcp", "127.0.0.1:0", replyAfterStream("stream: OK", received))

	if _, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), bytes.NewReader(nil), 0); err != nil {
		t.Fatalf("scan empty file: %v", err)
	}

	if stream := <-received; len(stream.headers) != 0 || !stream.terminated {
		t.Fatalf("empty file must send only the terminator, got %+v", stream)
	}
}

func TestClamdScanTimesOutWhenClamdDoesNotReply(t *testing.T) {
	address := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) {
		// 收下全部数据但从不回复，直到客户端断开。
		_, _ = io.Copy(io.Discard, conn)
	})
	started := time.Now()

	_, err := newTestClamd(t, address, 200*time.Millisecond).Scan(context.Background(), strings.NewReader("slow"), 4)

	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a silent clamd must time out as unavailable, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("scan must stop at the configured timeout, took %v", elapsed)
	}
}

func TestClamdScanStopsWhenContextIsCanceled(t *testing.T) {
	address := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) {
		_, _ = io.Copy(io.Discard, conn)
	})
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	started := time.Now()

	_, err := newTestClamd(t, address, time.Minute).Scan(ctx, strings.NewReader("slow"), 4)

	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a canceled request must stop the scan as unavailable, got %v", err)
	}
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("cancel must interrupt the scan, took %v", elapsed)
	}
}

func TestClamdScanFailsWhenClamdIsUnreachable(t *testing.T) {
	_, err := newTestClamd(t, closedTCPAddress(t), 2*time.Second).Scan(context.Background(), strings.NewReader("data"), 4)

	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("an unreachable clamd must be unavailable, got %v", err)
	}
}

// clamd 收到的数据超过 StreamMaxLength 时回复 INSTREAM size limit exceeded 并断开；这不是扫描结论，按扫描失败处理。
func TestClamdScanTreatsSizeLimitReplyAsFailure(t *testing.T) {
	const sizeLimitReply = "INSTREAM size limit exceeded. ERROR"
	t.Run("reply after the whole stream", func(t *testing.T) {
		address := startFakeClamd(t, "tcp", "127.0.0.1:0", replyAfterStream(sizeLimitReply, make(chan receivedStream, 1)))

		verdict, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), strings.NewReader("data"), 4)

		if !errors.Is(err, ErrUnavailable) || verdict.Infected {
			t.Fatalf("size limit reply must be a scan failure, got %+v err=%v", verdict, err)
		}
	})
	t.Run("reply and disconnect in the middle of the stream", func(t *testing.T) {
		address := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) {
			reader := bufio.NewReader(conn)
			if _, err := reader.ReadString(0); err != nil {
				return
			}
			_, _ = io.CopyN(io.Discard, reader, chunkHeaderBytes+chunkBytes)
			_, _ = io.WriteString(conn, sizeLimitReply+"\x00")
		})
		content := make([]byte, testMaxBytes)

		verdict, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), bytes.NewReader(content), int64(len(content)))

		if !errors.Is(err, ErrUnavailable) || verdict.Infected {
			t.Fatalf("a stream cut off by clamd must be a scan failure, got %+v err=%v", verdict, err)
		}
	})
}

func TestClamdScanTreatsUnknownRepliesAsFailure(t *testing.T) {
	for _, reply := range []string{"", "stream: Can't allocate memory ERROR", "stream:  FOUND", "UNKNOWN COMMAND", "stream: OK extra"} {
		verdict, err := parseScanReply(reply)
		if !errors.Is(err, ErrUnavailable) || verdict.Infected {
			t.Fatalf("reply %q must be a scan failure, got %+v err=%v", reply, verdict, err)
		}
	}
}

func TestClamdScanRejectsDeclaredSizeAboveLimitWithoutConnecting(t *testing.T) {
	connected := make(chan struct{}, 1)
	address := startFakeClamd(t, "tcp", "127.0.0.1:0", func(net.Conn) { connected <- struct{}{} })

	_, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), strings.NewReader("x"), testMaxBytes+1)

	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a file above the scan limit must be too large, got %v", err)
	}
	select {
	case <-connected:
		t.Fatal("a file above the scan limit must not be sent to clamd")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestClamdScanRejectsContentLongerThanLimit(t *testing.T) {
	address := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) { _, _ = io.Copy(io.Discard, conn) })
	content := make([]byte, testMaxBytes+1)

	_, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), bytes.NewReader(content), 1)

	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("content beyond the scan limit must be too large even when the declared size is small, got %v", err)
	}
}

// 对象响应头声明的是完整长度，传输中途结束时不能把已收到的前缀当成完整文件。
func TestClamdScanRequiresCompleteSource(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    int
		size    int64
		readErr error
		valid   bool
	}{
		{"small file", 9, 9, nil, true},
		{"full block", chunkBytes, chunkBytes, nil, true},
		{"short last block", chunkBytes + 7, chunkBytes + 7, nil, true},
		{"premature end on block boundary", chunkBytes, chunkBytes + 1, nil, false},
		{"partial last block", chunkBytes + 2, chunkBytes + 7, nil, false},
		{"interrupted response", 8, 9, io.ErrUnexpectedEOF, false},
		{"read error after declared bytes", 9, 9, io.ErrUnexpectedEOF, false},
		{"extra byte", 10, 9, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := make(chan receivedStream, 1)
			address := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) {
				stream, _ := readInstream(bufio.NewReader(conn))
				result <- stream
				if stream.terminated {
					_, _ = io.WriteString(conn, replyClean+"\x00")
				}
			})
			var source io.Reader = bytes.NewReader(make([]byte, tc.body))
			if tc.readErr != nil {
				source = io.MultiReader(source, iotest.ErrReader(tc.readErr))
			}
			_, err := newTestClamd(t, address, time.Second).Scan(context.Background(), source, tc.size)
			select {
			case stream := <-result:
				if tc.valid {
					if err != nil || !stream.terminated || len(stream.data) != tc.body {
						t.Fatalf("valid stream: terminated=%v bytes=%d err=%v", stream.terminated, len(stream.data), err)
					}
				} else if !errors.Is(err, ErrUnavailable) || stream.terminated {
					t.Fatalf("inconsistent stream must not complete: terminated=%v err=%v", stream.terminated, err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("scanner did not close the stream")
			}
		})
	}
}

func TestClamdPing(t *testing.T) {
	pong := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) {
		command, err := bufio.NewReader(conn).ReadString(0)
		if err != nil || command != commandPing {
			return
		}
		_, _ = io.WriteString(conn, "PONG\x00")
	})
	if err := newTestClamd(t, pong, 5*time.Second).Ping(context.Background()); err != nil {
		t.Fatalf("PONG must mean clamd is available: %v", err)
	}

	wrong := startFakeClamd(t, "tcp", "127.0.0.1:0", func(conn net.Conn) { _, _ = io.WriteString(conn, "UNKNOWN COMMAND\x00") })
	if err := newTestClamd(t, wrong, 5*time.Second).Ping(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("a reply other than PONG must be unavailable, got %v", err)
	}

	if err := newTestClamd(t, closedTCPAddress(t), 2*time.Second).Ping(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("an unreachable clamd must be unavailable, got %v", err)
	}
}

func TestClamdScanOverUnixSocket(t *testing.T) {
	// macOS 的 unix socket 路径上限约 104 字节，t.TempDir() 可能太长，用系统临时目录下的短目录。
	dir, err := os.MkdirTemp("", "clamd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	address := startFakeClamd(t, "unix", filepath.Join(dir, "c.sock"), replyAfterStream("stream: Eicar-Signature FOUND", make(chan receivedStream, 1)))

	verdict, err := newTestClamd(t, address, 5*time.Second).Scan(context.Background(), strings.NewReader("data"), 4)

	if err != nil || !verdict.Infected || verdict.Signature != "Eicar-Signature" {
		t.Fatalf("unix socket scan must work like TCP, got %+v err=%v", verdict, err)
	}
}
