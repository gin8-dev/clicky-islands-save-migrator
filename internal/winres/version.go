package winres

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
)

// VersionInfo describes the RT_VERSION resource shown in Explorer's file properties.
type VersionInfo struct {
	Version [4]uint16         // file and product version, e.g. {0, 2, 0, 0}
	Strings map[string]string // StringFileInfo values: ProductName, FileDescription, ...
}

// ParseVersion turns "v0.2.0", "0.2.0-rc.1" or "dev" into four numbers (unknown parts are 0).
func ParseVersion(s string) [4]uint16 {
	var v [4]uint16
	s = strings.TrimPrefix(s, "v")
	if i := strings.IndexAny(s, "-+ "); i >= 0 {
		s = s[:i]
	}
	for i, part := range strings.SplitN(s, ".", 4) {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			break
		}
		v[i] = uint16(n)
	}
	return v
}

const (
	langUSEnglish = 0x0409
	codePageUTF16 = 1200
)

func utf16z(s string) []byte {
	var b bytes.Buffer
	for _, c := range utf16.Encode([]rune(s)) {
		binary.Write(&b, binary.LittleEndian, c)
	}
	b.Write([]byte{0, 0})
	return b.Bytes()
}

func pad4(b *bytes.Buffer) {
	for b.Len()%4 != 0 {
		b.WriteByte(0)
	}
}

// node encodes one version-info block: wLength, wValueLength, wType, key, value, children.
// All blocks start on 32-bit boundaries; the caller's offset is a multiple of 4.
func node(key string, value []byte, text bool, children ...[]byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0, 0, 0, 0}) // wLength, wValueLength: filled in below
	typ := uint16(0)
	valueLen := len(value)
	if text {
		typ = 1
		valueLen = len(value) / 2 // in WORDs, including the terminating NUL
	}
	binary.Write(&b, binary.LittleEndian, typ)
	b.Write(utf16z(key))
	pad4(&b)
	b.Write(value)
	for _, c := range children {
		pad4(&b)
		b.Write(c)
	}
	out := b.Bytes()
	binary.LittleEndian.PutUint16(out[0:], uint16(len(out)))
	binary.LittleEndian.PutUint16(out[2:], uint16(valueLen))
	return out
}

// Encode builds the RT_VERSION resource data.
func (v VersionInfo) Encode() ([]byte, error) {
	ms := uint32(v.Version[0])<<16 | uint32(v.Version[1])
	ls := uint32(v.Version[2])<<16 | uint32(v.Version[3])
	fixed := new(bytes.Buffer)
	binary.Write(fixed, binary.LittleEndian, [13]uint32{
		0xFEEF04BD, 0x00010000, // signature, structure version
		ms, ls, ms, ls, // file version, product version
		0x3F, 0, // flags mask, flags
		0x00040004, 1, 0, // VOS_NT_WINDOWS32, VFT_APP, subtype
		0, 0, // date
	})
	keys := make([]string, 0, len(v.Strings))
	for k := range v.Strings {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var strs [][]byte
	for _, k := range keys {
		strs = append(strs, node(k, utf16z(v.Strings[k]), true))
	}
	table := node(fmt.Sprintf("%04X%04X", langUSEnglish, codePageUTF16), nil, true, strs...)
	stringInfo := node("StringFileInfo", nil, true, table)
	translation := binary.LittleEndian.AppendUint32(nil, uint32(codePageUTF16)<<16|langUSEnglish)
	varInfo := node("VarFileInfo", nil, true, node("Translation", translation, false))
	out := node("VS_VERSION_INFO", fixed.Bytes(), false, stringInfo, varInfo)
	if len(out) > 0xFFFF {
		return nil, fmt.Errorf("version info too large")
	}
	return out, nil
}
