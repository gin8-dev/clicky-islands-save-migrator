package variant

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
)

// rootHeader is a Dictionary with builtin-typed keys and untyped values: Dictionary[String, Variant].
const rootHeader = uint32(Dictionary) | containerKindBuiltin<<16

// Field locates one root entry's value inside the file.
type Field struct {
	Name       string
	Start, End int // value bytes are data[Start:End]
}

// File is a parsed save: the length-prefixed root Dictionary[String, Variant] written by
// FileAccess.store_var. It keeps the original bytes and the exact span of every root value.
type File struct {
	data   []byte
	fields []Field
	index  map[string]int
}

// ParseFile validates the entire file and indexes its root fields. Field order is preserved.
func ParseFile(b []byte) (*File, error) {
	if len(b) < 20 {
		return nil, errAt(0, "file too small to be a save (%d bytes)", len(b))
	}
	if n := binary.LittleEndian.Uint32(b); uint64(n) != uint64(len(b)-4) {
		return nil, errAt(0, "length prefix says %d bytes but %d follow", n, len(b)-4)
	}
	d := decoder{b: b}
	if h, _ := d.u32(4); h != rootHeader {
		return nil, errAt(4, "root is not a Dictionary[String, Variant] (header %#x)", h)
	}
	if kt, _ := d.u32(8); kt != uint32(String) {
		return nil, errAt(8, "root dictionary keys are not String (type %d)", kt)
	}
	n, err := d.count(12, 8)
	if err != nil {
		return nil, err
	}
	f := &File{data: b, fields: make([]Field, 0, n), index: make(map[string]int, n)}
	p := 16
	for i := 0; i < n; i++ {
		kOff := p
		k, np, err := d.value(p, true, 1)
		if err != nil {
			return nil, err
		}
		if k.Type != String {
			return nil, errAt(kOff, "root key is %s, not String", k.Type)
		}
		if _, dup := f.index[k.String]; dup {
			return nil, errAt(kOff, "duplicate root key %q", k.String)
		}
		_, end, err := d.value(np, false, 1)
		if err != nil {
			return nil, err
		}
		f.index[k.String] = len(f.fields)
		f.fields = append(f.fields, Field{Name: k.String, Start: np, End: end})
		p = end
	}
	if p != len(b) {
		return nil, errAt(p, "%d unexpected trailing bytes", len(b)-p)
	}
	return f, nil
}

// NamedValue is one root field for EncodeFile.
type NamedValue struct {
	Name  string
	Value Value
}

// EncodeFile builds a complete save file (length prefix and root dictionary) from fields in order.
func EncodeFile(fields []NamedValue) ([]byte, error) {
	root := Value{Type: Dictionary, Key: Of(String), Val: Untyped, Entries: make([]Entry, len(fields))}
	for i, nv := range fields {
		root.Entries[i] = Entry{Key: NewString(nv.Name), Value: nv.Value}
	}
	enc, err := Encode(root)
	if err != nil {
		return nil, err
	}
	out := binary.LittleEndian.AppendUint32(make([]byte, 0, len(enc)+4), uint32(len(enc)))
	out = append(out, enc...)
	if _, err := ParseFile(out); err != nil {
		return nil, err
	}
	return out, nil
}

// Bytes returns the file's bytes. Callers must not modify them.
func (f *File) Bytes() []byte { return f.data }

// Fields returns the root fields in file order.
func (f *File) Fields() []Field { return append([]Field(nil), f.fields...) }

// Field returns the named root field.
func (f *File) Field(name string) (Field, bool) {
	i, ok := f.index[name]
	if !ok {
		return Field{}, false
	}
	return f.fields[i], true
}

// Raw returns the encoded bytes of the named field's value, or nil if absent.
func (f *File) Raw(name string) []byte {
	fd, ok := f.Field(name)
	if !ok {
		return nil
	}
	return f.data[fd.Start:fd.End]
}

// Value decodes the named field. ok is false if the field is absent.
func (f *File) Value(name string) (v Value, ok bool, err error) {
	raw := f.Raw(name)
	if raw == nil {
		return Value{}, false, nil
	}
	v, err = Decode(raw)
	return v, true, err
}

// Replace returns a new file in which the given existing root fields hold new values. Only those
// values' bytes and the length prefix change. The result is re-parsed and checked: the same fields
// must appear in the same order, every other field must be byte-identical, and each replaced field
// must hold exactly the new encoding. f is not modified.
func (f *File) Replace(changes map[string]Value) ([]byte, error) {
	type patch struct {
		fd  Field
		enc []byte
	}
	patches := make([]patch, 0, len(changes))
	for name, v := range changes {
		fd, ok := f.Field(name)
		if !ok {
			return nil, fmt.Errorf("cannot replace missing field %q", name)
		}
		enc, err := Encode(v)
		if err != nil {
			return nil, fmt.Errorf("encoding %q: %w", name, err)
		}
		patches = append(patches, patch{fd, enc})
	}
	sort.Slice(patches, func(i, j int) bool { return patches[i].fd.Start < patches[j].fd.Start })

	out := make([]byte, 0, len(f.data)+256)
	prev := 0
	for _, p := range patches {
		out = append(out, f.data[prev:p.fd.Start]...)
		out = append(out, p.enc...)
		prev = p.fd.End
	}
	out = append(out, f.data[prev:]...)
	if uint64(len(out)-4) > 0xFFFFFFFF {
		return nil, fmt.Errorf("result too large")
	}
	binary.LittleEndian.PutUint32(out, uint32(len(out)-4))

	g, err := ParseFile(out)
	if err != nil {
		return nil, fmt.Errorf("verification failed, result does not parse: %w", err)
	}
	if len(g.fields) != len(f.fields) {
		return nil, fmt.Errorf("verification failed: field count changed")
	}
	for i, old := range f.fields {
		if g.fields[i].Name != old.Name {
			return nil, fmt.Errorf("verification failed: field order changed at %q", old.Name)
		}
		want := f.data[old.Start:old.End]
		if v, changed := changes[old.Name]; changed {
			want, _ = Encode(v)
		}
		if !bytes.Equal(g.Raw(old.Name), want) {
			return nil, fmt.Errorf("verification failed: field %q is not as expected", old.Name)
		}
	}
	return out, nil
}
