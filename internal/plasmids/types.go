package plasmids

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Plasmid is the main domain entity stored in the local SQLite database.
type Plasmid struct {
	ID            int64  `json:"id" yaml:"id"`
	Name          string `json:"name" yaml:"name"`
	Description   string `json:"description" yaml:"description"`
	Insert        string `json:"insert" yaml:"insert"`
	Vector        string `json:"vector" yaml:"vector"`
	Owner         string `json:"owner" yaml:"owner"`
	Generation    string `json:"generation" yaml:"generation"`
	MamProm       string `json:"mam_prom" yaml:"mam_prom"`
	OtherProm     string `json:"other_prom" yaml:"other_prom"`
	Feature       string `json:"feature" yaml:"feature"`
	Tag           string `json:"tag" yaml:"tag"`
	BactSel       string `json:"bact_sel" yaml:"bact_sel"`
	OtherSel      string `json:"other_sel" yaml:"other_sel"`
	PlasmidBox    string `json:"plasmid_box" yaml:"plasmid_box"`
	PlasmidFridge string `json:"plasmid_fridge" yaml:"plasmid_fridge"`
	BactBox       string `json:"bact_box" yaml:"bact_box"`
	BactFridge    string `json:"bact_fridge" yaml:"bact_fridge"`
	Source        string `json:"source" yaml:"source"`
	AcquiredOn    string `json:"acquired_on" yaml:"acquired_on"`
	Experiment    string `json:"experiment" yaml:"experiment"`
	Comment       string `json:"comment" yaml:"comment"`
	MapFile       string `json:"map_file" yaml:"map_file"`
	InsertSeqFile string `json:"insert_seq_file" yaml:"insert_seq_file"`
	ExtraFile     string `json:"extra_file" yaml:"extra_file"`
	AddedBy       string `json:"added_by" yaml:"added_by"`
	AddedOn       string `json:"added_on" yaml:"added_on"`
	ModifiedBy    string `json:"modified_by" yaml:"modified_by"`
	ModifiedOn    string `json:"modified_on" yaml:"modified_on"`
	IDUser        string `json:"id_user" yaml:"id_user"`

	ElnFolder     string  `json:"eln_folder" yaml:"eln_folder"`
	Stock         float64 `json:"stock" yaml:"stock"`
	Unit          string  `json:"unit" yaml:"unit"`
	Concentration string  `json:"concentration" yaml:"concentration"`
	Storage       string  `json:"storage" yaml:"storage"`
	Location      string  `json:"location" yaml:"location"`
	Expiration    string  `json:"expiration" yaml:"expiration"`
	Notes         string  `json:"notes" yaml:"notes"`

	// providedFields tracks non-empty fields supplied by tabular imports.
	// It is intentionally excluded from JSON and YAML representations.
	providedFields map[string]bool
}

type ElnLink struct {
	ID        int64  `json:"id" yaml:"id"`
	PlasmidID int64  `json:"plasmid_id" yaml:"plasmid_id"`
	Kind      string `json:"kind" yaml:"kind"`
	Title     string `json:"title" yaml:"title"`
	URL       string `json:"url" yaml:"url"`
	Note      string `json:"note" yaml:"note"`
	TS        string `json:"ts" yaml:"ts"`
}

type LedgerEntry struct {
	ID         int64   `json:"id" yaml:"id"`
	PlasmidID  int64   `json:"plasmid_id" yaml:"plasmid_id"`
	TS         string  `json:"ts" yaml:"ts"`
	Actor      string  `json:"actor" yaml:"actor"`
	Action     string  `json:"action" yaml:"action"`
	Delta      float64 `json:"delta" yaml:"delta"`
	StockAfter float64 `json:"stock_after" yaml:"stock_after"`
	Note       string  `json:"note" yaml:"note"`
}

type SearchCriterion struct {
	Field string
	Text  string
	Not   bool
}

type SearchOptions struct {
	Criteria []SearchCriterion
	Combine  string // AND|OR; NOT is represented by SearchCriterion.Not
}

func (s SearchOptions) ActiveCriteria() []SearchCriterion {
	out := make([]SearchCriterion, 0, len(s.Criteria))
	for _, c := range s.Criteria {
		if strings.TrimSpace(c.Text) != "" {
			out = append(out, c)
		}
	}
	return out
}

func (s SearchOptions) IsZero() bool {
	return len(s.ActiveCriteria()) == 0
}

func (s SearchOptions) Summary() string {
	items := s.ActiveCriteria()
	if len(items) == 0 {
		return ""
	}
	combine := strings.ToUpper(strings.TrimSpace(s.Combine))
	if combine != "OR" {
		combine = "AND"
	}
	one := func(c SearchCriterion) string {
		field := strings.TrimSpace(c.Field)
		if field == "" {
			field = "any"
		}
		prefix := ""
		if c.Not {
			prefix = "NOT "
		}
		return fmt.Sprintf("%s%s contains %q", prefix, field, strings.TrimSpace(c.Text))
	}
	if len(items) == 1 {
		return one(items[0])
	}
	return one(items[0]) + " " + combine + " " + one(items[1])
}

