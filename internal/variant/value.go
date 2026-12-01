package variant

// Value is a decoded Variant. Which fields are meaningful depends on Type.
//
// Math types and packed arrays are not interpreted. Their encoded payload (everything after the
// header) is kept verbatim in Opaque, so they round-trip exactly.
type Value struct {
	Type Type
	// Wide records the 64-bit encoding flag of INT, FLOAT, real_t math types and packed real
	// vectors, so values re-encode with the width they were read with.
	Wide bool

	Bool   bool
	Int    int64
	Float  float64
	String string // String and StringName

	Elem    Elem    // Array element type
	Elems   []Value // Array
	Key     Elem    // Dictionary key type
	Val     Elem    // Dictionary value type
	Entries []Entry // Dictionary, in encoded order

	Opaque []byte
}

// Entry is one Dictionary key/value pair.
type Entry struct {
	Key, Value Value
}

// NewInt returns an INT, using the 64-bit encoding only when needed (as Godot does).
func NewInt(n int64) Value { return Value{Type: Int, Int: n, Wide: n != int64(int32(n))} }

// NewString returns a String.
func NewString(s string) Value { return Value{Type: String, String: s} }

// NewStringArray returns an Array[String].
func NewStringArray(items []string) Value {
	v := Value{Type: Array, Elem: Of(String), Elems: make([]Value, len(items))}
	for i, s := range items {
		v.Elems[i] = NewString(s)
	}
	return v
}

// Strings returns the elements of an Array of String values.
func (v Value) Strings() ([]string, bool) {
	if v.Type != Array {
		return nil, false
	}
	out := make([]string, len(v.Elems))
	for i, e := range v.Elems {
		if e.Type != String {
			return nil, false
		}
		out[i] = e.String
	}
	return out, true
}

// Number returns the numeric value of an INT or FLOAT.
func (v Value) Number() (float64, bool) {
	switch v.Type {
	case Int:
		return float64(v.Int), true
	case Float:
		return v.Float, true
	}
	return 0, false
}
