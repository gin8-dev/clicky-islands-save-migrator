package variant

import "fmt"

// Signature is the static shape of an encoded value, read from its header alone.
type Signature struct {
	Type     Type
	Wide     bool
	Elem     Elem // Array
	Key, Val Elem // Dictionary
	Count    int  // element/entry count for containers and packed arrays, length for strings
}

// SignatureOf reads the signature of a value that has already been validated (e.g. File.Raw).
func SignatureOf(raw []byte) (Signature, error) {
	d := decoder{b: raw}
	h, err := d.u32(0)
	if err != nil {
		return Signature{}, err
	}
	s := Signature{Type: Type(h & headerTypeMask)}
	p := 4
	switch s.Type {
	case Array:
		if s.Elem, p, err = d.elemType(p, (h>>16)&3); err != nil {
			return Signature{}, err
		}
	case Dictionary:
		if s.Key, p, err = d.elemType(p, (h>>16)&3); err != nil {
			return Signature{}, err
		}
		if s.Val, p, err = d.elemType(p, (h>>18)&3); err != nil {
			return Signature{}, err
		}
	default:
		s.Wide = h&flag64 != 0
	}
	switch s.Type {
	case Array, Dictionary, String, StringName, PackedByteArray, PackedInt32Array, PackedInt64Array,
		PackedFloat32, PackedFloat64, PackedString, PackedVector2, PackedVector3, PackedColor, PackedVector4:
		n, err := d.u32(p)
		if err != nil {
			return Signature{}, err
		}
		s.Count = int(n & 0x7FFFFFFF)
	}
	return s, nil
}

// TypeName renders the signature's type as Godot writes it, e.g. "Dictionary[String, int]".
func (s Signature) TypeName() string {
	switch s.Type {
	case Array:
		if s.Elem.Typed {
			return fmt.Sprintf("Array[%s]", s.Elem)
		}
		return "Array"
	case Dictionary:
		if s.Key.Typed || s.Val.Typed {
			return fmt.Sprintf("Dictionary[%s, %s]", s.Key, s.Val)
		}
		return "Dictionary"
	case Int, Float:
		if s.Wide {
			return s.Type.String() + " (64-bit)"
		}
	}
	return s.Type.String()
}
