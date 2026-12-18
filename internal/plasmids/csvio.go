package plasmids

import (
	"bufio"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

func (s *Store) ExportCSV(path string) (int, error) {
	items, err := s.List(ListOptions{SortBy: "id", Asc: true})
	if err != nil {
		return 0, err
	}
	return writePlasmidsCSV(path, items)
}

func (s *Store) ExportCSVByIDs(ids []int64, path string) (int, error) {
	return s.ExportCSVByIDsContext(context.Background(), ids, path)
}

func (s *Store) ExportCSVByIDsContext(ctx context.Context, ids []int64, path string) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	items, err := s.LoadByIDsContext(ctx, ids)
	if err != nil {
		return 0, err
	}
	return writePlasmidsCSVContext(ctx, path, items)
}

func writePlasmidsCSV(path string, items []Plasmid) (int, error) {
	return writePlasmidsCSVContext(context.Background(), path, items)
}

func writePlasmidsCSVContext(ctx context.Context, path string, items []Plasmid) (int, error) {
	err := writeFileAtomically(ctx, path, func(file *os.File) error {
		return writePlasmidsCSVTo(ctx, file, items)
	})
	if err != nil {
		return 0, err
	}
	return len(items), nil
}

func writePlasmidsCSVTo(ctx context.Context, dst io.Writer, items []Plasmid) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w := csv.NewWriter(&contextWriter{ctx: ctx, dst: dst})
	if err := w.Write(PlasmidCSVHeader); err != nil {
		return err
	}
	for _, p := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := w.Write(plasmidToCSVRow(p)); err != nil {
			return err
		}
	}
	w.Flush()
	if err := ctx.Err(); err != nil {
		return err
	}
	return w.Error()
}

func plasmidToCSVRow(p Plasmid) []string {
	return []string{
		strconv.FormatInt(p.ID, 10),
		p.Name, p.Description, p.Insert, p.Vector, p.Owner, p.Generation, p.MamProm, p.OtherProm,
		p.Feature, p.Tag, p.BactSel, p.OtherSel, p.PlasmidBox, p.PlasmidFridge, p.BactBox, p.BactFridge,
		p.Source, p.AcquiredOn, p.Experiment, p.Comment, p.MapFile, p.InsertSeqFile, p.ExtraFile,
		p.AddedBy, p.AddedOn, p.ModifiedBy, p.ModifiedOn, p.IDUser,
		p.ElnFolder, trimFloat(p.Stock), p.Unit, p.Concentration, p.Storage, p.Location, p.Expiration, p.Notes,
	}
}

// Backward-compatible aliases.
type CSVImportMode = ImportMode

const (
	CSVImportUpsert              = ImportUpsert
	CSVImportInsertRenamedCopies = ImportInsertRenamedCopies
)

func (s *Store) ImportCSV(path string) (created, updated, skipped int, err error) {
	stats, err := s.ImportCSVWithMode(path, ImportUpsert)
	return stats.Created, stats.Updated, stats.Skipped, err
}

func (s *Store) ImportCSVWithMode(path string, mode ImportMode) (ImportStats, error) {
	return s.ImportCSVWithModeContext(context.Background(), path, mode)
}

func (s *Store) ImportCSVWithModeContext(ctx context.Context, path string, mode ImportMode) (ImportStats, error) {
	items, stats, err := readPlasmidsCSVContext(ctx, path)
	if err != nil {
		return stats, err
	}
	importStats, err := s.ImportPlasmidsContext(ctx, items, mode)
	importStats.Skipped += stats.Skipped
	importStats.Warnings = append(stats.Warnings, importStats.Warnings...)
	return importStats, err
}

func readPlasmidsCSV(path string) (items []Plasmid, stats ImportStats, err error) {
	return readPlasmidsCSVContext(context.Background(), path)
}

func readPlasmidsCSVContext(ctx context.Context, path string) (items []Plasmid, stats ImportStats, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, stats, err
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = closeErr
		}
	}()

	br := bufio.NewReader(f)
	r := csv.NewReader(br)
	r.Comma = detectDelimiter(br)
	r.FieldsPerRecord = -1

	head, err := r.Read()
	if err != nil {
		return nil, stats, err
	}
	col := makeColumnIndex(head)
	if _, ok := col["name"]; !ok {
		return nil, stats, fmt.Errorf("expected 'name' column")
	}

	var out []Plasmid
	rowNum := 1
	for {
		if err := ctx.Err(); err != nil {
			return out, stats, err
		}
		rowNum++
		rec, e := r.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			stats.Skipped++
			stats.Warnings = append(stats.Warnings, ImportWarning{Row: rowNum, Message: e.Error()})
			continue
		}
		if allEmpty(rec) {
			continue
		}
		p, err := parsePlasmidRecord(rec, col)
		if err != nil {
			stats.Skipped++
			stats.Warnings = append(stats.Warnings, ImportWarning{Row: rowNum, Message: err.Error()})
			continue
		}
		out = append(out, p)
	}
	return out, stats, nil
}

func parsePlasmidRecord(rec []string, col map[string]int) (Plasmid, error) {
	get := func(key string) string {
		key = strings.ToLower(strings.TrimSpace(key))
		if idx, ok := col[key]; ok && idx < len(rec) {
			return strings.TrimSpace(rec[idx])
		}
		return ""
	}
	p := Plasmid{
		Name: get("name"), Description: get("description"), Insert: get("insert"), Vector: get("vector"), Owner: get("owner"),
		Generation: get("generation"), MamProm: get("mam_prom"), OtherProm: get("other_prom"), Feature: get("feature"), Tag: get("tag"),
		BactSel: get("bact_sel"), OtherSel: get("other_sel"), PlasmidBox: get("plasmid_box"), PlasmidFridge: get("plasmid_fridge"),
		BactBox: get("bact_box"), BactFridge: get("bact_fridge"), Source: get("source"), AcquiredOn: get("acquired_on"),
		Experiment: get("experiment"), Comment: get("comment"), MapFile: get("map_file"), InsertSeqFile: get("insert_seq_file"), ExtraFile: get("extra_file"),
		AddedBy: get("added_by"), AddedOn: get("added_on"), ModifiedBy: get("modified_by"), ModifiedOn: get("modified_on"), IDUser: get("id_user"),
		ElnFolder: get("eln_folder"), Unit: def(get("unit"), "µl"), Concentration: get("concentration"), Storage: get("storage"), Location: get("location"),
		Expiration: get("expiration"), Notes: get("notes"),
	}
	if stext := strings.TrimSpace(get("stock")); stext != "" {
		v, err := strconv.ParseFloat(strings.ReplaceAll(stext, ",", "."), 64)
		if err != nil || v < 0 {
			return Plasmid{}, fmt.Errorf("invalid stock value: %q", stext)
		}
		p.Stock = v
	}
	p.providedFields = providedImportFields(rec, col)
	p.Normalize()
	if err := p.ValidateBasic(); err != nil {
		return Plasmid{}, err
	}
	return p, nil
}

func detectDelimiter(r *bufio.Reader) rune {
	peek, _ := r.Peek(1024)
	if strings.Count(string(peek), ";") > strings.Count(string(peek), ",") {
		return ';'
	}
	return ','
}
