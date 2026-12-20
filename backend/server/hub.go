// Package server runs matchmaking and live games over WebSockets.
//
// All shared state (the waiting player and every match) lives in one Hub and
// is guarded by a single mutex, so concurrent connections can never corrupt
// it. Each connection has its own writer goroutine (see client.go), so the
// hub never blocks on a slow network.
package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode"

	"connect4/game"

	"github.com/gorilla/websocket"
)

// Hub owns matchmaking and all live matches.
type Hub struct {
	// BotJoinAfter is how long a player waits for a human opponent before
	// the bot joins. BotMoveDelay makes the bot feel less instant.
	// ReconnectGrace is how long a disconnected player has to come back
	// before forfeiting.
	BotJoinAfter   time.Duration
	BotMoveDelay   time.Duration
	ReconnectGrace time.Duration

	// OnGameOver, if set, is called in its own goroutine with a copy of
	// every finished game, for saving results.
	OnGameOver func(game.Game)

	// CheckOrigin decides which web pages may connect. nil allows all.
	CheckOrigin func(r *http.Request) bool

	mu        sync.Mutex
	waiting   *client
	waitTimer *time.Timer
	matches   map[string]*match // by game ID, only games still being played
}

// match is a game plus the connections and reconnect tokens of its players.
// Index 1 and 2 are game.Player1 and game.Player2; index 0 is unused.
type match struct {
	game     *game.Game
	clients  [3]*client // nil when that player is disconnected, or is the bot
	tokens   [3]string
	forfeits [3]*time.Timer
}

// NewHub returns a hub with the default timings.
func NewHub() *Hub {
	return &Hub{
		BotJoinAfter:   10 * time.Second,
		BotMoveDelay:   600 * time.Millisecond,
		ReconnectGrace: 30 * time.Second,
		matches:        make(map[string]*match),
	}
}

// ServeHTTP upgrades the request to a WebSocket and runs the player's session.
// Query parameters: username (required), mode ("online" or "bot"), and for
// reconnecting, gameId and token.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{CheckOrigin: h.CheckOrigin}
	if upgrader.CheckOrigin == nil {
		upgrader.CheckOrigin = func(*http.Request) bool { return true }
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("upgrade:", err)
		return
	}

	q := r.URL.Query()
	c := &client{hub: h, conn: conn, name: strings.TrimSpace(q.Get("username")), send: make(chan []byte, sendBuffer)}
	go c.writePump()

	h.mu.Lock()
	if problem := validateName(c.name); problem != "" {
		c.queue(errorMsg("invalid_name", problem))
		c.close()
	} else {
		h.join(c, q.Get("mode"), q.Get("gameId"), q.Get("token"))
	}
	h.mu.Unlock()

	c.readPump()
}

// validateName returns why a username can't be used, or "" if it's fine.
func validateName(name string) string {
	n := len([]rune(name))
	if n < 2 || n > 20 {
		return "Pick a username between 2 and 20 characters."
	}
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '-' && r != ' ' {
			return "Use only letters, numbers, spaces, - and _ in your username."
		}
	}
	if strings.EqualFold(name, game.BotName) {
		return "That name belongs to the bot. Pick another one."
	}
	return ""
}

// join places a new connection: back into its game, against the bot, or in
// the queue for an online opponent. The caller must hold h.mu.
func (h *Hub) join(c *client, mode, gameID, token string) {
	if gameID != "" {
		h.rejoin(c, gameID, token)
		return
	}

	if h.nameInUse(c.name) {
		c.queue(errorMsg("username_taken",
			fmt.Sprintf("Someone called %q is already playing. Pick another name.", c.name)))
		c.close()
		return
	}

	if mode == "bot" {
		h.startMatch(c, nil)
		return
	}

	if w := h.waiting; w != nil {
		if w.name == c.name {
			// The same player queued again (for example from a new tab):
			// the newer connection takes the place in the queue.
			w.queue(errorMsg("replaced", "You joined from somewhere else."))
			w.close()
		} else {
			h.stopWaiting()
			h.startMatch(w, c)
			return
		}
	}

	h.waiting = c
	c.queue(map[string]any{
		"type":         "waiting",
		"botInSeconds": int(h.BotJoinAfter.Seconds()),
	})
	h.waitTimer = time.AfterFunc(h.BotJoinAfter, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.waiting == c {
			h.stopWaiting()
			h.startMatch(c, nil)
		}
	})
}

