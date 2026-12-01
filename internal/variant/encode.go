package variant

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

// Encode serialises v exactly as Godot's encode_variant does. Values obtained from Decode
// re-encode byte-identically. The result is validated before it is returned, so Encode never
// produces data the decoder would reject.
func Encode(v Value) ([]byte, error) {
	b, err := appendValue(nil, v, 0)
	if err != nil {
		return nil, err
	}
	if err := Validate(b); err != nil {
		return nil, fmt.Errorf("internal error: encoder produced invalid data: %w", err)
	}
	return b, nil
}

func appendU32(b []byte, n uint32) []byte { return binary.LittleEndian.AppendUint32(b, n) }

func appendRawString(b []byte, s string) ([]byte, error) {
	if !utf8.ValidString(s) {
		return nil, errors.New("string is not valid UTF-8")
	}
	if uint64(len(s)) > math.MaxUint32 {
		return nil, errors.New("string too long")
	}
	b = appendU32(b, uint32(len(s)))
	b = append(b, s...)
	for i := len(s); i%4 != 0; i++ {
		b = append(b, 0)
	}
	return b, nil
}

func elemKind(e Elem) uint32 {
	if e.Typed {
		return containerKindBuiltin
	}
	return containerKindNone
}

func appendElem(b []byte, e Elem) []byte {
	if e.Typed {
		b = appendU32(b, uint32(e.Builtin))
	}
	return b
}

func appendValue(b []byte, v Value, depth int) ([]byte, error) {
	if depth > MaxDepth {
		return nil, fmt.Errorf("containers nested deeper than %d", MaxDepth)
	}
	h := uint32(v.Type)
	switch v.Type {
	case Array:
		h |= elemKind(v.Elem) << 16
	case Dictionary:
		h |= elemKind(v.Key)<<16 | elemKind(v.Val)<<18
	default:
		if v.Wide {
			if !supportsWide(v.Type) {
				return nil, fmt.Errorf("%s has no 64-bit encoding", v.Type)
			}
			h |= flag64
		}
	}
	b = appendU32(b, h)

	switch v.Type {
	case Nil:
	case Bool:
		x := uint32(0)
		if v.Bool {
			x = 1
		}
		b = appendU32(b, x)
	case Int:
		if v.Wide {
			b = binary.LittleEndian.AppendUint64(b, uint64(v.Int))
		} else {
			if v.Int != int64(int32(v.Int)) {
				return nil, fmt.Errorf("int %d does not fit the 32-bit encoding", v.Int)
			}
			b = appendU32(b, uint32(int32(v.Int)))
		}
	case Float:
		if v.Wide {
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v.Float))
		} else {
			f := float32(v.Float)
			if float64(f) != v.Float { // also rejects NaN, which Godot always stores in 64 bits
				return nil, fmt.Errorf("float %v is not exactly representable in 32 bits", v.Float)
			}
			b = appendU32(b, math.Float32bits(f))
		}
	case String, StringName:
		return appendRawString(b, v.String)
	case Array:
		b = appendElem(b, v.Elem)
		b = appendU32(b, uint32(len(v.Elems)))
		for _, e := range v.Elems {
			if v.Elem.Typed && e.Type != v.Elem.Builtin {
				return nil, fmt.Errorf("%s element in Array typed %s", e.Type, v.Elem.Builtin)
			}
			var err error
			if b, err = appendValue(b, e, depth+1); err != nil {
				return nil, err
			}
		}
	case Dictionary:
		b = appendElem(b, v.Key)
		b = appendElem(b, v.Val)
		b = appendU32(b, uint32(len(v.Entries)))
		for _, e := range v.Entries {
			if v.Key.Typed && e.Key.Type != v.Key.Builtin {
				return nil, fmt.Errorf("%s key in Dictionary typed %s", e.Key.Type, v.Key.Builtin)
			}
			if v.Val.Typed && e.Value.Type != v.Val.Builtin {
				return nil, fmt.Errorf("%s value in Dictionary typed %s", e.Value.Type, v.Val.Builtin)
			}
			var err error
			if b, err = appendValue(b, e.Key, depth+1); err != nil {
				return nil, err
			}
			if b, err = appendValue(b, e.Value, depth+1); err != nil {
				return nil, err
			}
		}
	default:
		if !isOpaque(v.Type) || int(v.Type) >= typeCount {
			return nil, fmt.Errorf("cannot encode %s", v.Type)
		}
		b = append(b, v.Opaque...)
	}
	return b, nil
}
