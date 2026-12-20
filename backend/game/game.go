package game

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
)

// BotName is the username the bot plays under.
const BotName = "BOT"

// Reasons a game can end.
const (
	ReasonWin     = "win"
	ReasonDraw    = "draw"
	ReasonForfeit = "forfeit"
)

// Errors returned by Game.Move. Their text is shown to the player.
var (
	ErrGameOver      = errors.New("The game is already over")
	ErrNotYourTurn   = errors.New("It's not your turn")
	ErrInvalidColumn = errors.New("That column doesn't exist")
	ErrColumnFull    = errors.New("That column is full")
)

// Game is one match between two players. It is not safe for concurrent use:
// the server guards each game with its own lock.
type Game struct {
	ID       string
	Player1  string
	Player2  string
	Board    Board
	Turn     int // Player1 or Player2: whose move it is
	Moves    int
	GameOver bool
	Winner   int    // 0 while playing or after a draw
	Reason   string // ReasonWin, ReasonDraw or ReasonForfeit once over
	WinLine  []Cell
	LastMove *Cell
}

// NewGame starts a game; player1 moves first.
func NewGame(player1, player2 string) *Game {
	return &Game{
		ID:      NewID(),
		Player1: player1,
		Player2: player2,
		Turn:    Player1,
	}
}

// NewID returns a random hex identifier, used for game IDs and reconnect tokens.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// VsBot reports whether Player2 is the bot.
func (g *Game) VsBot() bool {
	return g.Player2 == BotName
}

// PlayerName returns the username for Player1 or Player2.
func (g *Game) PlayerName(player int) string {
	if player == Player1 {
		return g.Player1
	}
	return g.Player2
}

// WinnerName returns the winner's username, or "" for a draw or an unfinished game.
func (g *Game) WinnerName() string {
	if g.Winner == Empty {
		return ""
	}
	return g.PlayerName(g.Winner)
}

// Move drops player's disc in col and updates turn, win and draw state.
func (g *Game) Move(player, col int) error {
	switch {
	case g.GameOver:
		return ErrGameOver
	case player != g.Turn:
		return ErrNotYourTurn
	case col < 0 || col >= Cols:
		return ErrInvalidColumn
	}

	row := g.Board.Drop(col, player)
	if row < 0 {
		return ErrColumnFull
	}
	g.Moves++
	g.LastMove = &Cell{Row: row, Col: col}

	if g.Board.connectsFour(row, col) {
		g.finish(player, ReasonWin)
		g.WinLine = g.Board.WinningLine(player)
		return nil
	}
	if g.Board.Full() {
		g.finish(Empty, ReasonDraw)
		return nil
	}
	g.Turn = Opponent(player)
	return nil
}

// Forfeit ends the game in the opponent's favour, for a player who left.
func (g *Game) Forfeit(loser int) {
	if !g.GameOver {
		g.finish(Opponent(loser), ReasonForfeit)
	}
}

func (g *Game) finish(winner int, reason string) {
	g.GameOver = true
	g.Winner = winner
	g.Reason = reason
}
