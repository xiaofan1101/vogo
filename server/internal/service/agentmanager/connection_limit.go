package agentmanager

import (
	"net"
	"sync"
	"time"
)

// connectionLimitRecheckInterval 是连接数已满时重新读取上限的间隔：后台调大上限后，排队的新连接最迟这么久后按新上限接受。
const connectionLimitRecheckInterval = time.Second

// connectionLimitListener 限制同时保持的连接数：和 netutil.LimitListener 一样先占名额再 Accept，连接关闭时归还；
// 上限在每次接受连接时读当前值，后台调整后不用重启。调小时已有连接不断开，新连接等连接数降到上限以下才接受，
// 等待期间新连接留在内核队列里，不占文件描述符。
type connectionLimitListener struct {
	net.Listener
	limit     func() int
	mu        sync.Mutex
	active    int
	released  chan struct{}
	done      chan struct{}
	closeOnce sync.Once
}

func newConnectionLimitListener(listener net.Listener, limit func() int) *connectionLimitListener {
	return &connectionLimitListener{
		Listener: listener, limit: limit,
		released: make(chan struct{}, 1), done: make(chan struct{}),
	}
}

func (l *connectionLimitListener) Accept() (net.Conn, error) {
	if !l.acquire() {
		// 监听已关闭，底层 Accept 会立即返回错误（http.Server 据此退出）；万一还返回了连接，关掉后再取。
		for {
			conn, err := l.Listener.Accept()
			if err != nil {
				return nil, err
			}
			_ = conn.Close()
		}
	}
	conn, err := l.Listener.Accept()
	if err != nil {
		l.release()
		return nil, err
	}
	return &limitedConn{Conn: conn, release: l.release}, nil
}

func (l *connectionLimitListener) Close() error {
	err := l.Listener.Close()
	l.closeOnce.Do(func() { close(l.done) })
	return err
}

// acquire 占一个名额。连接数已到上限时等到有连接关闭、过了 connectionLimitRecheckInterval 或监听关闭再看；
// 监听关闭时返回 false。
func (l *connectionLimitListener) acquire() bool {
	for {
		select {
		case <-l.done:
			return false
		default:
		}
		limit := l.limit()
		l.mu.Lock()
		if l.active < limit {
			l.active++
			l.mu.Unlock()
			return true
		}
		l.mu.Unlock()
		select {
		case <-l.done:
			return false
		case <-l.released:
		case <-time.After(connectionLimitRecheckInterval):
		}
	}
}

func (l *connectionLimitListener) release() {
	l.mu.Lock()
	l.active--
	l.mu.Unlock()
	select {
	case l.released <- struct{}{}:
	default:
	}
}

// limitedConn 关闭时归还名额，重复关闭只归还一次。
type limitedConn struct {
	net.Conn
	releaseOnce sync.Once
	release     func()
}

func (c *limitedConn) Close() error {
	err := c.Conn.Close()
	c.releaseOnce.Do(c.release)
	return err
}
