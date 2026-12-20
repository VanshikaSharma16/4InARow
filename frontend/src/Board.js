import { useState } from "react";
import { COLS, ROWS } from "./gameState";

const columns = Array.from({ length: COLS }, (_, c) => c);
const rows = Array.from({ length: ROWS }, (_, r) => r);

// Board draws the grid. Each column is one button, so it can be clicked,
// tapped or reached with the keyboard; hovering shows a preview disc.
export default function Board({ board, winLine, lastMove, canPlay, you, onDrop }) {
  const [hoverCol, setHoverCol] = useState(null);
  const winning = new Set(winLine.map((cell) => `${cell.row}-${cell.col}`));

  return (
    <div className="board-wrap">
      <div className="preview-row" aria-hidden="true">
        {columns.map((c) => (
          <span key={c} className="preview-slot">
            {canPlay && hoverCol === c && board[0][c] === 0 && (
              <span className={`disc p${you} preview`} />
            )}
          </span>
        ))}
      </div>

      <div className="board" onMouseLeave={() => setHoverCol(null)}>
        {columns.map((c) => {
          const full = board[0][c] !== 0;
          return (
            <button
              key={c}
              type="button"
              className="column"
              disabled={!canPlay || full}
              onClick={() => onDrop(c)}
              onMouseEnter={() => setHoverCol(c)}
              onFocus={() => setHoverCol(c)}
              aria-label={full ? `Column ${c + 1} is full` : `Drop a disc in column ${c + 1}`}
            >
              {rows.map((r) => {
                const value = board[r][c];
                const classes = ["disc", `p${value}`];
                if (winning.has(`${r}-${c}`)) classes.push("win");
                if (lastMove && lastMove.row === r && lastMove.col === c) classes.push("last");
                return (
                  <span key={r} className="hole">
                    {value !== 0 && (
                      <span
                        key={value}
                        className={classes.join(" ")}
                        style={{ "--fall": r + 1 }}
                      />
                    )}
                  </span>
                );
              })}
            </button>
          );
        })}
      </div>
    </div>
  );
}
