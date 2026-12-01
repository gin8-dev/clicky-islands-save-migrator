package variant

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"testing"
)

// hx decodes space-separated hex, e.g. hx("04000000 03000000").
func hx(s string) []byte {
	b, err := hex.DecodeString(strings.Join(strings.Fields(s), ""))
	if err != nil {
		panic(err)
	}
	return b
}

func u32(n uint32) []byte { return binary.LittleEndian.AppendUint32(nil, n) }

func cat(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

// Known encodings, written by hand from core/io/marshalls.cpp and the observed saves.
var known = []struct {
	name string
	val  Value
	enc  string
}{
	{"nil", Value{Type: Nil}, "00000000"},
	{"bool true", Value{Type: Bool, Bool: true}, "01000000 01000000"},
	{"int32", NewInt(-2), "02000000 feffffff"},
	{"int64", NewInt(1 << 40), "02000100 0000000000010000"},
	{"float32", Value{Type: Float, Float: 0.5}, "03000000 0000003f"},
	{"float64", Value{Type: Float, Float: 0.1, Wide: true}, "03000100 9a9999999999b93f"},
	{"string padded", NewString("abcde"), "04000000 05000000 6162636465000000"},
	{"string aligned", NewString("abcd"), "04000000 04000000 61626364"},
	{"empty string", NewString(""), "04000000 00000000"},
	{"typed string array", NewStringArray([]string{"x"}), "1c000100 04000000 01000000 04000000 01000000 78000000"},
	{"untyped array", Value{Type: Array, Elems: []Value{NewInt(1)}}, "1c000000 01000000 02000000 01000000"},
	{"typed dict String->int", Value{Type: Dictionary, Key: Of(String), Val: Of(Int),
		Entries: []Entry{{NewString("a"), NewInt(3)}}},
		"1b000500 04000000 02000000 01000000 04000000 01000000 61000000 02000000 03000000"},
	{"untyped dict", Value{Type: Dictionary, Entries: []Entry{{NewInt(1), Value{Type: Nil}}}},
		"1b000000 01000000 02000000 01000000 00000000"},
	{"dict typed key only", Value{Type: Dictionary, Key: Of(String)}, "1b000100 04000000 00000000"},
}

func TestKnownEncodings(t *testing.T) {
	for _, c := range known {
		t.Run(c.name, func(t *testing.T) {
			want := hx(c.enc)
			got, err := Encode(c.val)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("encode = % x\nwant     % x", got, want)
			}
			v, err := Decode(want)
			if err != nil {
				t.Fatal(err)
			}
			again, err := Encode(v)
			if err != nil || !bytes.Equal(again, want) {
				t.Fatalf("round trip = % x, %v", again, err)
			}
		})
	}
}

// Opaque types are validated and carried verbatim.
func TestOpaqueRoundTrip(t *testing.T) {
	cases := map[string][]byte{
		"Vector2i":           cat(u32(6), u32(1), u32(2)),
		"Vector2":            cat(u32(5), u32(0), u32(0)),
		"Vector2 wide":       cat(u32(5|flag64), make([]byte, 16)),
		"Rect2i":             cat(u32(8), make([]byte, 16)),
		"Vector3i":           cat(u32(10), make([]byte, 12)),
		"Transform3D":        cat(u32(18), make([]byte, 48)),
		"Projection wide":    cat(u32(19|flag64), make([]byte, 128)),
		"Color":              cat(u32(20), make([]byte, 16)),
		"StringName":         cat(u32(21), u32(1), hx("61000000")),
		"PackedByteArray":    cat(u32(29), u32(5), hx("0102030405000000")),
		"PackedInt32Array":   cat(u32(30), u32(2), u32(7), u32(8)),
		"PackedInt64Array":   cat(u32(31), u32(1), make([]byte, 8)),
		"PackedFloat64Array": cat(u32(33), u32(1), make([]byte, 8)),
		"PackedStringArray":  cat(u32(34), u32(2), u32(1), hx("61000000"), u32(0)),
		"PackedVector2 wide": cat(u32(35|flag64), u32(1), make([]byte, 16)),
		"PackedVector3Array": cat(u32(36), u32(1), make([]byte, 12)),
		"PackedColorArray":   cat(u32(37), u32(1), make([]byte, 16)),
		"PackedVector4Array": cat(u32(38), u32(1), make([]byte, 16)),
	}
	for name, enc := range cases {
		t.Run(name, func(t *testing.T) {
			v, err := Decode(enc)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Encode(v)
			if err != nil || !bytes.Equal(got, enc) {
				t.Fatalf("round trip = % x, %v", got, err)
			}
		})
	}
}

