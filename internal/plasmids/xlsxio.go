package plasmids

import (
	"context"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

type ExcelImportMode = ImportMode

const (
	ExcelImportUpsert              = ImportUpsert
	ExcelImportInsertRenamedCopies = ImportInsertRenamedCopies
)

func (s *Store) ImportXLSX(path string) (created, updated, skipped int, err error) {
	stats, err := s.ImportXLSXWithMode(path, ImportUpsert)
	return stats.Created, stats.Updated, stats.Skipped, err
}

func (s *Store) ImportXLSXWithMode(path string, mode ImportMode) (stats ImportStats, err error) {
	return s.ImportXLSXWithModeContext(context.Background(), path, mode)
}

func (s *Store) ImportXLSXWithModeContext(ctx context.Context, path string, mode ImportMode) (stats ImportStats, err error) {
	if err := ctx.Err(); err != nil {
		return ImportStats{}, err
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		return ImportStats{}, err
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = closeErr
		}
	}()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return ImportStats{}, fmt.Errorf("xlsx file contains no sheets")
	}
	var total ImportStats
	foundAnyHeader := false
	for _, sheet := range sheets {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		items, stats, foundHeader, err := readPlasmidsXLSXSheetContext(ctx, f, sheet)
		total.Skipped += stats.Skipped
		total.Warnings = append(total.Warnings, stats.Warnings...)
		if err != nil {
			return total, fmt.Errorf("sheet %q: %w", sheet, err)
		}
		if !foundHeader {
			continue
		}
		foundAnyHeader = true
		impStats, err := s.ImportPlasmidsContext(ctx, items, mode)
		total.Created += impStats.Created
		total.Updated += impStats.Updated
		total.Skipped += impStats.Skipped
		total.Warnings = append(total.Warnings, impStats.Warnings...)
		if err != nil {
			return total, err
		}
	}
	if !foundAnyHeader {
		return ImportStats{}, fmt.Errorf("no valid header row found in workbook")
	}
	return total, nil
}

func readPlasmidsXLSXSheetContext(ctx context.Context, f *excelize.File, sheet string) ([]Plasmid, ImportStats, bool, error) {
	var stats ImportStats
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, stats, false, err
	}
	if len(rows) == 0 {
		return nil, stats, false, nil
	}
	headerRowIdx := -1
	var col map[string]int
	for i, row := range rows {
		if err := ctx.Err(); err != nil {
			return nil, stats, false, err
		}
		m := makeColumnIndex(row)
		if _, ok := m["name"]; ok {
			headerRowIdx = i
			col = m
			break
		}
	}
	if headerRowIdx < 0 {
		return nil, stats, false, nil
	}
	var out []Plasmid
	for i := headerRowIdx + 1; i < len(rows); i++ {
		if err := ctx.Err(); err != nil {
			return nil, stats, true, err
		}
		rec := rows[i]
		if allEmpty(rec) {
			continue
		}
		p, err := parsePlasmidRecord(rec, col)
		if err != nil {
			stats.Skipped++
			stats.Warnings = append(stats.Warnings, ImportWarning{Row: i + 1, Message: err.Error()})
			continue
		}
		if strings.TrimSpace(p.Name) == "" {
			stats.Skipped++
			stats.Warnings = append(stats.Warnings, ImportWarning{Row: i + 1, Message: "missing name"})
			continue
		}
		out = append(out, p)
	}
	return out, stats, true, nil
}
