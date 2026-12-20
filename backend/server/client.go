package server

import (
	"encoding/json"
	"log"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = 50 * time.Second // must be less than pongWait
	maxMessageSize = 512
	sendBuffer     = 32
)

// client is one WebSocket connection. Gorilla allows only one concurrent
// writer per connection, so every message goes through the send channel and
// writePump is the only goroutine that writes to conn.
type client struct {
	hub  *Hub
	conn *websocket.Conn
	name string
	send chan []byte

	// The fields below are guarded by hub.mu.
	match  *match
	slot   int  // game.Player1 or game.Player2 once in a match
	closed bool // send has been closed
}

// queue sends v as JSON. The caller must hold hub.mu.
// A client that can't keep up is dropped rather than blocking the hub.
func (c *client) queue(v any) {
	if c.closed {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("marshal %T: %v", v, err)
		return
	}
	select {
	case c.send <- data:
	default:
		log.Printf("dropping slow client %q", c.name)
		c.close()
	}
}

// close stops the writer, which then closes the connection.
// The caller must hold hub.mu.
func (c *client) close() {
	if !c.closed {
		c.closed = true
		close(c.send)
	}
}

// readPump reads messages until the connection fails, then tells the hub.
func (c *client) readPump() {
	defer func() {
		c.hub.disconnect(c)
		c.conn.Close()
	}()
	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		return c.conn.SetReadDeadline(time.Now().Add(pongWait))
	})
	for {
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		c.hub.handleMessage(c, msg)
	}
}

// writePump writes queued messages and keeps the connection alive with pings.
func (c *client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				_ = c.conn.WriteMessage(websocket.CloseMessage,
					websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
