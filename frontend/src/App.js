import { useEffect, useReducer, useRef, useState } from "react";
import Board from "./Board";
import Leaderboard from "./Leaderboard";
import Lobby from "./Lobby";
import { GameConnection } from "./connection";
import { COLS, initialState, reducer, resultText, statusText } from "./gameState";
import "./App.css";

// useNow re-renders every quarter second while active, for countdowns.
function useNow(active) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!active) return undefined;
    setNow(Date.now());
    const id = setInterval(() => setNow(Date.now()), 250);
    return () => clearInterval(id);
  }, [active]);
  return now;
}

const secondsUntil = (time, now) => Math.max(0, Math.ceil((time - now) / 1000));

export default function App() {
  const [state, dispatch] = useReducer(reducer, initialState);
  const connRef = useRef(null);
  if (connRef.current === null) {
    connRef.current = new GameConnection(dispatch);
  }
  const conn = connRef.current;
  const [confirmLeave, setConfirmLeave] = useState(false);

  // Resume a game this tab was playing before a reload.
  useEffect(() => {
    conn.resume();
    return () => conn.close();
  }, [conn]);

  // Toasts disappear on their own.
  useEffect(() => {
    if (!state.toast) return undefined;
    const id = state.toast.id;
    const timer = setTimeout(() => dispatch({ type: "clear_toast", id }), 3500);
    return () => clearTimeout(timer);
  }, [state.toast]);

  const playing = state.status === "playing";
  const canPlay = playing && state.turn === state.you;

  // Keys 1 to 7 drop a disc in that column.
  useEffect(() => {
    if (!canPlay) return undefined;
    const onKey = (e) => {
      if (e.target instanceof HTMLInputElement) return;
      const col = Number(e.key) - 1;
      if (Number.isInteger(col) && col >= 0 && col < COLS && state.board[0][col] === 0) {
        conn.move(col);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [canPlay, conn, state.board]);

  useEffect(() => {
    if (!playing) setConfirmLeave(false);
  }, [playing]);

  const now = useNow(state.status === "waiting" || state.opponentAwayUntil !== null);
  const inGame = ["playing", "reconnecting", "over"].includes(state.status) && state.you !== 0;
  const opponent = state.you === 1 ? state.player2 : state.player1;

  const playAgain = () => conn.start(state.username, state.vsBot ? "bot" : "online");

  return (
    <div className="app">
      <header className="site-header">
        <div className="logo" aria-hidden="true">
          <span className="disc p1" />
          <span className="disc p2" />
          <span className="disc p1" />
          <span className="disc p2" />
        </div>
        <div>
          <h1>4 in a Row</h1>
          <p className="tagline">Real-time Connect Four. Play a friend online or take on the bot.</p>
        </div>
      </header>

      <main className="layout">
        <div className="play-area">
          {state.status === "idle" && (
            <Lobby
              initialName={state.username}
              error={state.lobbyError}
              onStart={(name, mode) => conn.start(name, mode)}
            />
          )}

          {(state.status === "connecting" || (state.status === "reconnecting" && !inGame)) && (
            <section className="card center" aria-live="polite">
              <div className="spinner" aria-hidden="true" />
              <h2>{state.status === "connecting" ? "Connecting…" : "Reconnecting…"}</h2>
              {state.slowServer && (
                <p className="muted">
                  Waking up the server. It sleeps when nobody is playing, so the first game can
                  take up to a minute to start.
                </p>
              )}
            </section>
          )}

          {state.status === "waiting" && (
            <section className="card center" aria-live="polite">
              <div className="spinner" aria-hidden="true" />
              <h2>Looking for an opponent…</h2>
              <p className="muted">
                {secondsUntil(state.botAt, now) > 0
                  ? `The bot joins in ${secondsUntil(state.botAt, now)}s if nobody else does.`
                  : "The bot is joining…"}
              </p>
              <button type="button" className="btn" onClick={() => conn.cancel()}>
                Cancel
              </button>
            </section>
          )}

          {inGame && (
            <section className="card game" aria-label="Game">
              <div className="players">
                {[1, 2].map((p) => {
                  const name = p === 1 ? state.player1 : state.player2;
                  const active = state.status === "playing" && state.turn === p;
                  return (
                    <div key={p} className={`player ${active ? "active" : ""}`}>
                      <span className={`disc p${p} small`} aria-hidden="true" />
                      <span className="player-name">{name}</span>
                      {p === state.you && <span className="badge">You</span>}
                    </div>
                  );
                })}
              </div>

              <p className={`status-line ${canPlay ? "your-turn" : ""}`} aria-live="polite">
                {statusText(state)}
              </p>

              {state.status === "reconnecting" && (
                <p className="banner warn" role="status">
                  Connection lost. Reconnecting…
                </p>
              )}
              {state.opponentAway && state.status === "playing" && (
                <p className="banner warn" role="status">
                  {opponent} lost connection.
                  {state.opponentAwayUntil !== null &&
                    ` You win if they're not back in ${secondsUntil(state.opponentAwayUntil, now)}s.`}
                </p>
              )}

              <Board
                board={state.board}
                winLine={state.winLine}
                lastMove={state.lastMove}
                canPlay={canPlay}
                you={state.you}
                onDrop={(col) => conn.move(col)}
              />

              {state.status === "over" && <ResultBanner state={state} onPlayAgain={playAgain} onLobby={() => dispatch({ type: "lobby" })} />}

              {playing && (
                <div className="game-actions">
                  <span className="hint">Tip: press 1–7 to drop a disc.</span>
                  {confirmLeave ? (
                    <span className="confirm">
                      Give up this game?
                      <button type="button" className="btn danger small" onClick={() => conn.forfeit()}>
                        Yes, resign
                      </button>
                      <button type="button" className="btn small" onClick={() => setConfirmLeave(false)}>
                        Keep playing
                      </button>
                    </span>
                  ) : (
                    <button type="button" className="link-btn" onClick={() => setConfirmLeave(true)}>
                      Resign
                    </button>
                  )}
                </div>
              )}
            </section>
          )}
        </div>

        <aside className="side">
          <Leaderboard refreshKey={state.leaderboardVersion} highlight={state.username} />
          <section className="card how">
            <h2>How it works</h2>
            <ul>
              <li>Take turns dropping discs into the columns.</li>
              <li>First to line up four, in any direction, wins.</li>
              <li>Lost connection? You have 30 seconds to come back before the game is forfeited.</li>
            </ul>
          </section>
        </aside>
      </main>

      <footer className="site-footer">
        Built by <strong>Vanshika Sharma</strong> with Go, WebSockets and React ·{" "}
        <a href="https://github.com/VanshikaSharma16/4InARow">Source on GitHub</a>
      </footer>

      {state.toast && (
        <div className="toast" role="status" key={state.toast.id}>
          {state.toast.text}
        </div>
      )}
    </div>
  );
}

function ResultBanner({ state, onPlayAgain, onLobby }) {
  const { title, detail, outcome } = resultText(state);
  return (
    <div className={`result ${outcome}`} role="status">
      <div>
        <p className="result-title">{title}</p>
        <p className="result-detail">{detail}</p>
      </div>
      <div className="result-actions">
        <button type="button" className="btn primary" onClick={onPlayAgain}>
          {state.vsBot ? "Play the bot again" : "Find a new opponent"}
        </button>
        <button type="button" className="btn" onClick={onLobby}>
          Back to lobby
        </button>
      </div>
    </div>
  );
}
