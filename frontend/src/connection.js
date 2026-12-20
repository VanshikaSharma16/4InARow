import { WS_URL } from "./config";
import { FATAL_ERRORS } from "./gameState";

const SESSION_KEY = "connect4.session";
const MAX_RETRIES = 6;
const SLOW_AFTER_MS = 3000;

// GameConnection owns the WebSocket. It turns server messages into reducer
// actions, remembers the current game in sessionStorage so a page reload can
// resume it, and reconnects automatically if the connection drops mid-game.
export class GameConnection {
  constructor(dispatch) {
    this.dispatch = dispatch;
    this.ws = null;
    this.retries = 0;
    this.retryTimer = null;
    this.slowTimer = null;
    this.session = loadSession();
  }

  // start joins the online queue (mode "online") or plays the bot (mode "bot").
  start(username, mode) {
    this.clearSession();
    this.retries = 0;
    this.dispatch({ type: "connect", username, mode });
    this.open({ username, mode });
  }

  // resume reconnects to the game saved in this tab, if there is one.
  resume() {
    const s = this.session;
    if (!s) return false;
    this.dispatch({ type: "resume", username: s.username, mode: s.mode });
    this.open({ username: s.username, gameId: s.gameId, token: s.token });
    return true;
  }

  move(column) {
    this.send({ type: "move", column });
  }

  // forfeit gives up the current game; the server replies with game_over.
  forfeit() {
    this.send({ type: "leave" });
  }

  // cancel leaves the queue and returns to the lobby.
  cancel() {
    this.send({ type: "leave" });
    this.close();
    this.clearSession();
    this.dispatch({ type: "lobby" });
  }

  send(msg) {
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(JSON.stringify(msg));
    } else {
      this.dispatch({ type: "toast", text: "Not connected right now. Hang on…" });
    }
  }

  open(params) {
    this.close();
    const query = new URLSearchParams(params).toString();
    const ws = new WebSocket(`${WS_URL}?${query}`);
    this.ws = ws;
    this.slowTimer = setTimeout(() => this.dispatch({ type: "slow" }), SLOW_AFTER_MS);

    ws.onopen = () => {
      clearTimeout(this.slowTimer);
    };

    ws.onmessage = (event) => {
      let msg;
      try {
        msg = JSON.parse(event.data);
      } catch {
        return;
      }
      if (msg.type === "game_started" || msg.type === "reconnected") {
        this.retries = 0;
        this.saveSession({
          username: params.username,
          mode: msg.vsBot ? "bot" : "online",
          gameId: msg.gameId,
          token: msg.token,
        });
      }
      this.dispatch({ type: "message", msg });
      if (msg.type === "game_over" || (msg.type === "error" && FATAL_ERRORS.has(msg.code))) {
        this.clearSession();
        this.close();
      }
    };

    ws.onclose = () => {
      if (this.ws !== ws) return; // replaced or closed on purpose
      this.ws = null;
      clearTimeout(this.slowTimer);

      const s = this.session;
      if (s && this.retries < MAX_RETRIES) {
        this.retries += 1;
        this.dispatch({ type: "socket_lost" });
        const delay = Math.min(1000 * 2 ** (this.retries - 1), 8000);
        this.retryTimer = setTimeout(
          () => this.open({ username: s.username, gameId: s.gameId, token: s.token }),
          delay
        );
        return;
      }
      this.clearSession();
      this.dispatch({
        type: "lobby",
        toast: s
          ? "Couldn't get back into the game."
          : "Couldn't reach the game server. Please try again.",
      });
    };
  }

  // close shuts the socket without triggering a reconnect.
  close() {
    clearTimeout(this.slowTimer);
    clearTimeout(this.retryTimer);
    const ws = this.ws;
    this.ws = null;
    if (ws) {
      ws.onopen = ws.onmessage = ws.onclose = null;
      ws.close();
    }
  }

  saveSession(session) {
    this.session = session;
    try {
      sessionStorage.setItem(SESSION_KEY, JSON.stringify(session));
    } catch {
      // storage can be unavailable (private mode); resuming just won't work
    }
  }

  clearSession() {
    this.session = null;
    try {
      sessionStorage.removeItem(SESSION_KEY);
    } catch {
      // ignore
    }
  }
}

function loadSession() {
  try {
    const s = JSON.parse(sessionStorage.getItem(SESSION_KEY));
    return s && s.gameId && s.token && s.username ? s : null;
  } catch {
    return null;
  }
}