// nameInUse reports whether a game still in progress has a player with this name.
func (h *Hub) nameInUse(name string) bool {
	for _, m := range h.matches {
		if strings.EqualFold(m.game.Player1, name) || strings.EqualFold(m.game.Player2, name) {
			return true
		}
	}
	return false
}

func (h *Hub) stopWaiting() {
	h.waiting = nil
	if h.waitTimer != nil {
		h.waitTimer.Stop()
		h.waitTimer = nil
	}
}

// rejoin reconnects a player to a game in progress using the secret token
// they were given when it started. The caller must hold h.mu.
func (h *Hub) rejoin(c *client, gameID, token string) {
	m := h.matches[gameID]
	if m == nil {
		c.queue(errorMsg("game_not_found", "That game has already ended."))
		c.close()
		return
	}
	slot := 0
	for s := game.Player1; s <= game.Player2; s++ {
		if token != "" && m.tokens[s] == token && m.game.PlayerName(s) == c.name {
			slot = s
		}
	}
	if slot == 0 {
		c.queue(errorMsg("bad_token", "You can't rejoin that game."))
		c.close()
		return
	}

	if old := m.clients[slot]; old != nil {
		old.queue(errorMsg("replaced", "You rejoined this game from somewhere else."))
		old.match = nil
		old.close()
	}
	if t := m.forfeits[slot]; t != nil {
		t.Stop()
		m.forfeits[slot] = nil
	}
	m.clients[slot] = c
	c.match, c.slot = m, slot

	c.queue(h.startedMsg("reconnected", m, slot))
	c.queue(stateMsg(m.game))
	if opp := m.clients[game.Opponent(slot)]; opp != nil {
		opp.queue(map[string]any{"type": "opponent_reconnected"})
	}
}

// startMatch begins a game between p1 and p2; a nil p2 means the bot.
// The caller must hold h.mu.
func (h *Hub) startMatch(p1, p2 *client) {
	name2 := game.BotName
	if p2 != nil {
		name2 = p2.name
	}
	m := &match{game: game.NewGame(p1.name, name2)}
	h.matches[m.game.ID] = m

	for slot, c := range map[int]*client{game.Player1: p1, game.Player2: p2} {
		if c == nil {
			continue
		}
		m.clients[slot] = c
		m.tokens[slot] = game.NewID()
		c.match, c.slot = m, slot
		c.queue(h.startedMsg("game_started", m, slot))
	}
	h.broadcast(m, stateMsg(m.game))
}

// handleMessage processes one message from a player.
func (h *Hub) handleMessage(c *client, raw []byte) {
	var msg struct {
		Type   string `json:"type"`
		Column *int   `json:"column"`
	}
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := json.Unmarshal(raw, &msg); err != nil {
		c.queue(errorMsg("bad_message", "Couldn't read that message."))
		return
	}

	switch msg.Type {
	case "move":
		m := c.match
		if m == nil {
			c.queue(errorMsg("not_in_game", "You're not in a game yet."))
			return
		}
		if msg.Column == nil {
			c.queue(errorMsg("bad_message", "Pick a column."))
			return
		}
		if err := m.game.Move(c.slot, *msg.Column); err != nil {
			c.queue(errorMsg("invalid_move", err.Error()))
			return
		}
		h.afterMove(m)

	case "leave":
		// The player chose to quit: forfeit at once, no grace period.
		if h.waiting == c {
			h.stopWaiting()
		}
		if m := c.match; m != nil && !m.game.GameOver {
			m.game.Forfeit(c.slot)
			h.broadcast(m, stateMsg(m.game))
			h.finish(m)
		}

	default:
		c.queue(errorMsg("bad_message", "Unknown message type."))
	}
}