type ListOptions struct {
	// Filter is kept for backward compatibility. It searches across all default text fields.
	Filter string
	Search SearchOptions
	SortBy string
	Asc    bool
	Limit  int
	Offset int
}

type ImportMode int

const (
	ImportUpsert ImportMode = iota
	ImportInsertRenamedCopies
)

type ImportStats struct {
	Created  int
	Updated  int
	Skipped  int
	Warnings []ImportWarning
}

type ImportWarning struct {
	Row     int
	Message string
}

func (s ImportStats) Summary(prefix string) string {
	return fmt.Sprintf("%s: new %d, updated %d, skipped %d", prefix, s.Created, s.Updated, s.Skipped)
}

var PlasmidCSVHeader = []string{
	"id", "name", "description", "insert", "vector", "owner", "generation", "mam_prom", "other_prom",
	"feature", "tag", "bact_sel", "other_sel", "plasmid_box", "plasmid_fridge", "bact_box", "bact_fridge",
	"source", "acquired_on", "experiment", "comment", "map_file", "insert_seq_file", "extra_file",
	"added_by", "added_on", "modified_by", "modified_on", "id_user",
	"eln_folder", "stock", "unit", "concentration", "storage", "location", "expiration", "notes",
}

func (p *Plasmid) Normalize() {
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)
	p.Insert = strings.TrimSpace(p.Insert)
	p.Vector = strings.TrimSpace(p.Vector)
	p.Owner = strings.TrimSpace(p.Owner)
	p.Generation = strings.TrimSpace(p.Generation)
	p.MamProm = strings.TrimSpace(p.MamProm)
	p.OtherProm = strings.TrimSpace(p.OtherProm)
	p.Feature = strings.TrimSpace(p.Feature)
	p.Tag = strings.TrimSpace(p.Tag)
	p.BactSel = strings.TrimSpace(p.BactSel)
	p.OtherSel = strings.TrimSpace(p.OtherSel)
	p.PlasmidBox = strings.TrimSpace(p.PlasmidBox)
	p.PlasmidFridge = strings.TrimSpace(p.PlasmidFridge)
	p.BactBox = strings.TrimSpace(p.BactBox)
	p.BactFridge = strings.TrimSpace(p.BactFridge)
	p.Source = strings.TrimSpace(p.Source)
	p.AcquiredOn = normDate(strings.TrimSpace(p.AcquiredOn))
	p.Experiment = strings.TrimSpace(p.Experiment)
	p.Comment = strings.TrimSpace(p.Comment)
	p.MapFile = strings.TrimSpace(p.MapFile)
	p.InsertSeqFile = strings.TrimSpace(p.InsertSeqFile)
	p.ExtraFile = strings.TrimSpace(p.ExtraFile)
	p.AddedBy = strings.TrimSpace(p.AddedBy)
	p.AddedOn = normDate(strings.TrimSpace(p.AddedOn))
	p.ModifiedBy = strings.TrimSpace(p.ModifiedBy)
	p.ModifiedOn = normDate(strings.TrimSpace(p.ModifiedOn))
	p.IDUser = strings.TrimSpace(p.IDUser)
	p.ElnFolder = strings.TrimSpace(p.ElnFolder)
	p.Unit = def(strings.TrimSpace(p.Unit), "µl")
	p.Concentration = strings.TrimSpace(p.Concentration)
	p.Storage = strings.TrimSpace(p.Storage)
	p.Location = strings.TrimSpace(p.Location)
	p.Expiration = normDate(strings.TrimSpace(p.Expiration))
	p.Notes = strings.TrimSpace(p.Notes)
}

func (p *Plasmid) ValidateBasic() error {
	p.Normalize()
	if p.Name == "" {
		return errors.New("name is empty")
	}
	if p.Stock < 0 {
		return errors.New("stock must be >= 0")
	}
	if p.Unit == "" {
		return errors.New("unit is empty")
	}
	for _, item := range []struct{ val, label string }{
		{p.AcquiredOn, "acquired_on"},
		{p.AddedOn, "added_on"},
		{p.ModifiedOn, "modified_on"},
		{p.Expiration, "expiration"},
	} {
		if strings.TrimSpace(item.val) == "" {
			continue
		}
		if _, err := time.Parse("2006-01-02", item.val); err != nil {
			return fmt.Errorf("bad %s date (want YYYY-MM-DD): %q", item.label, item.val)
		}
	}
	return nil
}
