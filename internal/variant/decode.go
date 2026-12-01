package variant

import (
	"bytes"
	"encoding/binary"
	"math"
	"unicode/utf8"
)

// MaxDepth limits container nesting. Real saves nest about 6 levels deep.
const MaxDepth = 64

// realCount is the number of real_t components of fixed-size math types.
var realCount = map[Type]int{
	Vector2: 2, Rect2: 4, Vector3: 3, Transform2D: 6, Vector4: 4, Plane: 4,
	Quaternion: 4, AABB: 6, Basis: 9, Transform3D: 12, Projection: 16,
}

// intCount is the number of int32 components of fixed-size integer vector types.
var intCount = map[Type]int{Vector2i: 2, Rect2i: 4, Vector3i: 3, Vector4i: 4}

// packedRealComponents is the number of real_t components per element of packed vector arrays.
var packedRealComponents = map[Type]int{PackedVector2: 2, PackedVector3: 3, PackedVector4: 4}

func supportsWide(t Type) bool {
	if t == Int || t == Float {
		return true
	}
	_, real := realCount[t]
	_, packed := packedRealComponents[t]
	return real || packed
}

type decoder struct {
	b []byte
}

func (d *decoder) u32(p int) (uint32, error) {
	if p < 0 || p > len(d.b)-4 {
		return 0, errAt(p, "unexpected end of data")
	}
	return binary.LittleEndian.Uint32(d.b[p:]), nil
}

// need checks that n more bytes are available at p, using 64-bit arithmetic to avoid overflow.
func (d *decoder) need(p int, n uint64) error {
	if uint64(len(d.b)-p) < n {
		return errAt(p, "unexpected end of data (need %d bytes)", n)
	}
	return nil
}

// rawString reads a length-prefixed UTF-8 string with zero padding to 4 bytes.
func (d *decoder) rawString(p int) (string, int, error) {
	n, err := d.u32(p)
	if err != nil {
		return "", p, err
	}
	p += 4
	padded := (uint64(n) + 3) &^ 3
	if err := d.need(p, padded); err != nil {
		return "", p, err
	}
	s := d.b[p : p+int(n)]
	if !utf8.Valid(s) {
		return "", p, errAt(p, "string is not valid UTF-8")
	}
	pad := d.b[p+int(n) : p+int(padded)]
	if !allZero(pad) {
		return "", p, errAt(p+int(n), "non-zero string padding")
	}
	return string(s), p + int(padded), nil
}

func allZero(b []byte) bool { return len(bytes.Trim(b, "\x00")) == 0 }

// count reads a container or packed-array element count and checks that minSize bytes per
// element are available, so a forged count can never cause a huge allocation or long loop.
func (d *decoder) count(p int, minSize uint64) (int, error) {
	n, err := d.u32(p)
	if err != nil {
		return 0, err
	}
	if n&0x80000000 != 0 {
		return 0, errAt(p, "unsupported shared-container flag in count")
	}
	if err := d.need(p+4, uint64(n)*minSize); err != nil {
		return 0, errAt(p, "count %d exceeds remaining data", n)
	}
	return int(n), nil
}

func (d *decoder) elemType(p int, kind uint32) (Elem, int, error) {
	switch kind {
	case containerKindNone:
		return Untyped, p, nil
	case containerKindBuiltin:
		t, err := d.u32(p)
		if err != nil {
			return Elem{}, p, err
		}
		if t == uint32(Nil) || t == uint32(Object) || t >= typeCount {
			return Elem{}, p, errAt(p, "unsupported container element type %d", t)
		}
		return Of(Type(t)), p + 4, nil
	default:
		return Elem{}, p, errAt(p, "unsupported class- or script-typed container")
	}
}

// checkElem verifies that the already-decoded value at off matches the container's static type.
func (d *decoder) checkElem(e Elem, off int) error {
	if !e.Typed {
		return nil
	}
	if t := Type(binary.LittleEndian.Uint32(d.b[off:]) & headerTypeMask); t != e.Builtin {
		return errAt(off, "%s value in container typed %s", t, e.Builtin)
	}
	return nil
}

