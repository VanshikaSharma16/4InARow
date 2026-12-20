// Where the Go backend runs. Set REACT_APP_BACKEND_URL to point the app at
// another server, for example http://localhost:8080 when developing.
const DEFAULT_BACKEND_URL = "https://connect4-backend-a4kq.onrender.com";

export const BACKEND_URL = (
  process.env.REACT_APP_BACKEND_URL || DEFAULT_BACKEND_URL
).replace(/\/+$/, "");

export const WS_URL = BACKEND_URL.replace(/^http/, "ws") + "/ws";
