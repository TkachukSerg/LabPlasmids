package plasmids

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

func (s *Store) ListElnLinks(plasmidID int64) ([]ElnLink, error) {
	rows, err := s.db.Query(`SELECT id,plasmid_id,ts,kind,title,url,note
		FROM eln_links WHERE plasmid_id=? ORDER BY ts DESC, id DESC`, plasmidID)
	if err != nil {
		return nil, err
	}
	var out []ElnLink
	for rows.Next() {
		var l ElnLink
		if err := rows.Scan(&l.ID, &l.PlasmidID, &l.TS, &l.Kind, &l.Title, &l.URL, &l.Note); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) UpsertElnLink(l *ElnLink) (int64, error) {
	var id int64
	err := s.db.QueryRow(`
INSERT INTO eln_links(plasmid_id,kind,title,url,note)
VALUES (?,?,?,?,?)
ON CONFLICT(plasmid_id,title,url) DO UPDATE SET kind=excluded.kind, note=excluded.note
RETURNING id`, l.PlasmidID, nz(l.Kind), nz(l.Title), nz(l.URL), nz(l.Note)).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (s *Store) UpdateElnLink(l *ElnLink) error {
	_, err := s.db.Exec(`UPDATE eln_links SET kind=?, title=?, url=?, note=? WHERE id=?`,
		nz(l.Kind), nz(l.Title), nz(l.URL), nz(l.Note), l.ID)
	return err
}

func (s *Store) DeleteElnLink(id int64) error {
	_, err := s.db.Exec(`DELETE FROM eln_links WHERE id=?`, id)
	return err
}

func (s *Store) LedgerByPlasmid(plasmidID int64, limit int) ([]LedgerEntry, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`SELECT id, plasmid_id, ts, actor, action, delta, stock_after, note
		FROM ledger WHERE plasmid_id=? ORDER BY ts DESC LIMIT ?`, plasmidID, limit)
	if err != nil {
		return nil, err
	}
	var out []LedgerEntry
	for rows.Next() {
		var le LedgerEntry
		if err := rows.Scan(&le.ID, &le.PlasmidID, &le.TS, &le.Actor, &le.Action, &le.Delta, &le.StockAfter, &le.Note); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, le)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return out, nil
}

const (
	duplicateCopyNameSuffix = " (copy)"
	importedCopyNameSuffix  = " (imported copy)"

	duplicateCopyMaxNames = 999
	importedCopyMaxNames  = 9999
)

// insertPlasmidCopyAttempt inserts p and its create ledger entry in one
// transaction. A unique-key collision rolls the transaction back and is
// reported as conflict=true; the existing record is never updated.
func (s *Store) insertPlasmidCopyAttempt(ctx context.Context, p *Plasmid) (id int64, conflict bool, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()

	id, conflict, err = insertPlasmidRowContext(ctx, tx, p)
	if err != nil || conflict {
		return id, conflict, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return id, false, nil
}

// insertPlasmidCopyOnce runs insertPlasmidCopyAttempt, retrying SQLITE_BUSY
// like UpsertContext so lock contention does not surface as a copy failure.
func (s *Store) insertPlasmidCopyOnce(ctx context.Context, p *Plasmid) (id int64, conflict bool, err error) {
	for attempt := 0; attempt < 5; attempt++ {
		id, conflict, err = s.insertPlasmidCopyAttempt(ctx, p)
		if err == nil || !isSQLiteBusy(err) {
			return id, conflict, err
		}
		wait := time.Duration(attempt+1) * 10 * time.Millisecond
		select {
		case <-ctx.Done():
			return 0, false, ctx.Err()
		case <-time.After(wait):
		}
	}
	return 0, false, err
}

// insertRenamedCopyContext inserts a copy of p under the first free candidate
// name: "<base><suffix>", then "<base><suffix> 2", and so on up to maxNames.
// Every candidate is inserted insert-only, so a name already taken (including
// by a concurrent copy that won the same candidate) advances to the next
// candidate instead of updating the existing record. exhaustedMsg is the fmt
// format (with %q for the base name) reported when every candidate is taken.
func (s *Store) insertRenamedCopyContext(ctx context.Context, p *Plasmid, suffix string, maxNames int, exhaustedMsg string) (int64, string, error) {
	base := strings.TrimSpace(p.Name)
	if base == "" {
		base = "Plasmid"
	}
	for candidate := 1; candidate <= maxNames; candidate++ {
		if err := ctx.Err(); err != nil {
			return 0, "", err
		}
		cp := *p
		cp.Name = candidateCopyName(base+suffix, candidate)
		if err := cp.ValidateBasic(); err != nil {
			return 0, "", err
		}
		id, conflict, err := s.insertPlasmidCopyOnce(ctx, &cp)
		if err != nil {
			return 0, "", err
		}
		if conflict {
			continue
		}
		return id, cp.Name, nil
	}
	return 0, "", fmt.Errorf(exhaustedMsg, base)
}

func candidateCopyName(base string, candidate int) string {
	if candidate == 1 {
		return base
	}
	return fmt.Sprintf("%s %d", base, candidate)
}

// InsertAsRenamedCopy inserts a copy of p under the first free
// "<name> (imported copy)" candidate name.
func (s *Store) InsertAsRenamedCopy(p *Plasmid) (int64, string, error) {
	return s.InsertAsRenamedCopyContext(context.Background(), p)
}

// InsertAsRenamedCopyContext inserts a copy of p under the first free
// "<name> (imported copy)" candidate name. The caller's input is validated
// first, on a private copy: an invalid original (for example a blank name) is
// rejected instead of being renamed to a synthetic "Plasmid (imported copy)"
// name, and the caller's struct is not normalized in place. The copy is
// created insert-only: a candidate already taken (including by a concurrent
// copy that won the same name) advances to the next candidate and never
// updates the existing record. It returns the id and final name of the
// created copy.
func (s *Store) InsertAsRenamedCopyContext(ctx context.Context, p *Plasmid) (int64, string, error) {
	if p == nil {
		return 0, "", fmt.Errorf("nil plasmid")
	}
	validation := *p
	if err := validation.ValidateBasic(); err != nil {
		return 0, "", err
	}
	id, name, err := s.insertRenamedCopyContext(ctx, &validation, importedCopyNameSuffix, importedCopyMaxNames, "cannot find unique imported copy name for %q")
	if err != nil {
		return 0, "", err
	}
	return id, name, nil
}

// DuplicatePlasmid inserts a copy of the stored plasmid under the first free
// "<name> (copy)" candidate name. The copy is created insert-only: a candidate
// already taken (including by a concurrent duplicate that won the same name)
// advances to the next candidate and never updates the existing record.
func (s *Store) DuplicatePlasmid(srcID int64) (int64, error) {
	items, err := s.LoadByIDs([]int64{srcID})
	if err != nil {
		return 0, err
	}
	if len(items) == 0 {
		return 0, sql.ErrNoRows
	}
	p := items[0]
	id, _, err := s.insertRenamedCopyContext(context.Background(), &p, duplicateCopyNameSuffix, duplicateCopyMaxNames, "cannot find unique name for copy of %q")
	return id, err
}
