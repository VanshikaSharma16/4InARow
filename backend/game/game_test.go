package game

import (
	"errors"
	"math/rand"
	"testing"
	"time"
)

// play makes the given moves in order, alternating players from Player1,
// and fails the test on the first rejected move.
func play(t *testing.T, g *Game, cols ...int) {
	t.Helper()
	for i, col := range cols {
		if err := g.Move(g.Turn, col); err != nil {
			t.Fatalf("move %d (column %d): %v", i+1, col, err)
		}
	}
}

func TestDropStacksFromTheBottom(t *testing.T) {
	var b Board
	if row := b.Drop(3, Player1); row != Rows-1 {
		t.Fatalf("first disc landed in row %d, want %d", row, Rows-1)
	}
	if row := b.Drop(3, Player2); row != Rows-2 {
		t.Fatalf("second disc landed in row %d, want %d", row, Rows-2)
	}
	for i := 0; i < Rows-2; i++ {
		b.Drop(3, Player1)
	}
	if b.CanDrop(3) {
		t.Fatal("full column still reports space")
	}
	if row := b.Drop(3, Player1); row != -1 {
		t.Fatalf("drop into full column returned row %d, want -1", row)
	}
	if row := b.Drop(7, Player1); row != -1 {
		t.Fatalf("drop into column 7 returned row %d, want -1", row)
	}
}

func TestWinDetectionInEveryDirection(t *testing.T) {
	tests := []struct {
		name  string
		moves []int // alternating, Player1 first; Player1 makes the last move
		want  []Cell
	}{
		{"horizontal", []int{0, 0, 1, 1, 2, 2, 3},
			[]Cell{{5, 0}, {5, 1}, {5, 2}, {5, 3}}},
		{"vertical", []int{6, 0, 6, 0, 6, 0, 6},
			[]Cell{{2, 6}, {3, 6}, {4, 6}, {5, 6}}},
		{"diagonal up-right", []int{0, 1, 1, 2, 2, 3, 2, 3, 3, 6, 3},
			[]Cell{{2, 3}, {3, 2}, {4, 1}, {5, 0}}},
		{"diagonal up-left", []int{6, 5, 5, 4, 4, 3, 4, 3, 3, 0, 3},
			[]Cell{{2, 3}, {3, 4}, {4, 5}, {5, 6}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := NewGame("alice", "bob")
			play(t, g, tt.moves...)
			if !g.GameOver || g.Winner != Player1 || g.Reason != ReasonWin {
				t.Fatalf("got over=%v winner=%d reason=%q, want Player1 win", g.GameOver, g.Winner, g.Reason)
			}
			if len(g.WinLine) != 4 {
				t.Fatalf("win line has %d cells, want 4", len(g.WinLine))
			}
			wantSet := map[Cell]bool{}
			for _, c := range tt.want {
				wantSet[c] = true
			}
			for _, c := range g.WinLine {
				if !wantSet[c] {
					t.Fatalf("win line %v, want %v", g.WinLine, tt.want)
				}
			}
			if g.WinnerName() != "alice" {
				t.Fatalf("winner name %q, want alice", g.WinnerName())
			}
		})
	}
}

func TestThreeInARowIsNotAWin(t *testing.T) {
	g := NewGame("alice", "bob")
	play(t, g, 0, 6, 1, 6, 2)
	if g.GameOver {
		t.Fatal("game ended after only three in a row")
	}
}

func TestDrawWhenBoardFillsWithoutAWinner(t *testing.T) {
	// Filling columns in this order leaves no line of four for either player.
	order := []int{0, 1, 0, 1, 0, 1, 2, 3, 2, 3, 2, 3, 4, 5, 4, 5, 4, 5,
		1, 0, 1, 0, 1, 0, 3, 2, 3, 2, 3, 2, 5, 4, 5, 4, 5, 4,
		6, 6, 6, 6, 6, 6}
	g := NewGame("alice", "bob")
	play(t, g, order...)
	if !g.GameOver || g.Reason != ReasonDraw || g.Winner != Empty {
		t.Fatalf("got over=%v winner=%d reason=%q, want a draw", g.GameOver, g.Winner, g.Reason)
	}
	if g.WinnerName() != "" {
		t.Fatalf("draw has winner name %q", g.WinnerName())
	}
}

func TestMoveRejectsInvalidMoves(t *testing.T) {
	g := NewGame("alice", "bob")
	if err := g.Move(Player2, 0); !errors.Is(err, ErrNotYourTurn) {
		t.Fatalf("Player2 moving first: got %v, want ErrNotYourTurn", err)
	}
	if err := g.Move(Player1, -1); !errors.Is(err, ErrInvalidColumn) {
		t.Fatalf("column -1: got %v, want ErrInvalidColumn", err)
	}
	if err := g.Move(Player1, 7); !errors.Is(err, ErrInvalidColumn) {
		t.Fatalf("column 7: got %v, want ErrInvalidColumn", err)
	}
	play(t, g, 0, 0, 0, 0, 0, 0)
	if err := g.Move(Player1, 0); !errors.Is(err, ErrColumnFull) {
		t.Fatalf("full column: got %v, want ErrColumnFull", err)
	}
	if g.Turn != Player1 {
		t.Fatal("a rejected move changed whose turn it is")
	}
	play(t, g, 1, 2, 1, 2, 1, 2, 1)
	if err := g.Move(Player2, 3); !errors.Is(err, ErrGameOver) {
		t.Fatalf("move after win: got %v, want ErrGameOver", err)
	}
}

