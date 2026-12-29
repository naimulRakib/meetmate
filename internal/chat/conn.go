package chat

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/coder/websocket"
)

const (
	sendQueue    = 64
	pingEvery    = 25 * time.Second
	writeTimeout = 10 * time.Second
	readLimit    = 16 << 10
)

// bucket is a token bucket. It is used by one goroutine only.
type bucket struct {
	tokens, size, perSecond float64
	last                    time.Time
}

func newBucket(size, perSecond float64, now time.Time) bucket {
	return bucket{tokens: size, size: size, perSecond: perSecond, last: now}
}

func (b *bucket) take(now time.Time) bool {
	b.tokens = min(b.size, b.tokens+now.Sub(b.last).Seconds()*b.perSecond)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// conn owns the writing side of one WebSocket.
type conn struct {
	ws     *websocket.Conn
	mu     sync.Mutex
	out    chan []byte
	closed bool
}

func newConn(ws *websocket.Conn) *conn {
	ws.SetReadLimit(readLimit)
	c := &conn{ws: ws, out: make(chan []byte, sendQueue)}
	go c.write()
	return c
}

// send queues a message without ever blocking. A client too slow to keep up is
// dropped rather than buffered for.
func (c *conn) send(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.out <- data:
	default:
		c.closed = true
		close(c.out)
		go c.ws.CloseNow()
	}
}

// close lets queued messages go out first.
func (c *conn) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.out)
	}
}

func (c *conn) write() {
	ping := time.NewTicker(pingEvery)
	defer ping.Stop()
	defer c.ws.CloseNow()
	for {
		select {
		case data, ok := <-c.out:
			if !ok {
				c.ws.Close(websocket.StatusNormalClosure, "")
				return
			}
			ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
			err := c.ws.Write(ctx, websocket.MessageText, data)
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			// A message the page can see, then a protocol ping that proves the
			// other end is still there.
			ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
			err := c.ws.Write(ctx, websocket.MessageText, []byte(`{"t":"ping"}`))
			if err == nil {
				err = c.ws.Ping(ctx)
			}
			cancel()
			if err != nil {
				return
			}
		}
	}
}
