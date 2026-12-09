package store

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/sglavoie/docket/internal/outline"
)

// Folds returns the rows folded on this machine. Folding is view state: it is
// never logged and never synced.
func (s *Store) Folds() (map[string]bool, error) {
	out := map[string]bool{}
	rs, err := s.db.Query(`SELECT row FROM folds`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	for rs.Next() {
		var id string
		if err := rs.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rs.Err()
}

func (s *Store) SetFold(id string, folded bool) error {
	var err error
	if folded {
		_, err = s.db.Exec(`INSERT OR IGNORE INTO folds(row) VALUES(?)`, id)
	} else {
		_, err = s.db.Exec(`DELETE FROM folds WHERE row = ?`, id)
	}
	return err
}

// SetFolds saves a batch of local view changes in one transaction. It never
// writes outline operations or alters folds outside the supplied rows.
func (s *Store) SetFolds(changes map[string]bool) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id, folded := range changes {
		query := `DELETE FROM folds WHERE row = ?`
		if folded {
			query = `INSERT OR IGNORE INTO folds(row) VALUES(?)`
		}
		if _, err := tx.Exec(query, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Backup writes a snapshot of the database for day into dir, unless that
// day already has one, and keeps the newest keep snapshots. A snapshot is a
// complete database: restoring is copying it over the live file.
func (s *Store) Backup(dir, day string, keep int) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "docket-"+day+".db")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		// Written beside its final name and renamed, so a snapshot that
		// exists is always whole.
		tmp := path + ".tmp"
		os.Remove(tmp)
		if _, err := s.db.Exec(`VACUUM INTO ?`, tmp); err != nil {
			return err
		}
		if err := os.Rename(tmp, path); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	old, err := filepath.Glob(filepath.Join(dir, "docket-*.db"))
	if err != nil {
		return err
	}
	sort.Strings(old)
	for i := 0; i < len(old)-keep; i++ {
		if err := os.Remove(old[i]); err != nil {
			return err
		}
	}
	return nil
}

// DailyBackup writes day's snapshot beside the database, in backups/.
func (s *Store) DailyBackup(day string) error {
	return s.Backup(filepath.Join(filepath.Dir(s.path), "backups"), day, keepBackups)
}

func (s *Store) Close() error { return s.db.Close() }

// Event is one operation on a row as the log keeps it, with when it was
// written, in unix milliseconds.
type Event struct {
	At    int64
	Kind  outline.Kind
	Field string
	Value string
}

// Write is one value the log has set on a row's field.
type Write struct {
	Row, Field, Value string
}

// Writes reads every value the log has ever set on the named fields, of
// every row, oldest first, leaving out the writes that cleared a field. It
// reads the whole log, so it is called away from the keys.
func (s *Store) Writes(fields ...string) ([]Write, error) {
	if len(fields) == 0 {
		return nil, nil
	}
	args := make([]any, len(fields))
	for i, f := range fields {
		args[i] = f
	}
	q := `SELECT row, field, value FROM ops WHERE kind = ? AND value != '' AND field IN (?` +
		strings.Repeat(", ?", len(fields)-1) + `) ORDER BY seq`
	rs, err := s.db.Query(q, append([]any{string(outline.Set)}, args...)...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []Write
	for rs.Next() {
		var w Write
		if err := rs.Scan(&w.Row, &w.Field, &w.Value); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rs.Err()
}

// History reads every operation the log keeps on one row, oldest first. It
// reads the whole log, so it is called away from the keys.
func (s *Store) History(row string) ([]Event, error) {
	rs, err := s.db.Query(`SELECT stamp, kind, field, value FROM ops WHERE row = ? ORDER BY stamp`, row)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []Event
	for rs.Next() {
		var stamp, kind string
		var e Event
		if err := rs.Scan(&stamp, &kind, &e.Field, &e.Value); err != nil {
			return nil, err
		}
		ms, _, _ := strings.Cut(stamp, "-")
		e.At, _ = strconv.ParseInt(ms, 10, 64)
		e.Kind = outline.Kind(kind)
		out = append(out, e)
	}
	return out, rs.Err()
}