// afterMove broadcasts the new position, then ends the game or lets the bot
// reply. The caller must hold h.mu.
func (h *Hub) afterMove(m *match) {
	h.broadcast(m, stateMsg(m.game))
	if m.game.GameOver {
		h.finish(m)
		return
	}
	if m.game.VsBot() && m.game.Turn == game.Player2 {
		time.AfterFunc(h.BotMoveDelay, func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			g := m.game
			if g.GameOver || g.Turn != game.Player2 {
				return
			}
			if err := g.Move(game.Player2, game.BotMove(g.Board, game.Player2)); err != nil {
				log.Printf("bot move in game %s: %v", g.ID, err)
				return
			}
			h.afterMove(m)
		})
	}
}

// finish announces the result and removes the match. The caller must hold h.mu.
func (h *Hub) finish(m *match) {
	g := m.game
	delete(h.matches, g.ID)
	for s, t := range m.forfeits {
		if t != nil {
			t.Stop()
			m.forfeits[s] = nil
		}
	}
	h.broadcast(m, map[string]any{
		"type":       "game_over",
		"gameId":     g.ID,
		"winner":     g.Winner,
		"winnerName": g.WinnerName(),
		"reason":     g.Reason,
		"winLine":    g.WinLine,
		"board":      g.Board,
	})
	if h.OnGameOver != nil {
		result := *g
		go h.OnGameOver(result)
	}
}

// disconnect is called when a connection closes.
func (h *Hub) disconnect(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c.close()

	if h.waiting == c {
		h.stopWaiting()
	}

	m := c.match
	if m == nil || m.clients[c.slot] != c {
		return
	}
	m.clients[c.slot] = nil
	if m.game.GameOver {
		return
	}

	slot := c.slot
	if opp := m.clients[game.Opponent(slot)]; opp != nil {
		opp.queue(map[string]any{
			"type":    "opponent_disconnected",
			"seconds": int(h.ReconnectGrace.Seconds()),
		})
	}
	m.forfeits[slot] = time.AfterFunc(h.ReconnectGrace, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if m.clients[slot] != nil || m.game.GameOver {
			return
		}
		log.Printf("%s forfeited game %s by not reconnecting", m.game.PlayerName(slot), m.game.ID)
		m.game.Forfeit(slot)
		h.broadcast(m, stateMsg(m.game))
		h.finish(m)
	})
}

// broadcast sends v to both connected players. The caller must hold h.mu.
func (h *Hub) broadcast(m *match, v any) {
	for _, c := range m.clients {
		if c != nil {
			c.queue(v)
		}
	}
}

// ActiveGames returns how many games are being played, for the health check.
func (h *Hub) ActiveGames() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.matches)
}

func (h *Hub) startedMsg(kind string, m *match, slot int) map[string]any {
	opponent := m.game.PlayerName(game.Opponent(slot))
	msg := map[string]any{
		"type":     kind,
		"gameId":   m.game.ID,
		"token":    m.tokens[slot],
		"you":      slot,
		"player1":  m.game.Player1,
		"player2":  m.game.Player2,
		"opponent": opponent,
		"vsBot":    m.game.VsBot(),
	}
	if kind == "reconnected" && m.clients[game.Opponent(slot)] == nil && !m.game.VsBot() {
		msg["opponentAway"] = true
	}
	return msg
}

func stateMsg(g *game.Game) map[string]any {
	return map[string]any{
		"type":     "state",
		"gameId":   g.ID,
		"board":    g.Board,
		"turn":     g.Turn,
		"moves":    g.Moves,
		"lastMove": g.LastMove,
		"gameOver": g.GameOver,
		"winner":   g.Winner,
		"reason":   g.Reason,
		"winLine":  g.WinLine,
		"player1":  g.Player1,
		"player2":  g.Player2,
	}
}

func errorMsg(code, text string) map[string]any {
	return map[string]any{"type": "error", "code": code, "error": text}
}
