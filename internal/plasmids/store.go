package plasmids

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db             *sql.DB
	attachmentsDir string // resolved once at open; empty for hand-built test stores
}

const (
	maxSQLVars = 900

	plasmidSelectCols = `id,name,description,"insert",vector,owner,generation,mam_prom,other_prom,feature,tag,
       bact_sel,other_sel,plasmid_box,plasmid_fridge,bact_box,bact_fridge,source,acquired_on,experiment,comment,
       map_file,"insert_seq_file",extra_file,added_by,added_on,modified_by,modified_on,id_user,eln_folder,
       stock,unit,concentration,storage,location,expiration,notes`
)

func NewStore(dbPath string) (*Store, error) {
	return NewStoreContext(context.Background(), dbPath)
}

func NewStoreContext(ctx context.Context, dbPath string) (*Store, error) {
	db, err := sql.Open("sqlite", sqliteFileDSN(dbPath))
	if err != nil {
		return nil, err
	}
	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		if closeErr := db.Close(); closeErr != nil {
			return nil, fmt.Errorf("initialize database: %w; close database: %v", err, closeErr)
		}
		return nil, err
	}
	return &Store{db: db, attachmentsDir: computeAttachmentsDir(dbPath)}, nil
}

// computeAttachmentsDir derives the managed attachments directory from the
// database path once, at open time: the absolute, symlink-canonical database
// path with a ".attachments" suffix. The SQLite DSN keeps using the original
// dbPath; only the attachments directory needs one stable canonical location.
// If the path cannot be canonicalised (for example the file does not exist
// yet), the absolute path is used as-is.
func computeAttachmentsDir(dbPath string) string {
	if strings.TrimSpace(dbPath) == "" {
		return ""
	}
	abs, err := filepath.Abs(dbPath)
	if err != nil {
		abs = dbPath
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	return abs + ".attachments"
}

// sqliteFileDSN builds the SQLite DSN used for every Store connection.
// Transactions are started writer-first (_txlock=immediate): all Store
// transactions are write transactions, and BEGIN IMMEDIATE acquires the WAL
// write lock up front, where busy_timeout applies. That serializes writers
// and makes snapshot staleness impossible inside a transaction; with the
// default deferred BEGIN, a read-then-write transaction whose snapshot went
// stale after a foreign commit fails with SQLITE_BUSY_SNAPSHOT, which
// busy_timeout does not retry. Read-only operations use plain queries (no
// transaction), so they never take the write lock; a future read-only
// transaction must opt out with sql.TxOptions{ReadOnly: true}.
func sqliteFileDSN(dbPath string) string {
	values := url.Values{}
	values.Add("_pragma", "busy_timeout(5000)")
	values.Add("_pragma", "foreign_keys(ON)")
	values.Add("_pragma", "journal_mode(WAL)")
	values.Add("_txlock", "immediate")
	return "file:" + escapeSQLiteURIPath(dbPath) + "?" + values.Encode()
}

// escapeSQLiteURIPath percent-escapes a native filesystem path for use in a
// SQLite "file:" URI. Each path segment is escaped with url.PathEscape,
// which encodes spaces, non-ASCII bytes, and the characters SQLite's URI
// parser treats specially ("?", "#", "%"), while keeping "/" literal so the
// path structure survives. Platform separators are normalized to "/" first,
// so Windows paths (C:\dir\file.db) escape segment by segment and the drive
// letter stays intact; on other platforms ToSlash is a no-op and a
// backslash remains a literal filename character, escaped as %5C. A UNC
// path begins with two separators, which SQLite would read as an invalid
// URI authority after "file:"; those two are escaped to %2F so the whole
// UNC path stays in the filename portion and decodes back intact.
func escapeSQLiteURIPath(path string) string {
	slashPath := filepath.ToSlash(path)
	parts := strings.Split(slashPath, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	escaped := strings.Join(parts, "/")
	if strings.HasPrefix(slashPath, "//") {
		escaped = "%2F%2F" + strings.TrimPrefix(escaped, "//")
	}
	return escaped
}

func (s *Store) Close() error { return s.db.Close() }

type scanner interface{ Scan(dest ...any) error }

func scanPlasmid(sc scanner) (Plasmid, error) {
	var p Plasmid
	err := sc.Scan(
		&p.ID, &p.Name, &p.Description, &p.Insert, &p.Vector, &p.Owner, &p.Generation, &p.MamProm, &p.OtherProm, &p.Feature, &p.Tag,
		&p.BactSel, &p.OtherSel, &p.PlasmidBox, &p.PlasmidFridge, &p.BactBox, &p.BactFridge, &p.Source, &p.AcquiredOn, &p.Experiment, &p.Comment,
		&p.MapFile, &p.InsertSeqFile, &p.ExtraFile, &p.AddedBy, &p.AddedOn, &p.ModifiedBy, &p.ModifiedOn, &p.IDUser, &p.ElnFolder,
		&p.Stock, &p.Unit, &p.Concentration, &p.Storage, &p.Location, &p.Expiration, &p.Notes,
	)
	return p, err
}

func (s *Store) getByKeyContext(ctx context.Context, name, vector, ins string) (*Plasmid, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+plasmidSelectCols+` FROM plasmids
WHERE name=? AND COALESCE(vector,'')=COALESCE(?, '') AND COALESCE("insert",'')=COALESCE(?, '')`, name, nz(vector), nz(ins))
	p, err := scanPlasmid(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &p, nil
}

func (s *Store) Log(plasmidID int64, actor, action string, delta, stockAfter float64, note string) error {
	return s.LogContext(context.Background(), plasmidID, actor, action, delta, stockAfter, note)
}

func (s *Store) LogContext(ctx context.Context, plasmidID int64, actor, action string, delta, stockAfter float64, note string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ledger(plasmid_id, actor, action, delta, stock_after, note)
	                  VALUES(?,?,?,?,?,?)`, plasmidID, nz(actor), action, delta, stockAfter, nz(note))
	return err
}

func logTxContext(ctx context.Context, tx *sql.Tx, plasmidID int64, actor, action string, delta, stockAfter float64, note string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO ledger(plasmid_id, actor, action, delta, stock_after, note)
	                  VALUES(?,?,?,?,?,?)`, plasmidID, nz(actor), action, delta, stockAfter, nz(note))
	return err
}

func (s *Store) Upsert(p *Plasmid) (id int64, created bool, err error) {
	return s.UpsertContext(context.Background(), p)
}

func (s *Store) UpsertContext(ctx context.Context, p *Plasmid) (id int64, created bool, err error) {
	for attempt := 0; attempt < 5; attempt++ {
		id, created, err = s.upsertContextOnce(ctx, p)
		if err == nil || !isSQLiteBusy(err) {
			return id, created, err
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

func isSQLiteBusy(err error) bool {
	return strings.Contains(err.Error(), "database is locked") || strings.Contains(err.Error(), "SQLITE_BUSY")
}

func (s *Store) upsertContextOnce(ctx context.Context, p *Plasmid) (id int64, created bool, err error) {
	if err := p.ValidateBasic(); err != nil {
		return 0, false, err
	}
	prev, err := s.getByKeyContext(ctx, p.Name, p.Vector, p.Insert)
	if err != nil {
		return 0, false, err
	}
	if prev != nil {
		p.ID = prev.ID
		_, err = s.UpdateByIDContext(ctx, p)
		return p.ID, false, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()

	id, conflict, err := insertPlasmidRowContext(ctx, tx, p)
	if err != nil {
		return 0, false, err
	}
	if conflict {
		if err := tx.Rollback(); err != nil {
			return 0, false, err
		}
		existing, err := s.getByKeyContext(ctx, p.Name, p.Vector, p.Insert)
		if err != nil {
			return 0, false, err
		}
		if existing == nil {
			return 0, false, fmt.Errorf("plasmid upsert conflict without existing record")
		}
		p.ID = existing.ID
		_, err = s.UpdateByIDContext(ctx, p)
		return p.ID, false, err
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return id, true, nil
}

// plasmidCreateLedgerNote is the ledger note written for rows created through
// the shared insert path. It keeps the historical "Upsert create" wording so
// copy rows stay consistent with ledger entries written before insert-only
// copies existed.
const plasmidCreateLedgerNote = "Upsert create"

// plasmidInsertSQL creates a new plasmid row. ON CONFLICT DO NOTHING lets the
// caller detect a unique-key collision via RowsAffected()==0 instead of a
// SQLite error, so insert-only callers can react without parsing messages.
const plasmidInsertSQL = `
INSERT INTO plasmids(
  name,description,"insert",vector,owner,generation,mam_prom,other_prom,feature,tag,
  bact_sel,other_sel,plasmid_box,plasmid_fridge,bact_box,bact_fridge,source,acquired_on,
  experiment,comment,map_file,"insert_seq_file",extra_file,added_by,added_on,modified_by,
  modified_on,id_user,eln_folder,stock,unit,concentration,storage,location,expiration,notes
) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
ON CONFLICT DO NOTHING`

func plasmidInsertArgs(p *Plasmid) []any {
	return []any{
		p.Name, nz(p.Description), nz(p.Insert), nz(p.Vector), nz(p.Owner), nz(p.Generation), nz(p.MamProm), nz(p.OtherProm), nz(p.Feature), nz(p.Tag),
		nz(p.BactSel), nz(p.OtherSel), nz(p.PlasmidBox), nz(p.PlasmidFridge), nz(p.BactBox), nz(p.BactFridge), nz(p.Source), nz(normDate(p.AcquiredOn)),
		nz(p.Experiment), nz(p.Comment), nz(p.MapFile), nz(p.InsertSeqFile), nz(p.ExtraFile), nz(p.AddedBy), nz(normDate(p.AddedOn)), nz(p.ModifiedBy),
		nz(normDate(p.ModifiedOn)), nz(p.IDUser), nz(p.ElnFolder), p.Stock, nz(p.Unit), nz(p.Concentration), nz(p.Storage), nz(p.Location), nz(normDate(p.Expiration)), nz(p.Notes),
	}
}

// insertPlasmidRowContext inserts p and its create ledger entry into tx as one
// unit. It never updates an existing record: when the unique key is already
// taken it reports conflict=true and leaves the existing row and ledger
// untouched.
func insertPlasmidRowContext(ctx context.Context, tx *sql.Tx, p *Plasmid) (id int64, conflict bool, err error) {
	res, err := tx.ExecContext(ctx, plasmidInsertSQL, plasmidInsertArgs(p)...)
	if err != nil {
		return 0, false, err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return 0, false, err
	}
	if rows == 0 {
		return 0, true, nil
	}
	id, err = res.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	if err := logTxContext(ctx, tx, id, "", "create", p.Stock, p.Stock, plasmidCreateLedgerNote); err != nil {
		return 0, false, err
	}
	return id, false, nil
}

func (s *Store) UpdateByID(p *Plasmid) (int64, error) {
	return s.UpdateByIDContext(context.Background(), p)
}

func (s *Store) UpdateByIDContext(ctx context.Context, p *Plasmid) (int64, error) {
	if err := p.ValidateBasic(); err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var prevStock float64
	if err := tx.QueryRowContext(ctx, `SELECT stock FROM plasmids WHERE id=?`, p.ID).Scan(&prevStock); err != nil {
		return 0, err
	}

	res, err := tx.ExecContext(ctx, `UPDATE plasmids SET
  name=?,description=?,"insert"=?,vector=?,owner=?,generation=?,mam_prom=?,other_prom=?,feature=?,tag=?,
  bact_sel=?,other_sel=?,plasmid_box=?,plasmid_fridge=?,bact_box=?,bact_fridge=?,source=?,acquired_on=?,
  experiment=?,comment=?,map_file=?,"insert_seq_file"=?,extra_file=?,added_by=?,added_on=?,modified_by=?,
  modified_on=?,id_user=?,eln_folder=?,stock=?,unit=?,concentration=?,storage=?,location=?,expiration=?,notes=?
WHERE id=?`,
		p.Name, nz(p.Description), nz(p.Insert), nz(p.Vector), nz(p.Owner), nz(p.Generation), nz(p.MamProm), nz(p.OtherProm), nz(p.Feature), nz(p.Tag),
		nz(p.BactSel), nz(p.OtherSel), nz(p.PlasmidBox), nz(p.PlasmidFridge), nz(p.BactBox), nz(p.BactFridge), nz(p.Source), nz(normDate(p.AcquiredOn)),
		nz(p.Experiment), nz(p.Comment), nz(p.MapFile), nz(p.InsertSeqFile), nz(p.ExtraFile), nz(p.AddedBy), nz(normDate(p.AddedOn)), nz(p.ModifiedBy),
		nz(normDate(p.ModifiedOn)), nz(p.IDUser), nz(p.ElnFolder), p.Stock, nz(p.Unit), nz(p.Concentration), nz(p.Storage), nz(p.Location), nz(normDate(p.Expiration)), nz(p.Notes),
		p.ID)
	if err != nil {
		return 0, err
	}
	ra, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	actual := p.Stock - prevStock
	if actual != 0 {
		if err := logTxContext(ctx, tx, p.ID, "", "update", actual, p.Stock, "UpdateByID"); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return ra, nil
}

func (s *Store) Delete(id int64) (int64, error) {
	return s.DeleteContext(context.Background(), id)
}

func (s *Store) DeleteContext(ctx context.Context, id int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var prevStock float64
	if err := tx.QueryRowContext(ctx, `SELECT stock FROM plasmids WHERE id=?`, id).Scan(&prevStock); err != nil {
		if err == sql.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	if err := logTxContext(ctx, tx, id, "", "delete", -prevStock, 0, "Delete"); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM plasmids WHERE id=?`, id)
	if err != nil {
		return 0, err
	}
	ra, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return ra, nil
}

func (s *Store) Consume(id int64, delta float64) error {
	return s.ConsumeContext(context.Background(), id, delta)
}

func (s *Store) ConsumeContext(ctx context.Context, id int64, delta float64) error {
	if delta <= 0 {
		return fmt.Errorf("consume amount must be > 0")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var prev float64
	if err := tx.QueryRowContext(ctx, `SELECT stock FROM plasmids WHERE id=?`, id).Scan(&prev); err != nil {
		return err
	}
	newStock := prev - delta
	if newStock < 0 {
		newStock = 0
	}
	res, err := tx.ExecContext(ctx, `UPDATE plasmids SET stock=? WHERE id=?`, newStock, id)
	if err != nil {
		return err
	}
	ra, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if ra == 0 {
		return fmt.Errorf("plasmid id %d not found", id)
	}
	if err := logTxContext(ctx, tx, id, "", "consume", newStock-prev, newStock, "Consume"); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CountFiltered(filter string) (int64, error) {
	return s.Count(ListOptions{Filter: filter})
}

func (s *Store) Count(opts ListOptions) (int64, error) {
	return s.CountContext(context.Background(), opts)
}

func (s *Store) CountContext(ctx context.Context, opts ListOptions) (int64, error) {
	where, args := buildSearchWhere(opts)
	var n int64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM plasmids`+where, args...).Scan(&n)
	return n, err
}

func (s *Store) List(opts ListOptions) ([]Plasmid, error) {
	return s.ListContext(context.Background(), opts)
}

func (s *Store) ListContext(ctx context.Context, opts ListOptions) ([]Plasmid, error) {
	sortBy := "id"
	switch strings.ToLower(opts.SortBy) {
	case "name":
		sortBy = "name"
	case "vector":
		sortBy = "vector"
	case "insert":
		sortBy = `"insert"`
	case "stock":
		sortBy = "stock"
	case "acquired_on":
		sortBy = "acquired_on"
	case "location":
		sortBy = "location"
	case "owner":
		sortBy = "owner"
	case "source":
		sortBy = "source"
	}
	dir := "ASC"
	if !opts.Asc {
		dir = "DESC"
	}

	var b strings.Builder
	var args []interface{}
	b.WriteString(`SELECT ` + plasmidSelectCols + ` FROM plasmids`)
	where, searchArgs := buildSearchWhere(opts)
	b.WriteString(where)
	args = append(args, searchArgs...)
	b.WriteString(" ORDER BY " + sortBy + " " + dir)
	if opts.Limit > 0 {
		b.WriteString(" LIMIT ?")
		args = append(args, opts.Limit)
		if opts.Offset > 0 {
			b.WriteString(" OFFSET ?")
			args = append(args, opts.Offset)
		}
	}
	rows, err := s.db.QueryContext(ctx, b.String(), args...)
	if err != nil {
		return nil, err
	}
	var out []Plasmid
	for rows.Next() {
		p, err := scanPlasmid(rows)
		if err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, p)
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

func (s *Store) LoadByIDs(ids []int64) ([]Plasmid, error) {
	return s.LoadByIDsContext(context.Background(), ids)
}

func (s *Store) LoadByIDsContext(ctx context.Context, ids []int64) ([]Plasmid, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	sorted := append([]int64(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	var out []Plasmid
	for start := 0; start < len(sorted); start += maxSQLVars {
		end := start + maxSQLVars
		if end > len(sorted) {
			end = len(sorted)
		}
		chunk := sorted[start:end]
		ph := make([]string, len(chunk))
		args := make([]interface{}, len(chunk))
		for i, id := range chunk {
			ph[i] = "?"
			args[i] = id
		}
		q := `SELECT ` + plasmidSelectCols + ` FROM plasmids WHERE id IN (` + strings.Join(ph, ",") + `) ORDER BY id`
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return out, err
		}
		for rows.Next() {
			p, err := scanPlasmid(rows)
			if err != nil {
				_ = rows.Close()
				return out, err
			}
			out = append(out, p)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return out, err
		}
		if err := rows.Close(); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *Store) ImportPlasmids(items []Plasmid, mode ImportMode) (ImportStats, error) {
	return s.ImportPlasmidsContext(context.Background(), items, mode)
}

func (s *Store) ImportPlasmidsContext(ctx context.Context, items []Plasmid, mode ImportMode) (ImportStats, error) {
	var stats ImportStats
	for i := range items {
		if err := ctx.Err(); err != nil {
			return stats, err
		}
		p := items[i]
		p.Normalize()
		if strings.TrimSpace(p.Name) == "" {
			stats.Skipped++
			stats.Warnings = append(stats.Warnings, ImportWarning{Row: i + 1, Message: "missing name"})
			continue
		}
		existing, err := s.getByKeyContext(ctx, p.Name, p.Vector, p.Insert)
		if err != nil {
			if ctx.Err() != nil {
				return stats, ctx.Err()
			}
			stats.Skipped++
			stats.Warnings = append(stats.Warnings, ImportWarning{Row: i + 1, Message: err.Error()})
			continue
		}
		if existing != nil {
			if mode == ImportInsertRenamedCopies {
				if _, _, err := s.InsertAsRenamedCopyContext(ctx, &p); err != nil {
					if ctx.Err() != nil {
						return stats, ctx.Err()
					}
					stats.Skipped++
					stats.Warnings = append(stats.Warnings, ImportWarning{Row: i + 1, Message: err.Error()})
					continue
				}
				stats.Created++
				continue
			}
			p = mergeImportedFields(*existing, p)
		}
		_, created, err := s.UpsertContext(ctx, &p)
		if err != nil {
			if ctx.Err() != nil {
				return stats, ctx.Err()
			}
			stats.Skipped++
			stats.Warnings = append(stats.Warnings, ImportWarning{Row: i + 1, Message: err.Error()})
			continue
		}
		if created {
			stats.Created++
		} else {
			stats.Updated++
		}
	}
	return stats, nil
}
