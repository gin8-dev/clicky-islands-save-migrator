package winres

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"image"
	"testing"
)

// findResource walks the resource tree in a .rsrc section the way Windows does.
func findResource(t *testing.T, sec []byte, typ, id uint16) []byte {
	t.Helper()
	le := binary.LittleEndian
	lookup := func(dir int, want uint16) uint32 {
		n := int(le.Uint16(sec[dir+12:])) + int(le.Uint16(sec[dir+14:]))
		for i := 0; i < n; i++ {
			e := dir + 16 + 8*i
			if uint16(le.Uint32(sec[e:])) == want {
				return le.Uint32(sec[e+4:])
			}
		}
		t.Fatalf("resource %d not found in directory at %d", want, dir)
		return 0
	}
	typeDir := lookup(0, typ)
	idDir := lookup(int(typeDir&^subdirFlag), id)
	langEntry := lookup(int(idDir&^subdirFlag), LangNeutral)
	if langEntry&subdirFlag != 0 {
		t.Fatal("language entry points to a directory")
	}
	rva := le.Uint32(sec[langEntry:])
	size := le.Uint32(sec[langEntry+4:])
	return sec[rva : rva+size]
}

func TestBuildCOFF(t *testing.T) {
	manifest := []byte("<assembly/>")
	icon := bytes.Repeat([]byte{7}, 13)
	obj, err := BuildCOFF([]Resource{
		{Type: TypeManifest, ID: 1, Data: manifest},
		{Type: TypeIcon, ID: 2, Data: icon},
		{Type: TypeIcon, ID: 1, Data: []byte{1, 2, 3}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f, err := pe.NewFile(bytes.NewReader(obj))
	if err != nil {
		t.Fatal(err)
	}
	if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || len(f.Sections) != 1 || f.Sections[0].Name != ".rsrc" {
		t.Fatalf("unexpected object: %+v", f.FileHeader)
	}
	s := f.Sections[0]
	sec, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Relocs) != 3 || s.Relocs[0].Type != relAddr32NB || len(f.Symbols) != 1 || f.Symbols[0].Name != ".rsrc" {
		t.Fatalf("relocations %+v symbols %+v", s.Relocs, f.Symbols)
	}
	if got := findResource(t, sec, TypeManifest, 1); !bytes.Equal(got, manifest) {
		t.Fatalf("manifest = %q", got)
	}
	if got := findResource(t, sec, TypeIcon, 2); !bytes.Equal(got, icon) {
		t.Fatalf("icon 2 = %v", got)
	}
	if got := findResource(t, sec, TypeIcon, 1); !bytes.Equal(got, []byte{1, 2, 3}) {
		t.Fatalf("icon 1 = %v", got)
	}
}

func TestBuildCOFFRejects(t *testing.T) {
	if _, err := BuildCOFF(nil); err == nil {
		t.Error("accepted no resources")
	}
	r := Resource{Type: TypeManifest, ID: 1, Data: []byte("x")}
	if _, err := BuildCOFF([]Resource{r, r}); err == nil {
		t.Error("accepted duplicates")
	}
}

func TestIconRoundTrip(t *testing.T) {
	imgs := []image.Image{image.NewRGBA(image.Rect(0, 0, 16, 16)), image.NewRGBA(image.Rect(0, 0, 256, 256))}
	ico, err := EncodeICO(imgs)
	if err != nil {
		t.Fatal(err)
	}
	res, err := IconResources(ico, 1, 1)
	if err != nil || len(res) != 3 {
		t.Fatalf("%v %d", err, len(res))
	}
	group := res[2].Data
	if res[2].Type != TypeGroupIcon || len(group) != 6+14*2 || group[6] != 16 || group[6+14] != 0 {
		t.Fatalf("group %v", group)
	}
	if binary.LittleEndian.Uint16(group[6+12:]) != 1 || binary.LittleEndian.Uint16(group[6+14+12:]) != 2 {
		t.Fatal("group entries do not reference the icon IDs")
	}
	if !bytes.HasPrefix(res[1].Data, []byte("\x89PNG")) {
		t.Fatal("icon image is not PNG")
	}
	for _, bad := range [][]byte{nil, []byte("GIF89a"), ico[:20]} {
		if _, err := IconResources(bad, 1, 1); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, err := EncodeICO([]image.Image{image.NewRGBA(image.Rect(0, 0, 300, 300))}); err == nil {
		t.Error("accepted 300 px icon")
	}
}

func TestParseVersion(t *testing.T) {
	for in, want := range map[string][4]uint16{
		"v0.2.0": {0, 2, 0, 0}, "1.2.3.4": {1, 2, 3, 4}, "0.2.0-rc.1": {0, 2, 0, 0}, "dev": {}, "v1.x": {1, 0, 0, 0},
	} {
		if got := ParseVersion(in); got != want {
			t.Errorf("%q: %v", in, got)
		}
	}
}

func TestVersionInfo(t *testing.T) {
	b, err := VersionInfo{Version: [4]uint16{0, 2, 0, 0}, Strings: map[string]string{"ProductName": "Test", "FileVersion": "0.2.0"}}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if int(le.Uint16(b)) != len(b) || le.Uint16(b[2:]) != 52 || len(b)%4 != 0 {
		t.Fatalf("header: len %d/%d value %d", le.Uint16(b), len(b), le.Uint16(b[2:]))
	}
	// "VS_VERSION_INFO" key (UTF-16) is followed, 32-bit aligned, by the fixed info signature.
	keyEnd := 6 + 2*len("VS_VERSION_INFO\x00")
	fixed := (keyEnd + 3) &^ 3
	if le.Uint32(b[fixed:]) != 0xFEEF04BD || le.Uint32(b[fixed+8:]) != 0x00000002 {
		t.Fatalf("fixed info %x", b[fixed:fixed+16])
	}
	for _, s := range []string{"ProductName", "Test", "StringFileInfo", "040904B0", "Translation"} {
		if !bytes.Contains(b, utf16z(s)) {
			t.Errorf("missing %q", s)
		}
	}
}