func TestMalformed(t *testing.T) {
	deep := []byte{}
	for i := 0; i <= MaxDepth; i++ {
		deep = append(deep, cat(u32(28), u32(1))...)
	}
	deep = append(deep, u32(0)...)

	cases := map[string][]byte{
		"empty":                    nil,
		"short header":             hx("0200"),
		"truncated int":            hx("02000000 0100"),
		"truncated int64":          hx("02000100 01000000"),
		"bool 2":                   cat(u32(1), u32(2)),
		"float32 quiet NaN":        cat(u32(3), hx("0000c07f")),
		"float32 signalling NaN":   cat(u32(3), hx("303080ff")), // found by FuzzDecode
		"flag on bool":             cat(u32(1|flag64), u32(1)),
		"unknown header bits":      cat(u32(2|1<<20), u32(1)),
		"string longer than data":  cat(u32(4), u32(100), hx("61000000")),
		"string missing padding":   cat(u32(4), u32(1), hx("61")),
		"non-zero padding":         cat(u32(4), u32(1), hx("61000001")),
		"invalid UTF-8":            cat(u32(4), u32(1), hx("ff000000")),
		"huge array count":         cat(u32(28), u32(0x7fffffff)),
		"shared flag in count":     cat(u32(28), u32(0x80000000)),
		"class-typed array":        cat(u32(28|2<<16), u32(1), hx("61000000"), u32(0)),
		"script-typed dict value":  cat(u32(27|3<<18), u32(1), hx("61000000"), u32(0)),
		"array typed Nil":          cat(u32(28|1<<16), u32(0), u32(0)),
		"array typed Object":       cat(u32(28|1<<16), u32(24), u32(0)),
		"array typed out of range": cat(u32(28|1<<16), u32(99), u32(0)),
		"typed array mismatch":     cat(u32(28|1<<16), u32(4), u32(1), u32(2), u32(5)),
		"typed dict key mismatch":  cat(u32(27|1<<16), u32(4), u32(1), u32(2), u32(5), u32(0)),
		"dict missing value":       cat(u32(27), u32(1), u32(2), u32(5)),
		"too deep":                 deep,
		"NodePath":                 cat(u32(22), u32(0)),
		"RID":                      cat(u32(23), make([]byte, 8)),
		"Object":                   cat(u32(24), make([]byte, 8)),
		"Callable":                 u32(25),
		"type 200":                 u32(200),
		"byte array bad padding":   cat(u32(29), u32(1), hx("01ff0000")),
		"trailing bytes":           cat(u32(0), u32(0)),
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(b); err == nil {
				t.Fatal("Decode accepted malformed input")
			} else if !errors.As(err, new(*FormatError)) {
				t.Fatalf("error is not a FormatError: %v", err)
			}
			if err := Validate(b); err == nil {
				t.Fatal("Validate accepted malformed input")
			}
		})
	}
}

