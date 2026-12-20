package server

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"connect4/game"

	"github.com/gorilla/websocket"
)

// testServer starts a hub with short timings and records finished games.
type testServer struct {
	hub      *Hub
	srv      *httptest.Server
	mu       sync.Mutex
	finished []game.Game
	done     chan struct{}
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()
	ts := &testServer{hub: NewHub(), done: make(chan struct{}, 100)}
	ts.hub.BotJoinAfter = 150 * time.Millisecond
	ts.hub.BotMoveDelay = time.Millisecond
	ts.hub.ReconnectGrace = 300 * time.Millisecond
	ts.hub.OnGameOver = func(g game.Game) {
		ts.mu.Lock()
		ts.finished = append(ts.finished, g)
		ts.mu.Unlock()
		ts.done <- struct{}{}
	}
	ts.srv = httptest.NewServer(ts.hub)
	t.Cleanup(ts.srv.Close)
	return ts
}

// waitFinished waits for n games to be reported to OnGameOver.
func (ts *testServer) waitFinished(t *testing.T, n int) []game.Game {
	t.Helper()
	for i := 0; i < n; i++ {
		select {
		case <-ts.done:
		case <-time.After(5 * time.Second):
			t.Fatalf("only %d of %d games reported as finished", i, n)
		}
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	return append([]game.Game(nil), ts.finished...)
}

type player struct {
	t    *testing.T
	conn *websocket.Conn
}

func (ts *testServer) dial(t *testing.T, params url.Values) *player {
	t.Helper()
	u := "ws" + strings.TrimPrefix(ts.srv.URL, "http") + "/ws?" + params.Encode()
	conn, _, err := websocket.DefaultDialer.Dial(u, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return &player{t: t, conn: conn}
}

func (ts *testServer) join(t *testing.T, name, mode string) *player {
	return ts.dial(t, url.Values{"username": {name}, "mode": {mode}})
}

// expect reads messages until one of type kind arrives, failing on timeout
// or on an unexpected error message.
func (p *player) expect(kind string) map[string]any {
	p.t.Helper()
	_ = p.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		_, raw, err := p.conn.ReadMessage()
		if err != nil {
			p.t.Fatalf("waiting for %q: %v", kind, err)
		}
		var msg map[string]any
		if err := json.Unmarshal(raw, &msg); err != nil {
			p.t.Fatalf("bad JSON %s: %v", raw, err)
		}
		if msg["type"] == kind {
			return msg
		}
		if msg["type"] == "error" && kind != "error" {
			p.t.Fatalf("waiting for %q, got error: %v", kind, msg["error"])
		}
	}
}

func (p *player) move(col int) {
	p.t.Helper()
	if err := p.conn.WriteJSON(map[string]any{"type": "move", "column": col}); err != nil {
		p.t.Fatalf("send move: %v", err)
	}
}

// expectState waits for a state message after the given number of moves.
func (p *player) expectState(moves int) map[string]any {
	p.t.Helper()
	for {
		s := p.expect("state")
		if int(s["moves"].(float64)) == moves {
			return s
		}
	}
}

func TestTwoPlayersAreMatchedAndPlayToAWin(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.join(t, "alice", "online")
	alice.expect("waiting")
	bob := ts.join(t, "bob", "online")

	a := alice.expect("game_started")
	b := bob.expect("game_started")
	if a["opponent"] != "bob" || b["opponent"] != "alice" || a["you"] != 1.0 || b["you"] != 2.0 {
		t.Fatalf("bad game_started: alice=%v bob=%v", a, b)
	}
	if a["token"] == "" || a["token"] == b["token"] {
		t.Fatal("players need different reconnect tokens")
	}

	// Alice stacks column 0 while Bob plays column 1: Alice wins vertically.
	moves := 0
	for i := 0; i < 3; i++ {
		alice.move(0)
		moves++
		bob.expectState(moves)
		bob.move(1)
		moves++
		alice.expectState(moves)
	}
	alice.move(0)

	for _, p := range []*player{alice, bob} {
		over := p.expect("game_over")
		if over["winnerName"] != "alice" || over["reason"] != game.ReasonWin {
			t.Fatalf("bad game_over: %v", over)
		}
		if line, _ := over["winLine"].([]any); len(line) != 4 {
			t.Fatalf("game_over win line %v, want 4 cells", over["winLine"])
		}
	}
	got := ts.waitFinished(t, 1)
	if got[0].WinnerName() != "alice" || got[0].Moves != 7 {
		t.Fatalf("saved result winner=%q moves=%d", got[0].WinnerName(), got[0].Moves)
	}
	if ts.hub.ActiveGames() != 0 {
		t.Fatal("finished game is still listed as active")
	}
}

func TestMovesOutOfTurnAreRejected(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.join(t, "alice", "online")
	alice.expect("waiting")
	bob := ts.join(t, "bob", "online")
	bob.expect("game_started")

	bob.move(3)
	if e := bob.expect("error"); e["error"] != game.ErrNotYourTurn.Error() {
		t.Fatalf("got error %v, want %q", e["error"], game.ErrNotYourTurn)
	}
	bob.conn.WriteJSON(map[string]any{"type": "move"})
	if e := bob.expect("error"); e["code"] != "bad_message" {
		t.Fatalf("move without a column: got %v", e)
	}
}

func TestLeavingTheQueueLeavesNoGhost(t *testing.T) {
	ts := newTestServer(t)
	ts.hub.BotJoinAfter = time.Hour // only humans in this test

	ghost := ts.join(t, "ghost", "online")
	ghost.expect("waiting")
	ghost.conn.Close()
	time.Sleep(100 * time.Millisecond)

	carol := ts.join(t, "carol", "online")
	carol.expect("waiting") // must wait, not be matched with the player who left
	dave := ts.join(t, "dave", "online")
	if s := dave.expect("game_started"); s["opponent"] != "carol" {
		t.Fatalf("dave matched with %v, want carol", s["opponent"])
	}
}

func TestBotJoinsWhenNobodyElseDoes(t *testing.T) {
	ts := newTestServer(t)
	erin := ts.join(t, "erin", "online")
	erin.expect("waiting")
	start := erin.expect("game_started")
	if start["opponent"] != game.BotName || start["vsBot"] != true {
		t.Fatalf("expected a bot game, got %v", start)
	}

	erin.move(3)
	s := erin.expectState(2) // the bot answered
	if s["turn"] != 1.0 {
		t.Fatalf("after the bot's reply it should be erin's turn, got %v", s["turn"])
	}
}

func TestBotGameAgainstAWeakPlayerEndsWithABotWin(t *testing.T) {
	ts := newTestServer(t)
	p := ts.join(t, "frank", "bot")
	p.expect("game_started")

	// Frank keeps playing column 0 (or the next free column) and never blocks.
	for moves := 0; ; moves += 2 {
		s := p.expectState(moves)
		if s["gameOver"] == true {
			break
		}
		board := s["board"].([]any)
		col := 0
		for board[0].([]any)[col] != 0.0 {
			col++
		}
		p.move(col)
		if s := p.expectState(moves + 1); s["gameOver"] == true {
			break
		}
	}
	over := p.expect("game_over")
	if over["winnerName"] != game.BotName {
		t.Fatalf("bot should beat a player who never blocks, got %v", over)
	}
	if got := ts.waitFinished(t, 1); !got[0].VsBot() {
		t.Fatal("saved game should be marked as a bot game")
	}
}

func TestReconnectWithTokenResumesTheGame(t *testing.T) {
	ts := newTestServer(t)
	ts.hub.ReconnectGrace = 2 * time.Second
	alice := ts.join(t, "alice", "online")
	alice.expect("waiting")
	bob := ts.join(t, "bob", "online")
	start := alice.expect("game_started")
	bob.expect("game_started")

	alice.move(3)
	bob.expectState(1)
	alice.conn.Close()
	if d := bob.expect("opponent_disconnected"); d["seconds"] != 2.0 {
		t.Fatalf("bad opponent_disconnected: %v", d)
	}

	// The wrong token is refused.
	impostor := ts.dial(t, url.Values{"username": {"alice"}, "gameId": {start["gameId"].(string)}, "token": {"nope"}})
	if e := impostor.expect("error"); e["code"] != "bad_token" {
		t.Fatalf("wrong token: got %v", e)
	}

	back := ts.dial(t, url.Values{"username": {"alice"}, "gameId": {start["gameId"].(string)}, "token": {start["token"].(string)}})
	back.expect("reconnected")
	if s := back.expect("state"); s["moves"] != 1.0 {
		t.Fatalf("resumed game has %v moves, want 1", s["moves"])
	}
	bob.expect("opponent_reconnected")
	bob.move(4)
	back.expectState(2)
}

func TestNotReconnectingForfeitsTheGame(t *testing.T) {
	ts := newTestServer(t)
	alice := ts.join(t, "alice", "online")
	alice.expect("waiting")
	bob := ts.join(t, "bob", "online")
	bob.expect("game_started")

	alice.conn.Close()
	bob.expect("opponent_disconnected")
	over := bob.expect("game_over")
	if over["winnerName"] != "bob" || over["reason"] != game.ReasonForfeit {
		t.Fatalf("bad forfeit result: %v", over)
	}
	if got := ts.waitFinished(t, 1); got[0].Reason != game.ReasonForfeit {
		t.Fatalf("forfeit saved with reason %q", got[0].Reason)
	}
}

func TestLeaveForfeitsImmediately(t *testing.T) {
	ts := newTestServer(t)
	ts.hub.ReconnectGrace = time.Hour
	alice := ts.join(t, "alice", "online")
	alice.expect("waiting")
	bob := ts.join(t, "bob", "online")
	bob.expect("game_started")

	alice.conn.WriteJSON(map[string]any{"type": "leave"})
	if over := bob.expect("game_over"); over["winnerName"] != "bob" {
		t.Fatalf("bad result after leave: %v", over)
	}
}

func TestUsernameRules(t *testing.T) {
	ts := newTestServer(t)
	for _, name := range []string{"", "a", "bot", "BOT", "<script>", strings.Repeat("x", 21)} {
		p := ts.join(t, name, "online")
		if e := p.expect("error"); e["code"] != "invalid_name" {
			t.Fatalf("name %q: got %v, want invalid_name", name, e)
		}
	}

	alice := ts.join(t, "alice", "bot")
	alice.expect("game_started")
	again := ts.join(t, "Alice", "online")
	if e := again.expect("error"); e["code"] != "username_taken" {
		t.Fatalf("duplicate name: got %v, want username_taken", e)
	}
}

// TestManyGamesAtOnce plays lots of games in parallel. Run it with -race:
// before the hub existed, shared maps were read and written with no lock.
func TestManyGamesAtOnce(t *testing.T) {
	ts := newTestServer(t)
	ts.hub.BotJoinAfter = time.Hour
	const pairs = 25

	var wg sync.WaitGroup
	for i := 0; i < pairs; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			bot := ts.join(t, fmt.Sprintf("solo%d", i), "bot")
			bot.expect("game_started")
			bot.move(i % game.Cols)
			bot.expectState(2)
		}(i)
	}

	// Humans join the queue concurrently and get paired with each other.
	players := make([]*player, 2*pairs)
	for i := range players {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			players[i] = ts.join(t, fmt.Sprintf("p%d", i), "online")
			players[i].expect("game_started")
		}(i)
	}
	wg.Wait()

	if got := ts.hub.ActiveGames(); got != 2*pairs {
		t.Fatalf("%d active games, want %d", got, 2*pairs)
	}
	for _, p := range players {
		p.conn.WriteJSON(map[string]any{"type": "leave"})
	}
	ts.waitFinished(t, pairs)
}
