package plasmids

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

func (s *Store) ExportYAML(path string, ids []int64) (int, error) {
	return s.ExportYAMLContext(context.Background(), path, ids)
}

func (s *Store) ExportYAMLContext(ctx context.Context, path string, ids []int64) (int, error) {
	var n int
	err := WriteFileAtomically(ctx, path, func(w io.Writer) error {
		var err error
		n, err = s.ExportYAMLToContext(ctx, w, ids)
		return err
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Store) ExportYAMLTo(w io.Writer, ids []int64) (int, error) {
	return s.ExportYAMLToContext(context.Background(), w, ids)
}

func (s *Store) ExportYAMLToContext(ctx context.Context, w io.Writer, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, errors.New("no IDs to export")
	}
	items, err := s.LoadByIDsContext(ctx, ids)
	if err != nil {
		return 0, err
	}
	enc := yaml.NewEncoder(&contextWriter{ctx: ctx, dst: w})
	enc.SetIndent(2)
	if err := enc.Encode(items); err != nil {
		_ = enc.Close()
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, err
	}
	if err := enc.Close(); err != nil {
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

func (s *Store) ImportYAML(path string) (int, int, int, error) {
	stats, err := s.ImportYAMLWithStats(path)
	return stats.Created, stats.Updated, stats.Skipped, err
}

func (s *Store) ImportYAMLWithStats(path string) (ImportStats, error) {
	return s.ImportYAMLWithStatsContext(context.Background(), path)
}

func (s *Store) ImportYAMLWithStatsContext(ctx context.Context, path string) (ImportStats, error) {
	if err := ctx.Err(); err != nil {
		return ImportStats{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ImportStats{}, err
	}
	b = []byte(strings.TrimSpace(string(b)))
	if len(b) == 0 {
		return ImportStats{}, errors.New("file is empty")
	}
	var node yaml.Node
	if err := yaml.Unmarshal(b, &node); err != nil {
		return ImportStats{}, err
	}
	if len(node.Content) == 0 {
		return ImportStats{}, errors.New("file is empty")
	}
	itemNodes := []*yaml.Node{node.Content[0]}
	if node.Content[0].Kind == yaml.SequenceNode {
		itemNodes = node.Content[0].Content
	}
	items := make([]Plasmid, 0, len(itemNodes))
	var parseStats ImportStats
	for i, itemNode := range itemNodes {
		var item Plasmid
		if err := itemNode.Decode(&item); err != nil {
			parseStats.Skipped++
			parseStats.Warnings = append(parseStats.Warnings, ImportWarning{Row: i + 1, Message: err.Error()})
			continue
		}
		item.providedFields = providedYAMLFields(itemNode)
		item.Normalize()
		items = append(items, item)
	}
	stats, err := s.ImportPlasmidsContext(ctx, items, ImportUpsert)
	stats.Skipped += parseStats.Skipped
	stats.Warnings = append(parseStats.Warnings, stats.Warnings...)
	return stats, err
}

func providedYAMLFields(node *yaml.Node) map[string]bool {
	provided := make(map[string]bool)
	var values map[string]any
	if node == nil || node.Decode(&values) != nil {
		return provided
	}
	for name, value := range values {
		if text, ok := value.(string); ok && strings.TrimSpace(text) == "" {
			continue
		}
		if value != nil {
			provided[strings.ToLower(name)] = true
		}
	}
	return provided
}