func TestForfeitAwardsTheOpponent(t *testing.T) {
	g := NewGame("alice", "bob")
	play(t, g, 3)
	g.Forfeit(Player1)
	if !g.GameOver || g.Winner != Player2 || g.Reason != ReasonForfeit {
		t.Fatalf("got over=%v winner=%d reason=%q, want Player2 by forfeit", g.GameOver, g.Winner, g.Reason)
	}
	g.Forfeit(Player2) // a second forfeit must not change the result
	if g.Winner != Player2 {
		t.Fatal("second forfeit changed the winner")
	}
}

// boardFrom builds a board from rows written top to bottom:
// '.' empty, 'X' Player1, 'O' Player2.
func boardFrom(t *testing.T, rows ...string) Board {
	t.Helper()
	if len(rows) != Rows {
		t.Fatalf("need %d rows, got %d", Rows, len(rows))
	}
	var b Board
	for r, line := range rows {
		if len(line) != Cols {
			t.Fatalf("row %d has %d cells, want %d", r, len(line), Cols)
		}
		for c, ch := range line {
			switch ch {
			case 'X':
				b[r][c] = Player1
			case 'O':
				b[r][c] = Player2
			}
		}
	}
	return b
}

func TestBotTakesAWinningMove(t *testing.T) {
	tests := []struct {
		name string
		rows []string
		want int
	}{
		{"horizontal", []string{
			".......", ".......", ".......", ".......",
			"XX.....",
			"XX.OOO."}, 2},
		{"vertical", []string{
			".......", ".......", ".......",
			"......O",
			"X.....O",
			"XX....O"}, 6},
		// X also threatens column 4, but winning comes before blocking.
		{"diagonal", []string{
			".......", ".......",
			".......",
			"..OX...",
			".OXO...",
			"OXXX..."}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BotMove(boardFrom(t, tt.rows...), Player2); got != tt.want {
				t.Fatalf("bot played column %d, want winning column %d", got, tt.want)
			}
		})
	}
}

func TestBotBlocksTheOpponent(t *testing.T) {
	tests := []struct {
		name string
		rows []string
		want int
	}{
		{"horizontal", []string{
			".......", ".......", ".......", ".......", ".......",
			"XXX.OO."}, 3},
		{"vertical", []string{
			".......", ".......",
			".......",
			"X......",
			"X.....O",
			"X....OO"}, 0},
		{"diagonal", []string{
			".......", ".......",
			".......",
			"..XO...",
			".XOO...",
			"XOOX..."}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := BotMove(boardFrom(t, tt.rows...), Player2); got != tt.want {
				t.Fatalf("bot played column %d, want blocking column %d", got, tt.want)
			}
		})
	}
}

func TestBotDoesNotSetUpTheOpponent(t *testing.T) {
	// Player1 (X) threatens to win at row 4, column 3 (above the empty
	// bottom cell). If the bot plays column 3 now, X wins on top of it.
	b := boardFrom(t,
		".......", ".......", ".......",
		"X......",
		"XXX.OO.",
		"OOX.OX.")
	if got := BotMove(b, Player2); got == 3 {
		t.Fatal("bot played under the opponent's winning square")
	}
}

func TestBotOnFullBoardReturnsMinusOne(t *testing.T) {
	var b Board
	for r := 0; r < Rows; r++ {
		for c := 0; c < Cols; c++ {
			b[r][c] = Player1 + (r+c/2)%2
		}
	}
	if got := BotMove(b, Player2); got != -1 {
		t.Fatalf("got column %d on a full board, want -1", got)
	}
}

func TestBotBeatsARandomPlayer(t *testing.T) {
	if testing.Short() {
		t.Skip("plays full games")
	}
	rng := rand.New(rand.NewSource(42))
	for i := 0; i < 30; i++ {
		g := NewGame("random", BotName)
		for !g.GameOver {
			if g.Turn == Player1 {
				var col int
				for {
					col = rng.Intn(Cols)
					if g.Board.CanDrop(col) {
						break
					}
				}
				if err := g.Move(Player1, col); err != nil {
					t.Fatal(err)
				}
			} else if err := g.Move(Player2, BotMove(g.Board, Player2)); err != nil {
				t.Fatal(err)
			}
		}
		if g.Winner != Player2 {
			t.Fatalf("game %d: bot did not win (winner %d, reason %s)", i+1, g.Winner, g.Reason)
		}
	}
}

func TestBotAnswersQuickly(t *testing.T) {
	var b Board
	start := time.Now()
	BotMove(b, Player2)
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("bot took %v on an empty board", d)
	}
}
