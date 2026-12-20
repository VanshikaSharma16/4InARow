package db

import (
	"context"
	"time"

	"connect4/game"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

// LeaderboardEntry is one player's record.
type LeaderboardEntry struct {
	Player string `bson:"_id" json:"player"`
	Wins   int    `bson:"wins" json:"wins"`
	Games  int    `bson:"games" json:"games"`
}

// LeaderboardSize is how many players the leaderboard returns.
const LeaderboardSize = 10

func games() *mongo.Collection {
	return Client.Database("connect4").Collection("games")
}

// GetLeaderboard returns the players with the most wins. The bot is left out.
func GetLeaderboard() ([]LeaderboardEntry, error) {
	if Client == nil {
		return []LeaderboardEntry{}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Older documents only stored the winner's number, so work the winner's
	// name out from it rather than relying on the winnerName field.
	winnerName := bson.M{"$switch": bson.M{
		"branches": bson.A{
			bson.M{"case": bson.M{"$eq": bson.A{"$winner", game.Player1}}, "then": "$player1"},
			bson.M{"case": bson.M{"$eq": bson.A{"$winner", game.Player2}}, "then": "$player2"},
		},
		"default": nil,
	}}

	pipeline := bson.A{
		bson.M{"$project": bson.M{
			"players":    bson.A{"$player1", "$player2"},
			"winnerName": winnerName,
		}},
		bson.M{"$unwind": "$players"},
		bson.M{"$match": bson.M{"players": bson.M{"$nin": bson.A{game.BotName, nil, ""}}}},
		bson.M{"$group": bson.M{
			"_id":   "$players",
			"games": bson.M{"$sum": 1},
			"wins": bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$eq": bson.A{"$winnerName", "$players"}}, 1, 0,
			}}},
		}},
		bson.M{"$sort": bson.D{{Key: "wins", Value: -1}, {Key: "games", Value: 1}, {Key: "_id", Value: 1}}},
		bson.M{"$limit": LeaderboardSize},
	}

	cursor, err := games().Aggregate(ctx, pipeline)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	results := []LeaderboardEntry{}
	if err := cursor.All(ctx, &results); err != nil {
		return nil, err
	}
	return results, nil
}
