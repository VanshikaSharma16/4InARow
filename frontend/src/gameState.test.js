import { emptyBoard, initialState, reducer, resultText, statusText } from "./gameState";

const message = (state, msg) => reducer(state, { type: "message", msg });

function startedGame({ you = 1, vsBot = false } = {}) {
  let s = reducer(initialState, { type: "connect", username: you === 1 ? "alice" : "bob", mode: "online" });
  s = message(s, {
    type: "game_started",
    gameId: "g1",
    token: "t",
    you,
    player1: "alice",
    player2: vsBot ? "BOT" : "bob",
    vsBot,
  });
  return s;
}

test("connecting then waiting then a game starting", () => {
  let s = reducer(initialState, { type: "connect", username: "alice", mode: "online" });
  expect(s.status).toBe("connecting");
  s = message(s, { type: "waiting", botInSeconds: 10 });
  expect(s.status).toBe("waiting");
  expect(s.botAt).toBeGreaterThan(Date.now());
  s = message(s, { type: "game_started", gameId: "g1", you: 1, player1: "alice", player2: "BOT", vsBot: true });
  expect(s.status).toBe("playing");
  expect(s.vsBot).toBe(true);
  expect(statusText(s)).toBe("Your turn");
});

test("status line names whose turn it is", () => {
  let s = startedGame({ you: 2 });
  expect(statusText(s)).toBe("alice's turn");
  s = message(s, { type: "state", board: emptyBoard(), turn: 2, moves: 1, lastMove: { row: 5, col: 3 } });
  expect(statusText(s)).toBe("Your turn");
  expect(statusText(startedGame({ vsBot: true, you: 1 }))).toBe("Your turn");
});

test("game over shows the right result for each player", () => {
  const over = { type: "game_over", winner: 1, winnerName: "alice", reason: "win", winLine: [{ row: 5, col: 0 }] };
  const alice = message(startedGame({ you: 1 }), over);
  const bob = message(startedGame({ you: 2 }), over);
  expect(alice.status).toBe("over");
  expect(resultText(alice)).toMatchObject({ title: "You win!", outcome: "win" });
  expect(resultText(bob)).toMatchObject({ title: "You lost", outcome: "loss" });
  expect(alice.leaderboardVersion).toBe(1);
});

test("forfeits and draws are described", () => {
  const forfeit = message(startedGame({ you: 2 }), { type: "game_over", winner: 2, reason: "forfeit" });
  expect(resultText(forfeit).detail).toBe("alice left the game.");
  const draw = message(startedGame(), { type: "game_over", winner: 0, reason: "draw" });
  expect(resultText(draw).outcome).toBe("draw");
});

test("opponent disconnect and reconnect toggle the warning", () => {
  let s = message(startedGame(), { type: "opponent_disconnected", seconds: 30 });
  expect(s.opponentAway).toBe(true);
  expect(s.opponentAwayUntil).toBeGreaterThan(Date.now());
  s = message(s, { type: "opponent_reconnected" });
  expect(s.opponentAway).toBe(false);
});

test("a taken username goes back to the lobby with the error", () => {
  const s = message(reducer(initialState, { type: "connect", username: "alice", mode: "online" }), {
    type: "error",
    code: "username_taken",
    error: "Someone called alice is already playing.",
  });
  expect(s.status).toBe("idle");
  expect(s.username).toBe("alice");
  expect(s.lobbyError).toMatch(/already playing/);
});

test("an invalid move only shows a toast", () => {
  const s = message(startedGame(), { type: "error", code: "invalid_move", error: "That column is full" });
  expect(s.status).toBe("playing");
  expect(s.toast.text).toBe("That column is full");
});

test("reconnecting keeps the board", () => {
  let s = startedGame();
  const board = emptyBoard();
  board[5][3] = 1;
  s = message(s, { type: "state", board, turn: 2, moves: 1, lastMove: { row: 5, col: 3 } });
  s = reducer(s, { type: "socket_lost" });
  expect(s.status).toBe("reconnecting");
  s = message(s, { type: "reconnected", gameId: "g1", you: 1, player1: "alice", player2: "bob" });
  expect(s.board[5][3]).toBe(1);
  expect(s.status).toBe("playing");
});
