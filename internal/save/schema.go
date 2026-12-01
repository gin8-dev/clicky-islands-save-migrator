package save

import (
	"strings"

	"github.com/gin8-dev/clicky-islands-save-migrator/internal/variant"
)

// FieldSpec is the expected shape of one root field, as observed in real saves and in the
// game's save code (see docs/research-notes.md).
type FieldSpec struct {
	Name     string
	Type     variant.Type
	Elem     variant.Elem // Array element type
	Key, Val variant.Elem // Dictionary key/value types
	// AlsoNil allows NIL instead of Type (island_snapshot is NIL when no island is active).
	AlsoNil bool
	// Optional fields are absent from demo saves; the full game adds them on save.
	Optional bool
}

func (f FieldSpec) matches(s variant.Signature) bool {
	if f.AlsoNil && s.Type == variant.Nil {
		return true
	}
	if s.Type != f.Type {
		return false
	}
	switch s.Type {
	case variant.Array:
		return s.Elem == f.Elem
	case variant.Dictionary:
		return s.Key == f.Key && s.Val == f.Val
	}
	return true
}

func (f FieldSpec) describe() string {
	s := variant.Signature{Type: f.Type, Elem: f.Elem, Key: f.Key, Val: f.Val}.TypeName()
	if f.AlsoNil {
		s += " or Nil"
	}
	return s
}

func scalar(name string, t variant.Type) FieldSpec { return FieldSpec{Name: name, Type: t} }

func array(name string, elem variant.Type) FieldSpec {
	return FieldSpec{Name: name, Type: variant.Array, Elem: variant.Of(elem)}
}

func dict(name string, k, v variant.Type) FieldSpec {
	return FieldSpec{Name: name, Type: variant.Dictionary, Key: variant.Of(k), Val: variant.Of(v)}
}

func optional(f FieldSpec) FieldSpec { f.Optional = true; return f }

// schema lists every known root field of save version 1_0_0, in demo-derived file order.
var schema = []FieldSpec{
	dict("stock_discover", variant.Int, variant.Bool),
	scalar("islands_played", variant.Int),
	scalar("demo_finished", variant.Bool),
	scalar("demo_modal_showed", variant.Bool),
	scalar("time_played_in_secs", variant.Float),
	array("unlocked_skills", variant.String),
	scalar("total_reputation", variant.Float),
	scalar("shop_available", variant.Bool),
	scalar("fossils", variant.Int),
	scalar("slots", variant.Int),
	array("unlocked_artifacts", variant.String),
	array("artifacts_pool", variant.String),
	dict("selected_artifacts_dict", variant.Int, variant.String),
	dict("tutorial_progress", variant.String, variant.Int),
	dict("finished_tutorials", variant.String, variant.Bool),
	dict("achievements_status", variant.String, variant.Int),
	scalar("max_current_achievements", variant.Int),
	array("_stats_history", variant.Dictionary),
	optional(dict("achievements_progress", variant.String, variant.Float)),
	optional(dict("achievements_meta", variant.String, variant.Dictionary)),
	optional(scalar("backup_index", variant.Int)),
	optional(FieldSpec{Name: "island_snapshot", Type: variant.Dictionary, AlsoNil: true}),
}

// Schema returns a copy of the known root fields.
func Schema() []FieldSpec { return append([]FieldSpec(nil), schema...) }

var (
	schemaByName   = map[string]FieldSpec{}
	optionalFields []string
)

func init() {
	for _, f := range schema {
		schemaByName[f.Name] = f
		if f.Optional {
			optionalFields = append(optionalFields, f.Name)
		}
	}
}

// DescribeOptionalFields lists the fields the demo does not write, for messages.
func DescribeOptionalFields() string { return strings.Join(optionalFields, ", ") }
