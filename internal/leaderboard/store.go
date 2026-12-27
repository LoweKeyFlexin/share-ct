package leaderboard

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/LoweKeyFlexin/share-ct/internal/namefilter"
	"github.com/LoweKeyFlexin/share-ct/internal/players"
)

// Only the individual boards can award a crown.
var crownSources = []string{"touch", "pad", "keyboard", "mouse", "other"}

const sourceOther = "other"

// Keep the submitted kind separate from its board so a future split never
// needs to infer hardware from a display label.
func submissionBoard(source string) string {
	switch source {
	case "pencil":
		return sourceOther
	default:
		return source
	}
}

// SourceAll is a BOARD, not a source. A submission always names a supported input; "all"
// asks for all inputs mixed into one ranking, which is the board Aaron wants as the
// default: "I need it to show touch, pad and keyboard all in one." ValidSource stays
// the submit-side gate and does NOT accept it — a score may never arrive sourceless.
const SourceAll = "all"

// ValidBoardSource is the READ side: all sources plus the mixed board.
func ValidBoardSource(s string) bool { return s == SourceAll || ValidSource(s) }

// ValidSource reports whether s is an individual board.
func ValidSource(s string) bool {
	for _, v := range crownSources {
		if v == s {
			return true
		}
	}
	return false
}

// The two board windows.
const (
	WindowAll = "all"
	Window30d = "30d"

	thirtyDays = 30 * 24 * time.Hour
)

// ValidWindow reports whether w is all or 30d.
func ValidWindow(w string) bool { return w == WindowAll || w == Window30d }

// Submission is one row of the submissions table. The ranked fields are the server's
// recompute; the Client* fields keep what the app claimed, for audit only.
type Submission struct {
	ReactionCrownEarned bool // Server-derived receipt; never accepted from a request.
	ID                  int64
	PlayerID            string
	ClientID            string
	Source              string

	BestMs     float64
	AvgMs      float64
	Accuracy   float64
	Score      int
	AttemptsMs []float64
	Misfires   int

	ClientBestMs   float64
	ClientAvgMs    float64
	ClientAccuracy float64
	ClientScore    int

	AppBuild    string
	Platform    string
	DeviceModel string // "" is stored as NULL
	DeviceLabel string
	CreatedAt   int64
}

// Store reads and writes the submissions table.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// NewStore wraps the shared connection; now stamps created_at and bounds the 30d window.
func NewStore(db *sql.DB, now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{db: db, now: now}
}

