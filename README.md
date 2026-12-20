# 4 in a Row

[![CI](https://github.com/VanshikaSharma16/4InARow/actions/workflows/ci.yml/badge.svg)](https://github.com/VanshikaSharma16/4InARow/actions/workflows/ci.yml)

Real-time multiplayer Connect Four. Play another person online, or take on a bot that searches seven moves ahead. The backend is written in Go and talks to the React frontend over WebSockets.

**▶ Play it: [4inarow-frontend.vercel.app](https://4inarow-frontend.vercel.app)**
(The free backend sleeps when idle, so the first game can take up to a minute to start.)

## Features

- **Online matchmaking.** Players are paired as they join. If nobody turns up within 10 seconds, the bot steps in.
- **A strong bot.** It uses minimax search with alpha-beta pruning (details below), and it never misses a win or a block.
- **Reconnecting.** If your connection drops, or you reload the page, you're put back into your game automatically. Each player gets a secret reconnect token, so nobody else can take your seat. If you're gone for more than 30 seconds, you forfeit.
- **Leaderboard.** Wins and games played, saved in MongoDB. The bot is left out.
- **Polished board.** Discs drop in with animation, the winning four are highlighted, a preview disc follows your mouse, keys 1–7 drop a disc, and the layout works on phones.

## How it works

```
React app ── WebSocket /ws ──▶ Hub (Go) ──▶ game rules + bot
    │                           │
    └──── GET /leaderboard ─────┴──▶ MongoDB (finished games)
```

**Concurrency.** Every connection runs on its own goroutines, but all shared state, meaning the matchmaking queue and every live game, lives in one `Hub` guarded by a mutex. Gorilla WebSocket allows only one writer per connection, so each player has a single writer goroutine fed by a buffered channel, and a slow client is dropped instead of stalling everyone else. The test suite runs 50 games at once under Go's race detector.

**The bot** ([`backend/game/bot.go`](backend/game/bot.go)) uses *negamax*, a compact form of minimax: a position's score for one player is the negative of its score for the other. It searches 7 moves deep, and alpha-beta pruning skips lines the opponent would never allow. Trying centre columns first makes that pruning far more effective. When the search stops, the position is scored by counting open lines of two and three for each side, plus control of the centre column. A move takes a few milliseconds.

**Message protocol.** The client connects to `/ws?username=…&mode=online|bot` (or `&gameId=…&token=…` to reconnect) and sends `{"type":"move","column":3}` or `{"type":"leave"}`. The server sends:

| Message | When |
|---|---|
| `waiting` | queued for an opponent, with `botInSeconds` |
| `game_started` / `reconnected` | game ID, your reconnect token, which player you are |
| `state` | board, whose turn, last move |
| `opponent_disconnected` / `opponent_reconnected` | the other player dropped or came back |
| `game_over` | winner, reason (`win`, `draw` or `forfeit`) and the winning cells |
| `error` | a code and a readable message |

## Project structure

```
backend/
  main.go            HTTP routes: /ws, /leaderboard, /health
  game/              rules, win and draw detection, minimax bot (no networking)
  server/            Hub: matchmaking, live games, reconnects, forfeits
  db/                MongoDB: saving results, leaderboard query
frontend/src/
  App.js             screens: lobby, waiting, game, result
  Board.js           the board and its animations
  connection.js      WebSocket client with automatic reconnect
  gameState.js       state reducer for server messages (unit tested)
  Leaderboard.js     leaderboard table
```

## Run it locally

You need Go 1.25+ and Node.js 20+.

```bash
# Backend on http://localhost:8080
cd backend
go run .
```

MongoDB is optional. Without `MONGODB_URI` the game works but results aren't saved. See [backend/MONGODB_SETUP.md](backend/MONGODB_SETUP.md).

```bash
# Frontend on http://localhost:3000, pointed at the local backend
cd frontend
npm install
REACT_APP_BACKEND_URL=http://localhost:8080 npm start
```

To play online against yourself, open the game in two browser windows with different names.

## Tests

```bash
cd backend && go test -race ./...      # rules, bot, and server tests with real WebSocket clients
cd frontend && npm test                # client state tests
```

GitHub Actions runs both on every push and pull request.

## Deployment

The backend runs on Render and the frontend on Vercel; see [DEPLOYMENT.md](DEPLOYMENT.md).

---

Built by [Vanshika Sharma](https://github.com/VanshikaSharma16).
