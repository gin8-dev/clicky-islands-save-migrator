// Package savetest builds synthetic Clicky Islands saves for tests. They have the real schema,
// field types and field orders, but invented content and no personal data, so they are safe to
// commit and share.
package savetest

import (
	"fmt"
	"sort"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
)

// Order is a root field order observed in real saves.
type Order int

const (
	// DemoDerived is the demo's 18 fields followed by the 4 the full game appends.
	DemoDerived Order = iota
	// FreshFull is the order of a save created by the full game.
	FreshFull
	// DemoOnly is the demo's 18 fields.
	DemoOnly
)

var demoFields = []string{
	"stock_discover", "islands_played", "demo_finished", "demo_modal_showed", "time_played_in_secs",
	"unlocked_skills", "total_reputation", "shop_available", "fossils", "slots", "unlocked_artifacts",
	"artifacts_pool", "selected_artifacts_dict", "tutorial_progress", "finished_tutorials",
	"achievements_status", "max_current_achievements", "_stats_history",
}

// Fields returns the field names in the given order.
func (o Order) Fields() []string {
	switch o {
	case DemoOnly:
		return append([]string(nil), demoFields...)
	case DemoDerived:
		return append(append([]string(nil), demoFields...),
			"achievements_progress", "achievements_meta", "backup_index", "island_snapshot")
	default:
		return []string{
			"stock_discover", "islands_played", "demo_finished", "demo_modal_showed", "time_played_in_secs",
			"unlocked_skills", "total_reputation", "shop_available", "fossils", "slots", "unlocked_artifacts",
			"artifacts_pool", "selected_artifacts_dict", "tutorial_progress", "finished_tutorials",
			"achievements_status", "achievements_progress", "achievements_meta", "max_current_achievements",
			"_stats_history", "island_snapshot", "backup_index",
		}
	}
}

// Achievement is an achievements_status entry.
type Achievement struct {
	ID     string
	Status int64
}

// Options describe a synthetic save. The zero value is a valid, empty demo-derived save.
type Options struct {
	Order          Order
	TimePlayedSecs float64
	IslandsPlayed  int64
	Reputation     float32
	Fossils        int64
	Owned          []string
	Pool           []string
	Skills         []string
	Achievements   []Achievement
	BackupIndex    int64
	IslandActive   bool
	// Override replaces or adds root fields after the defaults are built (for malformed variants).
	Override map[string]variant.Value
	// Omit drops root fields.
	Omit []string
}

func intKeyBoolDict(n int) variant.Value {
	v := variant.Value{Type: variant.Dictionary, Key: variant.Of(variant.Int), Val: variant.Of(variant.Bool)}
	for i := 0; i < n; i++ {
		v.Entries = append(v.Entries, variant.Entry{Key: variant.NewInt(int64(i)), Value: variant.Value{Type: variant.Bool, Bool: i%2 == 0}})
	}
	return v
}

func typedDict(k, val variant.Type, entries ...variant.Entry) variant.Value {
	return variant.Value{Type: variant.Dictionary, Key: variant.Of(k), Val: variant.Of(val), Entries: entries}
}

func vec2i(x, y uint32) variant.Value {
	op := []byte{byte(x), byte(x >> 8), byte(x >> 16), byte(x >> 24), byte(y), byte(y >> 8), byte(y >> 16), byte(y >> 24)}
	return variant.Value{Type: variant.Vector2i, Opaque: op}
}

func historyEntry(i int) variant.Value {
	return variant.Value{Type: variant.Dictionary, Entries: []variant.Entry{
		{Key: variant.NewString("island_name"), Value: variant.NewString(fmt.Sprintf("Synthetic Isle %d", i))},
		{Key: variant.NewString("reputation_gained"), Value: variant.NewInt(int64(100 * i))},
		{Key: variant.NewString("coords"), Value: variant.Value{Type: variant.Array, Elem: variant.Of(variant.Vector2i),
			Elems: []variant.Value{vec2i(1, 2), vec2i(3, 4)}}},
	}}
}

