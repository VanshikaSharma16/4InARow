// The game's client-side state and how each server message changes it.
// Kept free of React and WebSockets so it can be unit tested on its own.

export const ROWS = 6;
export const COLS = 7;

export const emptyBoard = () =>
  Array.from({ length: ROWS }, () => Array(COLS).fill(0));

// Errors that end the session and send the player back to the lobby.
const LOBBY_ERRORS = new Set(["invalid_name", "username_taken"]);
const SESSION_ERRORS = new Set(["game_not_found", "bad_token", "replaced"]);
export const FATAL_ERRORS = new Set([...LOBBY_ERRORS, ...SESSION_ERRORS]);

export const initialState = {
  // idle | connecting | waiting | playing | reconnecting | over
  status: "idle",
  username: "",
  mode: "online",
  gameId: "",
  you: 0,
  player1: "",
  player2: "",
  vsBot: false,
  board: emptyBoard(),
  turn: 1,
  moves: 0,
  lastMove: null,
  winLine: [],
  winner: 0,
  winnerName: "",
  reason: "",
  botAt: null,
  opponentAway: false,
  opponentAwayUntil: null,
  slowServer: false,
  lobbyError: "",
  toast: null,
  leaderboardVersion: 0,
};

function lobby(state, extra = {}) {
  return {
    ...initialState,
    username: state.username,
    mode: state.mode,
    leaderboardVersion: state.leaderboardVersion,
    ...extra,
  };
}

const toast = (text) => ({ text, id: Date.now() + Math.random() });

export function reducer(state, action) {
  switch (action.type) {
    case "connect":
      return lobby(state, {
        status: "connecting",
        username: action.username,
        mode: action.mode,
      });
    case "resume":
      return {
        ...state,
        status: "reconnecting",
        username: action.username ?? state.username,
        mode: action.mode ?? state.mode,
      };
    case "socket_lost":
      return { ...state, status: "reconnecting" };
    case "slow":
      return state.status === "connecting" || state.status === "reconnecting"
        ? { ...state, slowServer: true }
        : state;
    case "lobby":
      return lobby(state, {
        toast: action.toast ? toast(action.toast) : null,
      });
    case "toast":
      return { ...state, toast: toast(action.text) };
    case "clear_toast":
      return state.toast && state.toast.id === action.id
        ? { ...state, toast: null }
        : state;
    case "message":
      return applyMessage(state, action.msg);
    default:
      return state;
  }
}

export function applyMessage(state, msg) {
  switch (msg.type) {
    case "waiting":
      return {
        ...state,
        status: "waiting",
        slowServer: false,
        botAt: Date.now() + (msg.botInSeconds || 0) * 1000,
      };

    case "game_started":
    case "reconnected": {
      const fresh = msg.type === "game_started";
      return {
        ...state,
        status: "playing",
        slowServer: false,
        botAt: null,
        gameId: msg.gameId,
        you: msg.you,
        player1: msg.player1,
        player2: msg.player2,
        vsBot: !!msg.vsBot,
        opponentAway: !!msg.opponentAway,
        opponentAwayUntil: null,
        board: fresh ? emptyBoard() : state.board,
        lastMove: fresh ? null : state.lastMove,
        winLine: [],
        moves: fresh ? 0 : state.moves,
        turn: fresh ? 1 : state.turn,
      };
    }

    case "state":
      return {
        ...state,
        board: msg.board,
        turn: msg.turn,
        moves: msg.moves,
        lastMove: msg.lastMove,
        winLine: msg.winLine || [],
      };

    case "game_over":
      return {
        ...state,
        status: "over",
        board: msg.board || state.board,
        winLine: msg.winLine || [],
        winner: msg.winner,
        winnerName: msg.winnerName || "",
        reason: msg.reason,
        opponentAway: false,
        opponentAwayUntil: null,
        leaderboardVersion: state.leaderboardVersion + 1,
      };

    case "opponent_disconnected":
      return {
        ...state,
        opponentAway: true,
        opponentAwayUntil: Date.now() + (msg.seconds || 0) * 1000,
      };

    case "opponent_reconnected":
      return { ...state, opponentAway: false, opponentAwayUntil: null };

    case "error":
      if (LOBBY_ERRORS.has(msg.code)) {
        return lobby(state, { lobbyError: msg.error });
      }
      if (SESSION_ERRORS.has(msg.code)) {
        return lobby(state, { toast: toast(msg.error) });
      }
      return { ...state, toast: toast(msg.error) };

    default:
      return state;
  }
}

// What the player should see in the status line.
export function statusText(state) {
  const opponent = state.you === 1 ? state.player2 : state.player1;
  switch (state.status) {
    case "connecting":
      return "Connecting…";
    case "reconnecting":
      return "Reconnecting…";
    case "waiting":
      return "Looking for an opponent…";
    case "playing":
      if (state.turn === state.you) return "Your turn";
      return state.vsBot ? "The bot is thinking…" : `${opponent}'s turn`;
    case "over":
      return resultText(state).title;
    default:
      return "";
  }
}

// The result banner shown when a game ends.
export function resultText(state) {
  const opponent = state.you === 1 ? state.player2 : state.player1;
  if (state.reason === "draw") {
    return { title: "It's a draw", detail: "The board is full.", outcome: "draw" };
  }
  const youWon = state.winner === state.you;
  if (state.reason === "forfeit") {
    return youWon
      ? { title: "You win!", detail: `${opponent} left the game.`, outcome: "win" }
      : { title: "You lost", detail: "You left the game.", outcome: "loss" };
  }
  return youWon
    ? { title: "You win!", detail: "Four in a row. Nicely played.", outcome: "win" }
    : {
        title: "You lost",
        detail: state.vsBot ? "The bot got four in a row." : `${opponent} got four in a row.`,
        outcome: "loss",
      };
}
