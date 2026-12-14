package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	"github.com/Nyv3n/webmcp-kit/audit"
)

// Audit implements audit.Store.
type Audit struct{ base }

var _ audit.Store = (*Audit)(nil)

// Append inserts an entry.
func (s *Audit) Append(ctx context.Context, tx *sql.Tx, e audit.Entry) error {
	detail, err := json.Marshal(e.Detail)
	if err != nil {
		return err
	}
	var actorID any
	if e.ActorID != nil {
		actorID = *e.ActorID
	}
	_, err = s.wr(tx).ExecContext(ctx, `INSERT INTO audit_entry(at, actor_id, actor, action, target_type, target, outcome, remote_addr, request_id, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, ms(e.At), actorID, e.Actor, e.Action, e.TargetType, e.Target, string(e.Outcome),
		e.RemoteAddr, e.RequestID, string(detail))
	return err
}

// List returns entries newest first; the cursor is the id of the last entry of the previous page. Action and actor
// match any part of the stored value, ignoring case, so a filter can apply while someone types.
func (s *Audit) List(ctx context.Context, f audit.Filter) ([]audit.Entry, string, error) {
	q := `SELECT id, at, actor_id, actor, action, target_type, target, outcome, remote_addr, request_id, detail FROM audit_entry WHERE 1 = 1`
	var args []any
	if f.Cursor != "" {
		c, err := strconv.ParseInt(f.Cursor, 10, 64)
		if err != nil {
			return nil, "", nil
		}
		q += ` AND id < ?`
		args = append(args, c)
	}
	if f.Action != "" {
		q += ` AND instr(lower(action), lower(?)) > 0`
		args = append(args, f.Action)
	}
	if f.Outcome != "" {
		q += ` AND outcome = ?`
		args = append(args, f.Outcome)
	}
	if f.Actor != "" {
		q += ` AND instr(lower(actor), lower(?)) > 0`
		args = append(args, f.Actor)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	q += ` ORDER BY id DESC LIMIT ?`
	args = append(args, limit+1)
	rows, err := s.db.R.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	var out []audit.Entry
	for rows.Next() {
		var e audit.Entry
		var at int64
		var actorID sql.NullInt64
		var outcome, detail string
		if err := rows.Scan(&e.ID, &at, &actorID, &e.Actor, &e.Action, &e.TargetType, &e.Target, &outcome, &e.RemoteAddr, &e.RequestID, &detail); err != nil {
			return nil, "", err
		}
		e.At, e.Outcome = tm(at), audit.Outcome(outcome)
		if actorID.Valid {
			v := actorID.Int64
			e.ActorID = &v
		}
		_ = json.Unmarshal([]byte(detail), &e.Detail)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		next = strconv.FormatInt(out[limit-1].ID, 10)
	}
	return out, next, nil
}

// DeleteBefore removes entries older than t.
func (s *Audit) DeleteBefore(ctx context.Context, t time.Time) (int64, error) {
	res, err := s.db.W.ExecContext(ctx, `DELETE FROM audit_entry WHERE at < ?`, ms(t))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
