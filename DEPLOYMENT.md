# Deployment

The live game runs as two services:

| Part | Host | URL |
|---|---|---|
| Backend (Go) | Render web service | https://connect4-backend-a4kq.onrender.com |
| Frontend (React) | Vercel | https://4inarow-frontend.vercel.app |
| Database | MongoDB Atlas | — |

Both hosts redeploy automatically when `main` is pushed to GitHub.

## Backend on Render

Create a **Web Service** from this repository with:

| Setting | Value |
|---|---|
| Root directory | `backend` |
| Runtime | Go |
| Build command | `go build -o app .` |
| Start command | `./app` |
| Health check path | `/health` |

Environment variables:

| Variable | Required | What it does |
|---|---|---|
| `MONGODB_URI` | for the leaderboard | MongoDB Atlas connection string. Without it the game still works, but results aren't saved and the leaderboard stays empty. |
| `ALLOWED_ORIGINS` | no | Comma-separated sites allowed to open a WebSocket, e.g. `https://4inarow-frontend.vercel.app`. Empty allows any site. |
| `PORT` | no | Set by Render automatically. |

Check it's healthy at `/health`. `"database": true` means MongoDB is connected:

```json
{ "status": "ok", "database": true, "activeGames": 0 }
```

### Cold starts

Render's free plan puts the service to sleep after about 15 minutes without traffic, and the next visitor waits 30–60 seconds while it wakes. The frontend shows a "waking up the server" message during that wait. To keep it awake, point a free uptime monitor (for example UptimeRobot) at `/health` every 10 minutes.

## Frontend on Vercel

Import the repository as a project with:

| Setting | Value |
|---|---|
| Root directory | `frontend` |
| Framework preset | Create React App |
| Build command | `npm run build` |
| Output directory | `build` |

Environment variable:

| Variable | Required | What it does |
|---|---|---|
| `REACT_APP_BACKEND_URL` | no | Backend address, e.g. `https://connect4-backend-a4kq.onrender.com`. Defaults to the live Render backend. The WebSocket address is derived from it. |

Vercel builds with `CI=true`, so any lint warning fails the build. Run `CI=true npm run build` locally before pushing.

## MongoDB Atlas

See [backend/MONGODB_SETUP.md](backend/MONGODB_SETUP.md) to create the cluster and connection string, and [backend/MONGODB_TROUBLESHOOTING.md](backend/MONGODB_TROUBLESHOOTING.md) if the backend can't connect. On Atlas, allow access from anywhere (`0.0.0.0/0`) under **Network Access**, because Render's outgoing addresses change.
