// Package game holds the pure Connect Four rules: the board, moves, win and
// draw detection, and the bot. It has no networking or shared state, so every
// function here is safe to call from any goroutine on its own copy of a board.
package game

const (
	Rows = 6
	Cols = 7

	Empty   = 0
	Player1 = 1
	Player2 = 2
)

// Board is indexed [row][col]; row 0 is the top row, row Rows-1 the bottom.
type Board [Rows][Cols]int

// Cell is a board position, used for the last move and the winning line.
type Cell struct {
	Row int `json:"row"`
	Col int `json:"col"`
}

// Opponent returns the other player.
func Opponent(player int) int {
	return 3 - player
}

// Drop places player's disc in col and returns the row it landed in,
// or -1 if the column is full or out of range.
func (b *Board) Drop(col, player int) int {
	if col < 0 || col >= Cols {
		return -1
	}
	for row := Rows - 1; row >= 0; row-- {
		if b[row][col] == Empty {
			b[row][col] = player
			return row
		}
	}
	return -1
}

// CanDrop reports whether col still has space.
func (b *Board) CanDrop(col int) bool {
	return col >= 0 && col < Cols && b[0][col] == Empty
}

// Full reports whether no column has space left.
func (b *Board) Full() bool {
	for col := 0; col < Cols; col++ {
		if b[0][col] == Empty {
			return false
		}
	}
	return true
}

// directions to scan for four in a row: right, down, down-right, down-left.
var directions = [4][2]int{{0, 1}, {1, 0}, {1, 1}, {1, -1}}

// WinningLine returns the four cells of a line player has completed,
// or nil if player has not won.
func (b *Board) WinningLine(player int) []Cell {
	for row := 0; row < Rows; row++ {
		for col := 0; col < Cols; col++ {
			if b[row][col] != player {
				continue
			}
			for _, d := range directions {
				endRow, endCol := row+3*d[0], col+3*d[1]
				if endRow < 0 || endRow >= Rows || endCol < 0 || endCol >= Cols {
					continue
				}
				line := make([]Cell, 0, 4)
				for i := 0; i < 4; i++ {
					r, c := row+i*d[0], col+i*d[1]
					if b[r][c] != player {
						break
					}
					line = append(line, Cell{r, c})
				}
				if len(line) == 4 {
					return line
				}
			}
		}
	}
	return nil
}

// HasWon reports whether player has four in a row anywhere.
func (b *Board) HasWon(player int) bool {
	return b.WinningLine(player) != nil
}

// connectsFour reports whether the disc at (row, col) is part of a line of
// four. It only looks through that one cell, so the bot can call it cheaply
// right after each simulated move.
func (b *Board) connectsFour(row, col int) bool {
	player := b[row][col]
	if player == Empty {
		return false
	}
	for _, d := range directions {
		count := 1
		for _, sign := range [2]int{1, -1} {
			r, c := row+sign*d[0], col+sign*d[1]
			for r >= 0 && r < Rows && c >= 0 && c < Cols && b[r][c] == player {
				count++
				r += sign * d[0]
				c += sign * d[1]
			}
		}
		if count >= 4 {
			return true
		}
	}
	return false
}
