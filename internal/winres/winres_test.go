package winres

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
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