// Godot stores NaN as a 64-bit float. Every NaN bit pattern, signalling ones included, must survive
// a round trip unchanged.
func TestFloat64NaNRoundTrip(t *testing.T) {
	for _, bits := range []string{"000000000000f87f", "010000000000f0ff", "efbeadde0000f07f"} {
		in := cat(u32(3|flag64), hx(bits))
		v, err := Decode(in)
		if err != nil {
			t.Fatalf("%s: %v", bits, err)
		}
		if !math.IsNaN(v.Float) {
			t.Fatalf("%s: decoded as %v", bits, v.Float)
		}
		out, err := Encode(v)
		if err != nil {
			t.Fatalf("%s: %v", bits, err)
		}
		if !bytes.Equal(out, in) {
			t.Errorf("round trip differs:\n in % x\nout % x", in, out)
		}
	}
}

// Every proper prefix of a valid encoding must be rejected (never panic, never accepted).
func TestTruncationEverywhere(t *testing.T) {
	file := sampleFile(t)
	for n := 0; n < len(file); n++ {
		if _, err := ParseFile(file[:n]); err == nil {
			t.Fatalf("accepted file truncated to %d bytes", n)
		}
		if n >= 4 {
			if err := Validate(file[4:n]); err == nil {
				t.Fatalf("accepted root truncated to %d bytes", n)
			}
		}
	}
}

func TestEncodeRejectsInvalidValues(t *testing.T) {
	cases := map[string]Value{
		"narrow int overflow": {Type: Int, Int: 1 << 40},
		"inexact float32":     {Type: Float, Float: 0.1},
		"float32 NaN":         {Type: Float, Float: math.NaN()},
		"wide bool":           {Type: Bool, Wide: true},
		"invalid UTF-8":       {Type: String, String: "\xff"},
		"typed array element": {Type: Array, Elem: Of(String), Elems: []Value{NewInt(1)}},
		"typed dict value":    {Type: Dictionary, Key: Of(String), Val: Of(Int), Entries: []Entry{{NewString("a"), NewString("b")}}},
		"RID":                 {Type: RID, Opaque: make([]byte, 8)},
		"bad opaque size":     {Type: Vector2i, Opaque: make([]byte, 4)},
	}
	for name, v := range cases {
		if _, err := Encode(v); err == nil {
			t.Errorf("%s: Encode accepted an invalid value", name)
		}
	}
}

func sampleFields() []NamedValue {
	return []NamedValue{
		{"time_played_in_secs", Value{Type: Float, Float: 123.5, Wide: true}},
		{"unlocked_artifacts", NewStringArray([]string{"a_artifact"})},
		{"artifacts_pool", NewStringArray(nil)},
		{"achievements_status", Value{Type: Dictionary, Key: Of(String), Val: Of(Int),
			Entries: []Entry{{NewString("x_achievement"), NewInt(3)}}}},
		{"island_snapshot", Value{Type: Nil}},
	}
}

