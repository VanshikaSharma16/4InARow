package game

// The bot uses minimax search with alpha-beta pruning, written in the
// "negamax" form: a position's score for the player to move is the negative of
// its score for the opponent. It looks BotDepth moves ahead and, at the end of
// that horizon, scores the board with a heuristic that rewards open lines of
// two and three and control of the centre column.

// BotDepth is how many moves ahead the bot searches. 7 plays strongly and
// still answers in a few milliseconds.
var BotDepth = 7

const (
	winScore = 1_000_000
	infinity = 1 << 30
)

// moveOrder tries centre columns first: they are usually the strongest
// moves, so alpha-beta finds good bounds early and prunes more.
var moveOrder = [Cols]int{3, 2, 4, 1, 5, 0, 6}

// BotMove returns the column the bot (playing as player) chooses on board,
// or -1 if the board is full.
func BotMove(board Board, player int) int {
	best, bestScore := -1, -infinity
	alpha, beta := -infinity, infinity

	for _, col := range moveOrder {
		row := board.Drop(col, player)
		if row < 0 {
			continue
		}
		var score int
		if board.connectsFour(row, col) {
			score = winScore + BotDepth
		} else {
			score = -negamax(&board, BotDepth-1, -beta, -alpha, Opponent(player))
		}
		board[row][col] = Empty

		if score > bestScore {
			best, bestScore = col, score
		}
		if score > alpha {
			alpha = score
		}
	}
	return best
}

// negamax returns the score of board for player, who is about to move.
func negamax(board *Board, depth, alpha, beta, player int) int {
	if depth == 0 {
		return evaluate(board, player)
	}

	best := -infinity
	for _, col := range moveOrder {
		row := board.Drop(col, player)
		if row < 0 {
			continue
		}
		var score int
		if board.connectsFour(row, col) {
			// Winning sooner (more depth left) scores higher.
			score = winScore + depth
		} else {
			score = -negamax(board, depth-1, -beta, -alpha, Opponent(player))
		}
		board[row][col] = Empty

		if score > best {
			best = score
		}
		if score > alpha {
			alpha = score
		}
		if alpha >= beta {
			break // the opponent will never allow this line
		}
	}

	if best == -infinity {
		return 0 // no legal moves: the board is full, a draw
	}
	return best
}

// evaluate scores a position that isn't decided yet, from player's point of view.
func evaluate(board *Board, player int) int {
	opponent := Opponent(player)
	score := 0

	centre := Cols / 2
	for row := 0; row < Rows; row++ {
		switch board[row][centre] {
		case player:
			score += 3
		case opponent:
			score -= 3
		}
	}

	for row := 0; row < Rows; row++ {
		for col := 0; col < Cols; col++ {
			for _, d := range directions {
				endRow, endCol := row+3*d[0], col+3*d[1]
				if endRow < 0 || endRow >= Rows || endCol < 0 || endCol >= Cols {
					continue
				}
				mine, theirs := 0, 0
				for i := 0; i < 4; i++ {
					switch board[row+i*d[0]][col+i*d[1]] {
					case player:
						mine++
					case opponent:
						theirs++
					}
				}
				score += scoreWindow(mine, theirs)
			}
		}
	}
	return score
}

// scoreWindow scores one line of four cells. A line holding discs of both
// players can never be completed, so it is worth nothing.
func scoreWindow(mine, theirs int) int {
	switch {
	case theirs == 0 && mine == 3:
		return 5
	case theirs == 0 && mine == 2:
		return 2
	case mine == 0 && theirs == 3:
		return -4
	case mine == 0 && theirs == 2:
		return -1
	}
	return 0
}
