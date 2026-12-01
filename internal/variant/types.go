// Package variant reads and writes Godot 4.x binary Variant data (core/io/marshalls.cpp) as
// produced by FileAccess.store_var, strictly and losslessly.
//
// Save files are untrusted input. The decoder validates every byte, rejects anything it does not
// fully understand, and never panics. Every value it can decode it can also re-encode
// byte-identically, which is what lets the writer splice in single fields while proving that all
// other bytes are untouched.
package variant

import "fmt"

// Type is a Godot Variant type ID (Variant::Type, Godot 4.x).
type Type uint8

// Variant types. Only the ones the decoder supports are named here.
const (
	Nil              Type = 0
	Bool             Type = 1
	Int              Type = 2
	Float            Type = 3
	String           Type = 4
	Vector2          Type = 5
	Vector2i         Type = 6
	Rect2            Type = 7
	Rect2i           Type = 8
	Vector3          Type = 9
	Vector3i         Type = 10
	Transform2D      Type = 11
	Vector4          Type = 12
	Vector4i         Type = 13
	Plane            Type = 14
	Quaternion       Type = 15
	AABB             Type = 16
	Basis            Type = 17
	Transform3D      Type = 18
	Projection       Type = 19
	Color            Type = 20
	StringName       Type = 21
	NodePath         Type = 22
	RID              Type = 23
	Object           Type = 24
	Callable         Type = 25
	Signal           Type = 26
	Dictionary       Type = 27
	Array            Type = 28
	PackedByteArray  Type = 29
	PackedInt32Array Type = 30
	PackedInt64Array Type = 31
	PackedFloat32    Type = 32
	PackedFloat64    Type = 33
	PackedString     Type = 34
	PackedVector2    Type = 35
	PackedVector3    Type = 36
	PackedColor      Type = 37
	PackedVector4    Type = 38
	typeCount             = 39
)

var typeNames = [typeCount]string{
	"Nil", "bool", "int", "float", "String", "Vector2", "Vector2i", "Rect2", "Rect2i", "Vector3",
	"Vector3i", "Transform2D", "Vector4", "Vector4i", "Plane", "Quaternion", "AABB", "Basis",
	"Transform3D", "Projection", "Color", "StringName", "NodePath", "RID", "Object", "Callable",
	"Signal", "Dictionary", "Array", "PackedByteArray", "PackedInt32Array", "PackedInt64Array",
	"PackedFloat32Array", "PackedFloat64Array", "PackedStringArray", "PackedVector2Array",
	"PackedVector3Array", "PackedColorArray", "PackedVector4Array",
}

func (t Type) String() string {
	if int(t) < len(typeNames) {
		return typeNames[t]
	}
	return fmt.Sprintf("Type(%d)", uint8(t))
}

// Header layout (marshalls.cpp).
const (
	headerTypeMask = 0xFF
	flag64         = 1 << 16 // 64-bit INT/FLOAT and double-precision math types
	// Containers use bits 16-17 (array element / dictionary key) and 18-19 (dictionary value)
	// for the container type kind instead of flag64.
	containerKindNone    = 0
	containerKindBuiltin = 1
	// Kinds 2 (class name) and 3 (script) are rejected: saves never use them.
)

// Elem describes the static element type of a typed Array or one side of a typed Dictionary.
// The zero value means untyped (Variant).
type Elem struct {
	Typed   bool
	Builtin Type
}

func (e Elem) String() string {
	if !e.Typed {
		return "Variant"
	}
	return e.Builtin.String()
}

// Untyped is the Elem of untyped containers.
var Untyped = Elem{}

// Of returns the Elem for a builtin-typed container.
func Of(t Type) Elem { return Elem{Typed: true, Builtin: t} }

// FormatError reports malformed or unsupported data at a byte offset.
type FormatError struct {
	Offset int
	Msg    string
}

func (e *FormatError) Error() string {
	return fmt.Sprintf("invalid save data at byte %d: %s", e.Offset, e.Msg)
}

func errAt(off int, format string, args ...any) error {
	return &FormatError{Offset: off, Msg: fmt.Sprintf(format, args...)}
}
