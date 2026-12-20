import { useCallback, useEffect, useState } from "react";
import { BACKEND_URL } from "./config";

// Leaderboard shows the players with the most wins. It reloads whenever
// refreshKey changes, which App does after every finished game.
export default function Leaderboard({ refreshKey, highlight }) {
  const [rows, setRows] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async (signal) => {
    setLoading(true);
    setError("");
    try {
      const res = await fetch(`${BACKEND_URL}/leaderboard`, { signal });
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      setRows(Array.isArray(data) ? data : []);
    } catch (err) {
      if (err.name === "AbortError") return;
      setError("Couldn't load the leaderboard.");
    }
    setLoading(false);
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    // Give the server a moment to save the game that just finished.
    const timer = setTimeout(() => load(controller.signal), refreshKey ? 600 : 0);
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [refreshKey, load]);

  const me = (highlight || "").toLowerCase();

  return (
    <section className="card leaderboard" aria-labelledby="leaderboard-title">
      <div className="card-head">
        <h2 id="leaderboard-title">Leaderboard</h2>
        <button type="button" className="link-btn" onClick={() => load()} disabled={loading}>
          Refresh
        </button>
      </div>

      {loading && rows.length === 0 && <p className="muted">Loading…</p>}
      {error && <p className="muted">{error}</p>}
      {!loading && !error && rows.length === 0 && (
        <p className="muted">No games yet. Win one to get on the board!</p>
      )}

      {rows.length > 0 && (
        <table>
          <thead>
            <tr>
              <th scope="col">#</th>
              <th scope="col">Player</th>
              <th scope="col" className="num">Wins</th>
              <th scope="col" className="num">Games</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row, i) => (
              <tr key={row.player} className={row.player.toLowerCase() === me ? "me" : undefined}>
                <td>{i + 1}</td>
                <td>{row.player}</td>
                <td className="num">{row.wins}</td>
                <td className="num">{row.games ?? "–"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}
