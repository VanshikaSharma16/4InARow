package db

import (
	"context"
	"time"

	"connect4/game"

	"go.mongodb.org/mongo-driver/bson"
)

// SaveGameResult stores a finished game, including draws and forfeits.
// It does nothing when MongoDB isn't connected.
func SaveGameResult(g game.Game) error {
	if Client == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := games().InsertOne(ctx, bson.M{
		"gameId":     g.ID,
		"player1":    g.Player1,
		"player2":    g.Player2,
		"winner":     g.Winner,
		"winnerName": g.WinnerName(),
		"reason":     g.Reason,
		"isDraw":     g.Reason == game.ReasonDraw,
		"vsBot":      g.VsBot(),
		"moves":      g.Moves,
		"createdAt":  time.Now(),
	})
	return err
}