// value decodes the Variant at p and returns the offset just past it. When keep is false the
// value is fully validated but not materialised, which keeps large saves cheap to scan.
func (d *decoder) value(p int, keep bool, depth int) (Value, int, error) {
	start := p
	h, err := d.u32(p)
	if err != nil {
		return Value{}, p, err
	}
	p += 4
	t := Type(h & headerTypeMask)
	flags := h &^ headerTypeMask
	v := Value{Type: t}

	if t != Array && t != Dictionary {
		switch {
		case flags == 0:
		case flags == flag64 && supportsWide(t):
			v.Wide = true
		default:
			return Value{}, start, errAt(start, "unsupported header flags %#x for %s", flags, t)
		}
	}

	switch t {
	case Nil:
	case Bool:
		x, err := d.u32(p)
		if err != nil {
			return Value{}, p, err
		}
		if x > 1 {
			return Value{}, p, errAt(p, "invalid bool %d", x)
		}
		v.Bool = x == 1
		p += 4
	case Int:
		if v.Wide {
			if err := d.need(p, 8); err != nil {
				return Value{}, p, err
			}
			v.Int = int64(binary.LittleEndian.Uint64(d.b[p:]))
			p += 8
		} else {
			x, err := d.u32(p)
			if err != nil {
				return Value{}, p, err
			}
			v.Int = int64(int32(x))
			p += 4
		}
	case Float:
		if v.Wide {
			if err := d.need(p, 8); err != nil {
				return Value{}, p, err
			}
			v.Float = math.Float64frombits(binary.LittleEndian.Uint64(d.b[p:]))
			p += 8
		} else {
			x, err := d.u32(p)
			if err != nil {
				return Value{}, p, err
			}
			f := math.Float32frombits(x)
			if f != f {
				// Godot stores a float in 32 bits only if that is exact, which is never true for
				// NaN. Converting to float64 and back would also turn a signalling NaN quiet, so
				// such a value could not be written back unchanged.
				return Value{}, p, errAt(p, "NaN stored as a 32-bit float")
			}
			v.Float = float64(f)
			p += 4
		}
	case String, StringName:
		v.String, p, err = d.rawString(p)
		if err != nil {
			return Value{}, p, err
		}
	case Color:
		if err := d.need(p, 16); err != nil {
			return Value{}, p, err
		}
		p += 16
	case Dictionary:
		if depth >= MaxDepth {
			return Value{}, start, errAt(start, "containers nested deeper than %d", MaxDepth)
		}
		if flags&^(0xF<<16) != 0 {
			return Value{}, start, errAt(start, "unsupported dictionary header %#x", h)
		}
		if v.Key, p, err = d.elemType(p, (h>>16)&3); err != nil {
			return Value{}, p, err
		}
		if v.Val, p, err = d.elemType(p, (h>>18)&3); err != nil {
			return Value{}, p, err
		}
		n, err := d.count(p, 8)
		if err != nil {
			return Value{}, p, err
		}
		p += 4
		if keep {
			v.Entries = make([]Entry, 0, n)
		}
		for i := 0; i < n; i++ {
			kOff := p
			k, np, err := d.value(p, keep, depth+1)
			if err != nil {
				return Value{}, np, err
			}
			if err := d.checkElem(v.Key, kOff); err != nil {
				return Value{}, kOff, err
			}
			vOff := np
			x, np2, err := d.value(np, keep, depth+1)
			if err != nil {
				return Value{}, np2, err
			}
			if err := d.checkElem(v.Val, vOff); err != nil {
				return Value{}, vOff, err
			}
			p = np2
			if keep {
				v.Entries = append(v.Entries, Entry{Key: k, Value: x})
			}
		}
	case Array:
		if depth >= MaxDepth {
			return Value{}, start, errAt(start, "containers nested deeper than %d", MaxDepth)
		}
		if flags&^(0x3<<16) != 0 {
			return Value{}, start, errAt(start, "unsupported array header %#x", h)
		}
		if v.Elem, p, err = d.elemType(p, (h>>16)&3); err != nil {
			return Value{}, p, err
		}
		n, err := d.count(p, 4)
		if err != nil {
			return Value{}, p, err
		}
		p += 4
		if keep {
			v.Elems = make([]Value, 0, n)
		}
		for i := 0; i < n; i++ {
			eOff := p
			// Only the header is needed for the type check, so elements are not kept unless asked.
			x, np, err := d.value(p, keep, depth+1)
			if err != nil {
				return Value{}, np, err
			}
			if err := d.checkElem(v.Elem, eOff); err != nil {
				return Value{}, eOff, err
			}
			p = np
			if keep {
				v.Elems = append(v.Elems, x)
			}
		}
	case PackedByteArray:
		n, err := d.count(p, 1)
		if err != nil {
			return Value{}, p, err
		}
		padded := (n + 3) &^ 3
		if err := d.need(p+4, uint64(padded)); err != nil {
			return Value{}, p, err
		}
		if !allZero(d.b[p+4+n : p+4+padded]) {
			return Value{}, p, errAt(p+4+n, "non-zero byte array padding")
		}
		p += 4 + padded
	case PackedInt32Array, PackedFloat32:
		p, err = d.fixedPacked(p, 4)
	case PackedInt64Array, PackedFloat64:
		p, err = d.fixedPacked(p, 8)
	case PackedColor:
		p, err = d.fixedPacked(p, 16)
	case PackedVector2, PackedVector3, PackedVector4:
		w := uint64(4)
		if v.Wide {
			w = 8
		}
		p, err = d.fixedPacked(p, w*uint64(packedRealComponents[t]))
	case PackedString:
		n, err := d.count(p, 4)
		if err != nil {
			return Value{}, p, err
		}
		p += 4
		for i := 0; i < n; i++ {
			if _, p, err = d.rawString(p); err != nil {
				return Value{}, p, err
			}
		}
	default:
		if c, ok := realCount[t]; ok {
			w := uint64(4)
			if v.Wide {
				w = 8
			}
			if err := d.need(p, w*uint64(c)); err != nil {
				return Value{}, p, err
			}
			p += int(w) * c
		} else if c, ok := intCount[t]; ok {
			if err := d.need(p, 4*uint64(c)); err != nil {
				return Value{}, p, err
			}
			p += 4 * c
		} else {
			return Value{}, start, errAt(start, "unsupported value type %s", t)
		}
	}
	if err != nil {
		return Value{}, p, err
	}
	if keep && isOpaque(t) {
		v.Opaque = d.b[start+4 : p]
	}
	return v, p, nil
}

func (d *decoder) fixedPacked(p int, size uint64) (int, error) {
	n, err := d.count(p, size)
	if err != nil {
		return p, err
	}
	return p + 4 + n*int(size), nil
}

func isOpaque(t Type) bool {
	switch t {
	case Nil, Bool, Int, Float, String, StringName, Array, Dictionary:
		return false
	}
	return true
}

// Decode decodes a single Variant that must span all of b.
func Decode(b []byte) (Value, error) {
	d := decoder{b: b}
	v, end, err := d.value(0, true, 0)
	if err != nil {
		return Value{}, err
	}
	if end != len(b) {
		return Value{}, errAt(end, "%d unexpected trailing bytes", len(b)-end)
	}
	return v, nil
}

// Validate checks that b holds exactly one well-formed Variant without materialising it.
func Validate(b []byte) error {
	d := decoder{b: b}
	_, end, err := d.value(0, false, 0)
	if err != nil {
		return err
	}
	if end != len(b) {
		return errAt(end, "%d unexpected trailing bytes", len(b)-end)
	}
	return nil
}
