package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"connect4/db"
	"connect4/game"
	"connect4/server"
)

func main() {
	db.ConnectMongo()

	hub := server.NewHub()
	hub.CheckOrigin = originChecker(os.Getenv("ALLOWED_ORIGINS"))
	hub.OnGameOver = func(g game.Game) {
		if err := db.SaveGameResult(g); err != nil {
			log.Printf("saving game %s: %v", g.ID, err)
		}
	}

	mux := http.NewServeMux()
	mux.Handle("/ws", hub)
	mux.HandleFunc("/leaderboard", withCORS(leaderboardHandler))
	mux.HandleFunc("/health", withCORS(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{
			"status":      "ok",
			"database":    db.Client != nil,
			"activeGames": hub.ActiveGames(),
		})
	}))

	port := os.Getenv("PORT") // set by Render; 8080 locally
	if port == "" {
		port = "8080"
	}
	log.Println("Server started on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}

func leaderboardHandler(w http.ResponseWriter, r *http.Request) {
	data, err := db.GetLeaderboard()
	if err != nil {
		log.Println("leaderboard:", err)
		http.Error(w, "Failed to fetch leaderboard", http.StatusInternalServerError)
		return
	}
	writeJSON(w, data)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func withCORS(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		if r.Method == http.MethodOptions {
			return
		}
		handler(w, r)
	}
}

// originChecker allows WebSocket connections only from the comma-separated
// origins in allowed (for example "https://4inarow-frontend.vercel.app").
// An empty list allows every origin.
func originChecker(allowed string) func(*http.Request) bool {
	var origins []string
	for _, o := range strings.Split(allowed, ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, strings.TrimRight(o, "/"))
		}
	}
	if len(origins) == 0 {
		return nil
	}
	return func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		for _, o := range origins {
			if origin == o {
				return true
			}
		}
		return false
	}
}
