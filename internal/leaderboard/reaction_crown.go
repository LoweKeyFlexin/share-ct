package leaderboard

import (
	"context"
	"database/sql"
	"time"
)

// ReactionCrownReceipt is private to the authenticated board reader. It identifies
// an already-held submission, never creates a run or exposes private player IDs.
type ReactionCrownReceipt struct {
	SubmissionID int64  `json:"submission_id"`
	ClientID     string `json:"client_id"`
}

// ReactionCrowns verifies each input independently inside one consistent snapshot.
// Preserve the original unscoped receipt for legacy clients. It cannot prove which
// input earned an award because old clients carried it across input sources.
func (s *Store) ReactionCrowns(ctx context.Context, playerID string) (map[string]ReactionCrownReceipt, *ReactionCrownReceipt, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	var old ReactionCrownReceipt
	var legacy *ReactionCrownReceipt
	err = tx.QueryRowContext(ctx, `SELECT id,client_id FROM submissions WHERE player_id=? AND reaction_crown_earned=1 ORDER BY id LIMIT 1`, playerID).Scan(&old.SubmissionID, &old.ClientID)
	if err == nil {
		legacy = &old
	} else if err != sql.ErrNoRows {
		return nil, nil, err
	}
	out := make(map[string]ReactionCrownReceipt)
	since := s.now().Unix() - int64(thirtyDays/time.Second)
	for _, source := range crownSources {
		var r ReactionCrownReceipt
		err = tx.QueryRowContext(ctx, `SELECT id,client_id FROM submissions WHERE player_id=? AND source=? AND source_crown_earned=1 ORDER BY id LIMIT 1`, playerID, source).Scan(&r.SubmissionID, &r.ClientID)
		if err == sql.ErrNoRows {
			q := `WITH best AS (` + bestPerPlayer(SortFastest, source) + `)
    SELECT b.player_id,b.id FROM best b WHERE b.rn=1 ORDER BY ` + orderBy(SortFastest, "b.") + ` LIMIT 1`
			var winner string
			err = tx.QueryRowContext(ctx, q, source, since).Scan(&winner, &r.SubmissionID)
			if err == sql.ErrNoRows {
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			if winner != playerID {
				continue
			}
			err = tx.QueryRowContext(ctx, `UPDATE submissions SET source_crown_earned=1 WHERE id=? AND player_id=? AND source=? RETURNING client_id`, r.SubmissionID, playerID, source).Scan(&r.ClientID)
		}
		if err != nil {
			return nil, nil, err
		}
		out[source] = r
	}
	return out, legacy, tx.Commit()
}