// Build encodes a synthetic save file.
func Build(o Options) ([]byte, error) {
	ach := typedDict(variant.String, variant.Int)
	for _, a := range o.Achievements {
		ach.Entries = append(ach.Entries, variant.Entry{Key: variant.NewString(a.ID), Value: variant.NewInt(a.Status)})
	}
	selected := typedDict(variant.Int, variant.String)
	for i, a := range o.Owned {
		if i < 3 {
			selected.Entries = append(selected.Entries, variant.Entry{Key: variant.NewInt(int64(i)), Value: variant.NewString(a)})
		}
	}
	history := variant.Value{Type: variant.Array, Elem: variant.Of(variant.Dictionary)}
	for i := 0; i < int(o.IslandsPlayed) && i < 5; i++ {
		history.Elems = append(history.Elems, historyEntry(i))
	}
	snapshot := variant.Value{Type: variant.Nil}
	if o.IslandActive {
		snapshot = variant.Value{Type: variant.Dictionary, Entries: []variant.Entry{
			{Key: variant.NewString("island_name"), Value: variant.NewString("Synthetic Isle")},
			{Key: variant.NewString("rng_seed"), Value: variant.NewInt(42)},
		}}
	}
	values := map[string]variant.Value{
		"stock_discover":           intKeyBoolDict(5),
		"islands_played":           variant.NewInt(o.IslandsPlayed),
		"demo_finished":            {Type: variant.Bool},
		"demo_modal_showed":        {Type: variant.Bool, Bool: true},
		"time_played_in_secs":      {Type: variant.Float, Float: o.TimePlayedSecs, Wide: true},
		"unlocked_skills":          variant.NewStringArray(o.Skills),
		"total_reputation":         {Type: variant.Float, Float: float64(o.Reputation)},
		"shop_available":           {Type: variant.Bool, Bool: true},
		"fossils":                  variant.NewInt(o.Fossils),
		"slots":                    variant.NewInt(5),
		"unlocked_artifacts":       variant.NewStringArray(o.Owned),
		"artifacts_pool":           variant.NewStringArray(o.Pool),
		"selected_artifacts_dict":  selected,
		"tutorial_progress":        typedDict(variant.String, variant.Int, variant.Entry{Key: variant.NewString("first_gold"), Value: variant.NewInt(1)}),
		"finished_tutorials":       typedDict(variant.String, variant.Bool, variant.Entry{Key: variant.NewString("first_gold"), Value: variant.Value{Type: variant.Bool, Bool: true}}),
		"achievements_status":      ach,
		"max_current_achievements": variant.NewInt(1),
		"_stats_history":           history,
		"achievements_progress":    typedDict(variant.String, variant.Float),
		"achievements_meta":        typedDict(variant.String, variant.Dictionary),
		"backup_index":             variant.NewInt(o.BackupIndex),
		"island_snapshot":          snapshot,
	}
	omit := map[string]bool{}
	for _, n := range o.Omit {
		omit[n] = true
	}
	var fields []variant.NamedValue
	seen := map[string]bool{}
	for _, name := range o.Order.Fields() {
		seen[name] = true
		if omit[name] {
			continue
		}
		v := values[name]
		if ov, ok := o.Override[name]; ok {
			v = ov
		}
		fields = append(fields, variant.NamedValue{Name: name, Value: v})
	}
	var extra []string
	for name := range o.Override {
		if !seen[name] {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	for _, name := range extra {
		fields = append(fields, variant.NamedValue{Name: name, Value: o.Override[name]})
	}
	return variant.EncodeFile(fields)
}

// MustBuild is Build for tests; it panics on error.
func MustBuild(o Options) []byte {
	b, err := Build(o)
	if err != nil {
		panic(err)
	}
	return b
}