// Insert stores sub unless the player already submitted this client_id, in which case
// sub takes the existing row's id, source and created_at and created is false: a retried
// submission is idempotent. Either way the player's last_seen_at is bumped. Everything
// runs on the transaction, because the pool holds exactly one connection.
func (s *Store) Insert(ctx context.Context, sub *Submission) (created bool, err error) {
	attempts, err := json.Marshal(sub.AttemptsMs)
	if err != nil {
		return false, err
	}
	now := s.now().Unix()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	kind := sub.Source
	sub.Source = submissionBoard(kind)
	var inputKind any
	if kind != sub.Source {
		inputKind = kind
	}
	const insert = `INSERT INTO submissions (
	    player_id, client_id, source, best_ms, avg_ms, accuracy, score, attempts_ms, misfires,
	    client_best_ms, client_avg_ms, client_accuracy, client_score,
	    app_build, platform, device_model, device_label, created_at, input_kind)
	  VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	  ON CONFLICT (player_id, client_id) DO NOTHING`
	res, err := tx.ExecContext(ctx, insert,
		sub.PlayerID, sub.ClientID, sub.Source, sub.BestMs, sub.AvgMs, sub.Accuracy, sub.Score, string(attempts), sub.Misfires,
		sub.ClientBestMs, sub.ClientAvgMs, sub.ClientAccuracy, sub.ClientScore,
		sub.AppBuild, sub.Platform, nullable(sub.DeviceModel), nullable(sub.DeviceLabel), now, inputKind)
	if err != nil {
		return false, fmt.Errorf("insert submission: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if n == 1 {
		id, err := res.LastInsertId()
		if err != nil {
			return false, err
		}
		sub.ID, sub.CreatedAt, created = id, now, true
	} else {
		const existing = `SELECT id, source, created_at, source_crown_earned FROM submissions WHERE player_id = ? AND client_id = ?`
		row := tx.QueryRowContext(ctx, existing, sub.PlayerID, sub.ClientID)
		if err := row.Scan(&sub.ID, &sub.Source, &sub.CreatedAt, &sub.ReactionCrownEarned); err != nil {
			return false, fmt.Errorf("select existing submission: %w", err)
		}
	}
	// Certify the authenticated player's actual current source standing under
	// the SAME transaction that admits this score. The ordinary all-time held
	// rank is a different board. A retained true bit survives a lost-response
	// retry after the player is overtaken; no names or short suffixes identify them.
	if !sub.ReactionCrownEarned {
		// A later accepted run can restore an award whose client was terminated
		// before its deferred local ownership write. It is the authenticated
		// account's retained achievement, not a fresh claim on the current rank.
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM submissions WHERE player_id = ? AND source = ? AND source_crown_earned = 1)`, sub.PlayerID, sub.Source).Scan(&sub.ReactionCrownEarned); err != nil {
			return false, fmt.Errorf("read retained reaction leader: %w", err)
		}
	}
	if !sub.ReactionCrownEarned {
		q := `WITH best AS (` + bestPerPlayer(SortFastest, sub.Source) + `)
		  SELECT b.player_id FROM best b WHERE b.rn = 1
		  ORDER BY ` + orderBy(SortFastest, "b.") + ` LIMIT 1`
		var winner string
		err := tx.QueryRowContext(ctx, q, sub.Source, now-int64(thirtyDays/time.Second)).Scan(&winner)
		if err != nil && err != sql.ErrNoRows {
			return false, fmt.Errorf("verify monthly reaction leader: %w", err)
		}
		if err == nil && winner == sub.PlayerID {
			sub.ReactionCrownEarned = true
		}
	}
	if sub.ReactionCrownEarned {
		if _, err := tx.ExecContext(ctx, `UPDATE submissions SET source_crown_earned = 1 WHERE id = ? AND player_id = ?`, sub.ID, sub.PlayerID); err != nil {
			return false, fmt.Errorf("carry reaction leader receipt: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE players SET last_seen_at = ? WHERE id = ?`, now, sub.PlayerID); err != nil {
		return false, fmt.Errorf("touch player: %w", err)
	}
	return created, tx.Commit()
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// The Reaction board has one order: the fastest single attempt (Aaron, 2026-11-17: the
// fastest time wins; the score metric is removed from global and local boards). SortScore
// stays a valid parameter only so older app builds that still ask for it keep working: it
// is served in the fastest order.
const (
	SortFastest = "fastest"
	SortScore   = "score"
)

// ValidSort reports whether s is fastest or score (the latter kept for older clients).
func ValidSort(s string) bool { return s == SortFastest || s == SortScore }

// orderBy is the ORDER BY list over the columns of alias (a table alias with its dot, or ""
// for bare columns). Every sort ranks by best_ms; an exact tie goes to the earlier
// created_at, then id. The score never breaks a tie.
func orderBy(_ string, alias string) string {
	return alias + "best_ms ASC, " + alias + "created_at ASC, " + alias + "id ASC"
}

// Entry is one board row (design brief §D, M1 delta §1). DeviceLabel and CreatedAt are
// the winning submission's, not the player's latest: the row says which pad set the
// score, and when.
type Entry struct {
	Rank        int     `json:"rank"`
	PlayerRef   string  `json:"player_ref"`
	PlayerShort string  `json:"player_short"`
	DisplayName string  `json:"display_name"`
	Score       int     `json:"score"`
	BestMs      float64 `json:"best_ms"`
	AvgMs       float64 `json:"avg_ms"`
	Accuracy    float64 `json:"accuracy"`
	Tier        string  `json:"tier"`
	Platform    string  `json:"platform"`
	DeviceLabel string  `json:"device_label"`
	CreatedAt   string  `json:"created_at"` // RFC 3339, UTC

	// Source is which input produced THIS row. On a single-source board it repeats the
	// board's own source; on the mixed board it is the only thing that says which input
	// the time was set on, so it is always sent rather than only when it varies.
	Source string `json:"source"`

	// AttemptsMs is the run behind the row — every reaction in the trial, in the order
	// they happened. Already stored (attempts_ms TEXT NOT NULL) because the server
	// recomputes the score from it; it was simply never returned. Aaron: "it still
	// doesn't tell me every attempt on their scores."
	AttemptsMs []float64 `json:"attempts_ms"`
	Misfires   int       `json:"misfires"`

	// Avatar is the player's CURRENT board avatar descriptor (controller-tester-fgc#7853),
	// not the one they had when this score was set, and null when they have none. Always
	// sent, so a reader can tell "no avatar" from an older server.
	Avatar *string `json:"avatar"`
}

// backingThresholdMs and backingWithinMs are the SQL spellings of the Go constants, built
// from them at init rather than typed twice: 13.5 frames and 3.0 frames in milliseconds. A
// hand-written 225.0 here would be a second source of truth for a number Aaron ruled once.
var (
	backingThresholdMs = strconv.FormatFloat(BackingThresholdFrames*FrameMs, 'f', -1, 64)
	backingWithinMs    = strconv.FormatFloat(BackingWithinFrames*FrameMs, 'f', -1, 64)
	backingSinceUnix   = strconv.FormatInt(BackingSinceUnix, 10)
)

// qualifiedSQL keeps a run off a RANKED board unless its fastest attempt is backed up —
// app issue #6564, ruled 2026-09-18 after a single anticipation took #1 with 10.1f
// standing on a trial of 17.6f and 17.7f.
//
// The rule is leaderboard.Qualifies, expressed in SQL so it applies to EVERY EXISTING ROW
// at read time rather than to new submissions only. Nothing is deleted and no column is
// added: a run that stops ranking still exists, still belongs to the player, and comes
// back if this predicate is ever relaxed. Dethroning by filter is reversible; dethroning
// by DELETE is not.
//
// best_ms is the server's own recompute and is validated at insert to equal
// min(attempts_ms), so it IS the fastest attempt and needs no second pass here.
//
// ORDER BY ... LIMIT 1 OFFSET 1 rather than "the smallest value greater than the min":
// two attempts at the identical time are a legitimate and perfectly backed-up pair, and
// a strict > would throw exactly that case away.
//
// A trial with one landed attempt yields NO ROW from the subquery, so the comparison is
// NULL and the run does not qualify. That is the wanted answer — a lone fast attempt has
// nothing behind it — and it is why this is written as a positive test rather than as a
// NOT of a disqualifying one, which NULL would have made true.
var qualifiedSQL = `(
	  s.created_at < ` + backingSinceUnix + `
	  OR s.best_ms >= ` + backingThresholdMs + `
	  OR (SELECT je.value FROM json_each(s.attempts_ms) je ORDER BY je.value LIMIT 1 OFFSET 1)
	     <= s.best_ms + ` + backingWithinMs + `
	)`

// bestPerPlayer numbers each player's submissions on one source from best to worst in
// sort's order; row 1 is the one the board shows. The same order ranks the board itself,
// so the row shown is the row the ranking is about: under fastest a player's slower,
// higher-scoring trial is not their entry, and neither is its pad.
func bestPerPlayer(sort, source string) string {
	where := "s.source = ? AND s.created_at >= ? AND " + qualifiedSQL
	if source == SourceAll {
		// The mixed board ranks a player's best across all inputs, so the partition
		// stays per-player and only the filter widens. A player appears once, with whichever
		// input produced the row the metric selects — which is why the row carries its own
		// source: on this board the input is data, not a heading.
		where = "s.created_at >= ? AND " + qualifiedSQL
	}
	return `
	SELECT s.id, s.player_id, s.score, s.best_ms, s.avg_ms, s.accuracy, s.platform, s.device_label,
	       s.created_at, s.source, s.attempts_ms, s.misfires,
	       ROW_NUMBER() OVER (PARTITION BY s.player_id ORDER BY ` + orderBy(sort, "s.") + `) AS rn
	FROM submissions s
	WHERE ` + where
}

// Recent is the newest submissions, newest first — a feed of activity rather than a ranking.
// An empty source mixes every input; a named source is filtered in SQL BEFORE LIMIT so a busy
// touch feed cannot crowd pad or keyboard out of their own 50-run client views. It is
// deliberately NOT one row per player: the board collapses a player to their best, so a
// session of five trials shows as one line and the page looks static. Aaron: "I submitted
// more than one Touch score today and it's just showing my single attempt."
//
// Rank here is position in the feed, which is chronological, not a standing.
func (s *Store) Recent(ctx context.Context, source string, limit int) ([]Entry, error) {
	q := `
	  SELECT s.player_id, p.player_ref, p.display_name, s.score, s.best_ms, s.avg_ms, s.accuracy, s.platform,
	         s.device_label, s.created_at, s.source, s.attempts_ms, s.misfires, COALESCE(p.avatar_complete,p.avatar)
	  FROM submissions s JOIN players p ON p.id = s.player_id`
	args := []any{limit}
	if source != "" {
		q += ` WHERE s.source = ?`
		args = []any{source, limit}
	}
	q += `
	  ORDER BY s.created_at DESC, s.id DESC
	  LIMIT ?`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("recent: %w", err)
	}
	defer rows.Close()
	entries := []Entry{}
	for rows.Next() {
		var e Entry
		var playerID string
		var label sql.NullString
		var created int64
		var attempts string
		var avatar sql.NullString
		if err := rows.Scan(&playerID, &e.PlayerRef, &e.DisplayName, &e.Score, &e.BestMs, &e.AvgMs, &e.Accuracy,
			&e.Platform, &label, &created, &e.Source, &attempts, &e.Misfires, &avatar); err != nil {
			return nil, err
		}
		e.Avatar = players.StoredAvatar(avatar)
		e.Rank = len(entries) + 1
		e.PlayerShort = players.Short(playerID)
		// The empty stored name is the anonymous sentinel: a player who never named
		// themselves. It must never reach a reader as an empty string, and Display is
		// the single place that word is chosen.
		e.DisplayName = players.Display(e.DisplayName)
		// THE TIME LADDER ALONE. e.Rank here is a position in a chronological feed, not a
		// standing, so TierNameForRow must never be called with it — that would paint
		// LEGEND on the three newest submissions whatever their times (the app's #6447).
		e.Tier = TierName(e.BestMs)
		e.DeviceLabel = displayDeviceLabel(e.Source, label.String)
		e.CreatedAt = time.Unix(created, 0).UTC().Format(time.RFC3339)
		e.AttemptsMs = []float64{}
		if attempts != "" {
			var parsed []float64
			if err := json.Unmarshal([]byte(attempts), &parsed); err == nil {
				e.AttemptsMs = parsed
			}
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// Board is the top limit players on source within window, one row per player, in
// sort's order. An unknown sort is an error, never a fallback.
func (s *Store) Board(ctx context.Context, source, window, sort string, limit int) ([]Entry, error) {
	if !ValidSort(sort) {
		return nil, fmt.Errorf("board: unknown sort %q", sort)
	}
	if !ValidBoardSource(source) {
		return nil, fmt.Errorf("board: unknown source %q", source)
	}
	q := `WITH best AS (` + bestPerPlayer(sort, source) + `)
	  SELECT b.player_id, p.player_ref, p.display_name, b.score, b.best_ms, b.avg_ms, b.accuracy, b.platform,
	         b.device_label, b.created_at, b.source, b.attempts_ms, b.misfires, COALESCE(p.avatar_complete,p.avatar)
	  FROM best b JOIN players p ON p.id = b.player_id
	  WHERE b.rn = 1
	  ORDER BY ` + orderBy(sort, "b.") + `
	  LIMIT ?`
	args := []any{source, s.since(window), limit}
	if source == SourceAll {
		args = []any{s.since(window), limit} // the mixed board has no source placeholder
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("board: %w", err)
	}
	defer rows.Close()
	entries := []Entry{} // never nil: the app decodes [] with no special case
	for rows.Next() {
		var e Entry
		var playerID string
		var label sql.NullString // "" was stored as NULL
		var created int64
		var attempts string
		var avatar sql.NullString
		if err := rows.Scan(&playerID, &e.PlayerRef, &e.DisplayName, &e.Score, &e.BestMs, &e.AvgMs, &e.Accuracy, &e.Platform,
			&label, &created, &e.Source, &attempts, &e.Misfires, &avatar); err != nil {
			return nil, err
		}
		e.Avatar = players.StoredAvatar(avatar)
		e.Rank = len(entries) + 1
		e.PlayerShort = players.Short(playerID)
		// The empty stored name is the anonymous sentinel: a player who never named
		// themselves. It must never reach a reader as an empty string, and Display is
		// the single place that word is chosen.
		e.DisplayName = players.Display(e.DisplayName)
		e.Tier = TierNameForRow(e.BestMs, e.Rank)
		e.DeviceLabel = displayDeviceLabel(e.Source, label.String)
		e.CreatedAt = time.Unix(created, 0).UTC().Format(time.RFC3339)
		// attempts_ms is stored as the JSON array the client sent and the score was
		// recomputed from. A row whose attempts cannot be parsed still ranks - the score
		// is the server's own - so this degrades to an empty list rather than dropping
		// the player off the board.
		e.AttemptsMs = []float64{}
		if attempts != "" {
			var parsed []float64
			if err := json.Unmarshal([]byte(attempts), &parsed); err == nil {
				e.AttemptsMs = parsed
			}
		}
		entries = append(entries, e)
	}
	return entries, rows.Err()
}

// BoardPlayerCount is the complete matching population before the row limit.
// The same best-per-player query keeps source/window/eligibility aligned with ranking.
func (s *Store) BoardPlayerCount(ctx context.Context, source, window string) (int, error) {
	if !ValidBoardSource(source) {
		return 0, fmt.Errorf("board: unknown source %q", source)
	}
	q := `WITH best AS (` + bestPerPlayer(SortFastest, source) + `)
        SELECT count(*) FROM best b JOIN players p ON p.id=b.player_id WHERE b.rn=1`
	args := []any{source, s.since(window)}
	if source == SourceAll {
		args = []any{s.since(window)}
	}
	var count int
	err := s.db.QueryRowContext(ctx, q, args...).Scan(&count)
	return count, err
}

// since is the created_at floor for a window.
func (s *Store) since(window string) int64 {
	if window == Window30d {
		return s.now().Add(-thirtyDays).Unix()
	}
	return 0
}

// Rank is the player's position on source's all-time board in the default (fastest)
// order, and the board's size; rank is 0 when the player has no submission there. It is
// what POST /v1/scores answers, so it has to agree with a bare GET /v1/board.
func (s *Store) Rank(ctx context.Context, source, playerID string) (rank, size int, err error) {
	q := `WITH best AS (` + bestPerPlayer(SortFastest, "") + `),
	  top AS (SELECT player_id, ROW_NUMBER() OVER (ORDER BY ` + orderBy(SortFastest, "") + `) AS pos
	          FROM best WHERE rn = 1)
	  SELECT (SELECT count(*) FROM top), COALESCE((SELECT pos FROM top WHERE player_id = ?), 0)`
	if err := s.db.QueryRowContext(ctx, q, source, 0, playerID).Scan(&size, &rank); err != nil {
		return 0, 0, fmt.Errorf("rank: %w", err)
	}
	return rank, size, nil
}

// Bests is a player's best submission per source and their submission count; it
// backs GET /v1/players/{id}.
func (s *Store) Bests(ctx context.Context, playerID string) (players.Bests, int, error) {
	q := `WITH best AS (
	    SELECT s.source, s.score, s.best_ms, s.avg_ms, s.accuracy, s.platform, s.created_at,
	           ROW_NUMBER() OVER (PARTITION BY source
	                              ORDER BY s.best_ms ASC, s.created_at ASC, s.id ASC) AS rn
	    FROM submissions s WHERE player_id = ? AND ` + qualifiedSQL + `)
	  SELECT source, score, best_ms, avg_ms, accuracy, platform, created_at FROM best WHERE rn = 1`
	var b players.Bests
	if err := s.eachRow(ctx, q, []any{playerID}, func(rows *sql.Rows) error {
		var source string
		var sum players.ScoreSummary
		if err := rows.Scan(&source, &sum.Score, &sum.BestMs, &sum.AvgMs, &sum.Accuracy, &sum.Platform, &sum.CreatedAt); err != nil {
			return err
		}
		// The time ladder alone: a player summary has no standing to read.
		sum.Tier = TierName(sum.BestMs)
		b.Set(source, &sum)
		return nil
	}); err != nil {
		return players.Bests{}, 0, fmt.Errorf("bests: %w", err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM submissions WHERE player_id = ?`, playerID).Scan(&n); err != nil {
		return players.Bests{}, 0, fmt.Errorf("count submissions: %w", err)
	}
	return b, n, nil
}

// eachRow runs q and calls fn per row, closing the rows before returning so the single
// connection is free for the next statement.
func (s *Store) eachRow(ctx context.Context, q string, args []any, fn func(*sql.Rows) error) error {
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Older iOS builds used the CoreMIDI USB name. Keep submitted rows intact.
func displayDeviceLabel(source, label string) string {
	if source == sourceOther && (strings.EqualFold(label, "DONNER N25 · MIDI") || strings.EqualFold(label, "DONNER N-25 · MIDI")) {
		return "Donner N-25 Mini MIDI Keyboard"
	}
	return namefilter.DisplayDevice(label)
}
