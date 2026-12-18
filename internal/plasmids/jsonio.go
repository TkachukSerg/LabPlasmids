package plasmids

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

func (s *Store) ExportJSON(ids []int64, path string) (int, error) {
	return s.ExportJSONContext(context.Background(), ids, path)
}

func (s *Store) ExportJSONContext(ctx context.Context, ids []int64, path string) (int, error) {
	var n int
	err := WriteFileAtomically(ctx, path, func(w io.Writer) error {
		var err error
		n, err = s.ExportJSONToContext(ctx, w, ids)
		return err
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) ExportJSONTo(w io.Writer, ids []int64) (int, error) {
	return s.ExportJSONToContext(context.Background(), w, ids)
}

func (s *Store) ExportJSONToContext(ctx context.Context, w io.Writer, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("no IDs to export")
	}
	items, err := s.LoadByIDsContext(ctx, ids)
	if err != nil {
		return 0, err
	}
	enc := json.NewEncoder(&contextWriter{ctx: ctx, dst: w})
	enc.SetIndent("", "  ")
	if err := enc.Encode(items); err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, err
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return len(items), nil
}

func (s *Store) ImportJSON(path string) (int, int, int, error) {
	stats, err := s.ImportJSONWithStats(path)
	return stats.Created, stats.Updated, stats.Skipped, err
}

func (s *Store) ImportJSONWithStats(path string) (ImportStats, error) {
	return s.ImportJSONWithStatsContext(context.Background(), path)
}

func (s *Store) ImportJSONWithStatsContext(ctx context.Context, path string) (ImportStats, error) {
	if err := ctx.Err(); err != nil {
		return ImportStats{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ImportStats{}, err
	}
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return ImportStats{}, errors.New("file is empty")
	}
	var rawItems []map[string]json.RawMessage
	if b[0] == '[' {
		if err := json.Unmarshal(b, &rawItems); err != nil {
			return ImportStats{}, err
		}
	} else {
		var rawItem map[string]json.RawMessage
		if err := json.Unmarshal(b, &rawItem); err != nil {
			return ImportStats{}, err
		}
		rawItems = []map[string]json.RawMessage{rawItem}
	}
	items := make([]Plasmid, 0, len(rawItems))
	var parseStats ImportStats
	for i, rawItem := range rawItems {
		encoded, err := json.Marshal(rawItem)
		if err != nil {
			parseStats.Skipped++
			parseStats.Warnings = append(parseStats.Warnings, ImportWarning{Row: i + 1, Message: err.Error()})
			continue
		}
		var item Plasmid
		if err := json.Unmarshal(encoded, &item); err != nil {
			parseStats.Skipped++
			parseStats.Warnings = append(parseStats.Warnings, ImportWarning{Row: i + 1, Message: err.Error()})
			continue
		}
		item.providedFields = providedJSONFields(rawItem)
		items = append(items, item)
	}
	for i := range items {
		items[i].Unit = def(strings.TrimSpace(items[i].Unit), "µl")
		items[i].Normalize()
	}
	stats, err := s.ImportPlasmidsContext(ctx, items, ImportUpsert)
	stats.Skipped += parseStats.Skipped
	stats.Warnings = append(parseStats.Warnings, stats.Warnings...)
	return stats, err
}

func providedJSONFields(raw map[string]json.RawMessage) map[string]bool {
	provided := make(map[string]bool)
	for name, value := range raw {
		var stringValue string
		if err := json.Unmarshal(value, &stringValue); err == nil {
			if strings.TrimSpace(stringValue) != "" {
				provided[strings.ToLower(name)] = true
			}
			continue
		}
		text := strings.TrimSpace(string(value))
		if text != "" && text != "null" {
			provided[strings.ToLower(name)] = true
		}
	}
	return provided
}
