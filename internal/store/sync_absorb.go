package store

import (
	"database/sql"
	"encoding/json"
	"sort"
	"strconv"

	"github.com/sglavoie/docket/internal/outline"
)

// SyncEnd applies what a pass read: the operations in the other machines'
// files that are new here, along with any held back for want of a row.
func (s *Store) SyncEnd(r *SyncRead) (SyncReport, error) {
	if r.err != nil {
		return SyncReport{}, r.err
	}
	// A pass that was under way when the folder was changed is dropped.
	if dir, err := s.Meta("sync_folder"); err != nil || dir != r.dir {
		return SyncReport{}, err
	}
	if err := s.SetMeta("sync_exported", strconv.FormatInt(r.last, 10)); err != nil {
		return SyncReport{}, err
	}
	report := SyncReport{Machines: r.machines, Again: r.lost}
	changed, err := s.absorb(r.ops, r.at)
	if err != nil {
		return report, err
	}
	report.Changed = changed
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM pending`).Scan(&report.Waiting); err != nil {
		return report, err
	}
	// A line is reported once it has been unreadable at the same place for
	// more than one pass.
	for name := range s.stuck {
		if _, still := r.bad[name]; !still {
			delete(s.stuck, name)
		}
	}
	for name, bad := range r.bad {
		if was := s.stuck[name]; was.off == bad.off {
			bad.passes = was.passes
		}
		bad.passes++
		s.stuck[name] = bad
		if bad.passes >= stuckAfter {
			report.Stuck = append(report.Stuck, Stuck{File: name, Line: bad.line})
		}
	}
	sort.Slice(report.Stuck, func(i, j int) bool { return report.Stuck[i].File < report.Stuck[j].File })
	return report, nil
}

// absorb applies ops read from the folder and notes how far each file was
// read, in one transaction.
func (s *Store) absorb(ops []wireOp, at map[string]int64) (int, error) {
	held, err := s.db.Query(`SELECT op FROM pending`)
	if err != nil {
		return 0, err
	}
	for held.Next() {
		var raw string
		var op wireOp
		if err := held.Scan(&raw); err != nil {
			held.Close()
			return 0, err
		}
		if json.Unmarshal([]byte(raw), &op) == nil {
			ops = append(ops, op)
		}
	}
	if err := held.Close(); err != nil {
		return 0, err
	}
	if len(ops) == 0 {
		return 0, nil
	}
	// Stamp order puts a row's insert before anything done to it.
	sort.SliceStable(ops, func(i, j int) bool { return ops[i].Stamp < ops[j].Stamp })

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM pending`); err != nil {
		return 0, err
	}
	var top int64
	if err := tx.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM ops`).Scan(&top); err != nil {
		return 0, err
	}
	foreign := top != s.seq
	exists := func(id string) (bool, error) {
		var one int
		err := tx.QueryRow(`SELECT 1 FROM rows WHERE id = ?`, id).Scan(&one)
		if err == sql.ErrNoRows {
			return false, nil
		}
		return err == nil, err
	}
	changed, newest := 0, ""
	for _, op := range ops {
		newest = max(newest, op.Stamp)
		var known int
		if err := tx.QueryRow(`SELECT 1 FROM ops WHERE stamp = ?`, op.Stamp).Scan(&known); err == nil {
			continue // already applied
		} else if err != sql.ErrNoRows {
			return 0, err
		}

		// An operation on a row, or under a parent, that has not arrived
		// yet waits for it.
		hasRow, err := exists(op.Row)
		if err != nil {
			return 0, err
		}
		hasParent := op.Parent == ""
		if !hasParent {
			if hasParent, err = exists(op.Parent); err != nil {
				return 0, err
			}
		}
		kind := outline.Kind(op.Kind)
		if (kind != outline.Insert && !hasRow) || (kind != outline.Set && !hasParent) {
			raw, _ := json.Marshal(op)
			if _, err := tx.Exec(`INSERT OR IGNORE INTO pending(stamp, op) VALUES(?, ?)`, op.Stamp, string(raw)); err != nil {
				return 0, err
			}
			continue
		}

		ms := stampMS(op.Stamp)
		var res sql.Result
		switch kind {
		case outline.Insert:
			if hasRow {
				break // the Inbox, which every machine creates
			}
			res, err = tx.Exec(`INSERT INTO rows(id, parent, pos, moved, created, modified)
				VALUES(?, ?, ?, ?, ?, ?)`, op.Row, op.Parent, op.Pos, op.Stamp, ms, ms)
		case outline.Set:
			res, err = tx.Exec(`INSERT INTO fields(row, name, value, stamp) VALUES(?, ?, ?, ?)
				ON CONFLICT(row, name) DO UPDATE SET value = excluded.value, stamp = excluded.stamp
				WHERE excluded.stamp > fields.stamp`, op.Row, op.Field, op.Value, op.Stamp)
			if err == nil {
				_, err = tx.Exec(`UPDATE rows SET modified = max(modified, ?) WHERE id = ?`, ms, op.Row)
			}
		case outline.Move:
			res, err = tx.Exec(`UPDATE rows SET parent = ?, pos = ?, moved = ?, modified = max(modified, ?)
				WHERE id = ? AND moved < ?`, op.Parent, op.Pos, op.Stamp, ms, op.Row, op.Stamp)
		default:
			continue // written by a newer build; it stays in its file
		}
		if err != nil {
			return 0, err
		}
		if res != nil {
			if n, _ := res.RowsAffected(); n > 0 {
				changed++
			}
		}
		if _, err := tx.Exec(`INSERT INTO ops(stamp, kind, row, field, value, parent, pos)
			VALUES(?, ?, ?, ?, ?, ?, ?)`, op.Stamp, op.Kind, op.Row, op.Field, op.Value, op.Parent, op.Pos); err != nil {
			return 0, err
		}
	}
	for name, off := range at {
		if _, err := tx.Exec(`INSERT INTO meta(key, value) VALUES(?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value`, "sync_at:"+name, strconv.FormatInt(off, 10)); err != nil {
			return 0, err
		}
	}
	if err := tx.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM ops`).Scan(&top); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	// The entries just written are this Store's own; one from another
	// window, found on the way, still calls for a fresh read.
	s.seq, s.foreign = top, s.foreign || foreign
	// Whatever is written here next is newer than everything just seen:
	// the clock takes the newest stamp's time and its counter.
	s.observe(newest)
	return changed, nil
}

// breakCycles makes the loaded rows a tree. Two machines can each move a
// row under the other's; every machine then holds the same loop, and breaks
// it the same way: the row in it that moved last is shown at the top level.
func breakCycles(byID map[string]*outline.Row, moved map[string]string) {
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		var path []string
		at := map[string]int{}
		for cur := byID[id]; cur != nil; cur = byID[cur.Parent] {
			if from, loop := at[cur.ID]; loop {
				last := path[from]
				for _, member := range path[from:] {
					if moved[member] > moved[last] {
						last = member
					}
				}
				byID[last].Parent = ""
				break
			}
			at[cur.ID] = len(path)
			path = append(path, cur.ID)
		}
	}
}
