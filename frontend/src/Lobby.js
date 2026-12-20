import { useState } from "react";

const NAME_KEY = "connect4.username";

// Lobby is where a player picks a name and how they want to play.
export default function Lobby({ initialName, error, onStart }) {
  const [name, setName] = useState(() => initialName || localStorage.getItem(NAME_KEY) || "");
  const [localError, setLocalError] = useState("");

  const start = (mode) => {
    const trimmed = name.trim();
    if (trimmed.length < 2 || trimmed.length > 20) {
      setLocalError("Pick a username between 2 and 20 characters.");
      return;
    }
    setLocalError("");
    try {
      localStorage.setItem(NAME_KEY, trimmed);
    } catch {
      // not being able to remember the name is fine
    }
    onStart(trimmed, mode);
  };

  const shownError = localError || error;

  return (
    <section className="card lobby">
      <h2>Ready to play?</h2>
      <p className="muted">
        Drop discs and connect four in a row, across, down or diagonally, before your opponent does.
      </p>

      <form
        onSubmit={(e) => {
          e.preventDefault();
          start("online");
        }}
      >
        <label htmlFor="username">Your name</label>
        <input
          id="username"
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="e.g. Vanshika"
          maxLength={20}
          autoComplete="nickname"
          autoFocus
          aria-invalid={!!shownError}
          aria-describedby={shownError ? "name-error" : undefined}
        />
        {shownError && (
          <p id="name-error" className="error-text" role="alert">
            {shownError}
          </p>
        )}

        <div className="lobby-actions">
          <button type="submit" className="btn primary">
            Play online
          </button>
          <button type="button" className="btn" onClick={() => start("bot")}>
            Play the bot
          </button>
        </div>
      </form>
      <p className="hint">No opponent within 10 seconds? The bot steps in.</p>
    </section>
  );
}