func sampleFile(t testing.TB) []byte {
	t.Helper()
	b, err := EncodeFile(sampleFields())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseFile(t *testing.T) {
	b := sampleFile(t)
	f, err := ParseFile(b)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, fd := range f.Fields() {
		names = append(names, fd.Name)
	}
	if got := strings.Join(names, ","); got != "time_played_in_secs,unlocked_artifacts,artifacts_pool,achievements_status,island_snapshot" {
		t.Fatalf("fields = %s", got)
	}
	v, ok, err := f.Value("unlocked_artifacts")
	if s, _ := v.Strings(); !ok || err != nil || len(s) != 1 || s[0] != "a_artifact" {
		t.Fatalf("unlocked_artifacts = %v %v %v", s, ok, err)
	}
	if _, ok, _ := f.Value("missing"); ok {
		t.Fatal("missing field reported present")
	}
}

func TestParseFileRejects(t *testing.T) {
	good := sampleFile(t)
	withPrefix := func(body []byte) []byte { return cat(u32(uint32(len(body))), body) }
	dupKey := withPrefix(cat(u32(rootHeader), u32(4), u32(2),
		u32(4), u32(1), hx("61000000"), u32(0),
		u32(4), u32(1), hx("61000000"), u32(0)))
	cases := map[string][]byte{
		"wrong length prefix": append(append([]byte{}, good[:len(good)-4]...), 0, 0, 0, 0)[:len(good)-1],
		"prefix too large":    cat(u32(uint32(len(good))), good[4:]),
		"trailing bytes":      cat(u32(uint32(len(good))), good[4:], u32(0)),
		"untyped root":        withPrefix(cat(u32(27), u32(0), make([]byte, 8))),
		"root is array":       withPrefix(cat(u32(28), u32(0), make([]byte, 8))),
		"int-keyed root":      withPrefix(cat(u32(rootHeader), u32(2), u32(0), make([]byte, 4))),
		"duplicate key":       dupKey,
	}
	for name, b := range cases {
		if _, err := ParseFile(b); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestReplacePreservesOtherBytes(t *testing.T) {
	b := sampleFile(t)
	orig := append([]byte{}, b...)
	f, _ := ParseFile(b)
	pool := NewStringArray([]string{"b_artifact", "b_artifact", "c_artifact"})
	out, err := f.Replace(map[string]Value{"artifacts_pool": pool})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b, orig) {
		t.Fatal("Replace modified its input")
	}
	g, err := ParseFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, fd := range f.Fields() {
		if fd.Name == "artifacts_pool" {
			continue
		}
		if !bytes.Equal(f.Raw(fd.Name), g.Raw(fd.Name)) {
			t.Errorf("%s changed", fd.Name)
		}
	}
	got, _, _ := g.Value("artifacts_pool")
	if s, _ := got.Strings(); strings.Join(s, ",") != "b_artifact,b_artifact,c_artifact" {
		t.Fatalf("pool = %v", s)
	}
	// Bytes before the replaced field are identical, except the length prefix.
	fd, _ := f.Field("artifacts_pool")
	if !bytes.Equal(out[4:fd.Start], b[4:fd.Start]) {
		t.Fatal("prefix region changed")
	}
	// Replacing with the same value is an exact no-op.
	same, _, _ := f.Value("artifacts_pool")
	if out2, err := f.Replace(map[string]Value{"artifacts_pool": same}); err != nil || !bytes.Equal(out2, b) {
		t.Fatalf("identity replace changed the file: %v", err)
	}
}

func TestReplaceErrors(t *testing.T) {
	f, _ := ParseFile(sampleFile(t))
	if _, err := f.Replace(map[string]Value{"nope": NewInt(1)}); err == nil {
		t.Error("replaced a missing field")
	}
	if _, err := f.Replace(map[string]Value{"artifacts_pool": {Type: String, String: "\xff"}}); err == nil {
		t.Error("accepted an unencodable value")
	}
}

func FuzzDecode(f *testing.F) {
	for _, c := range known {
		f.Add(hx(c.enc))
	}
	f.Add(sampleFile(f)[4:])
	f.Fuzz(func(t *testing.T, b []byte) {
		v, err := Decode(b)
		if (err == nil) != (Validate(b) == nil) {
			t.Fatalf("Decode and Validate disagree: %v", err)
		}
		if err != nil {
			return
		}
		enc, err := Encode(v)
		if err != nil {
			t.Fatalf("decoded value does not encode: %v", err)
		}
		if !bytes.Equal(enc, b) {
			t.Fatalf("round trip differs:\n in % x\nout % x", b, enc)
		}
	})
}

func FuzzParseFile(f *testing.F) {
	f.Add(sampleFile(f))
	f.Fuzz(func(t *testing.T, b []byte) {
		file, err := ParseFile(b)
		if err != nil {
			return
		}
		changes := map[string]Value{}
		for _, fd := range file.Fields() {
			v, _, err := file.Value(fd.Name)
			if err != nil {
				t.Fatalf("field %q parsed but does not decode: %v", fd.Name, err)
			}
			changes[fd.Name] = v
		}
		out, err := file.Replace(changes)
		if err != nil || !bytes.Equal(out, b) {
			t.Fatalf("identity replace of all fields changed the file: %v", err)
		}
	})
}
