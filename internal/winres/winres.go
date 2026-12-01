// Package winres writes Windows resources (manifest, icons, version info) as a COFF object
// (.syso) that the Go linker links into Windows executables. Standard library only.
//
// Layout: one ".rsrc" section holding the resource directory tree (type -> ID -> language ->
// data entry) followed by the data, with an IMAGE_REL_AMD64_ADDR32NB relocation for each data
// entry's address, and a symbol table with the section symbol.
package winres

import (
	"bytes"
	"encoding/binary"
	"errors"
	"sort"
)

// Resource types.
const (
	TypeIcon      uint16 = 3
	TypeGroupIcon uint16 = 14
	TypeVersion   uint16 = 16
	TypeManifest  uint16 = 24
)

// LangNeutral is the language ID used for all resources.
const LangNeutral uint16 = 0

// Resource is one resource item.
type Resource struct {
	Type, ID, Lang uint16
	Data           []byte
}

const (
	fileHeaderSize    = 20
	sectionHeaderSize = 40
	dirSize           = 16
	dirEntrySize      = 8
	dataEntrySize     = 16
	relocSize         = 10
	symbolSize        = 18
	relAddr32NB       = 3
	machineAMD64      = 0x8664
	subdirFlag        = 0x80000000
	sectionFlags      = 0x40000040 // IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ
	symClassStatic    = 3
)

// BuildCOFF returns a .syso object containing the resources (amd64).
func BuildCOFF(res []Resource) ([]byte, error) {
	if len(res) == 0 {
		return nil, errors.New("no resources")
	}
	res = append([]Resource(nil), res...)
	sort.Slice(res, func(i, j int) bool {
		a, b := res[i], res[j]
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Lang < b.Lang
	})
	for i := 1; i < len(res); i++ {
		if res[i].Type == res[i-1].Type && res[i].ID == res[i-1].ID && res[i].Lang == res[i-1].Lang {
			return nil, errors.New("duplicate resource")
		}
	}

	// Group: type -> ids -> langs.
	type idGroup struct {
		id    uint16
		items []int // indexes into res
	}
	type typeGroup struct {
		typ uint16
		ids []idGroup
	}
	var types []typeGroup
	for i, r := range res {
		if len(types) == 0 || types[len(types)-1].typ != r.Type {
			types = append(types, typeGroup{typ: r.Type})
		}
		tg := &types[len(types)-1]
		if len(tg.ids) == 0 || tg.ids[len(tg.ids)-1].id != r.ID {
			tg.ids = append(tg.ids, idGroup{id: r.ID})
		}
		ig := &tg.ids[len(tg.ids)-1]
		ig.items = append(ig.items, i)
	}

	// Compute offsets: all directories first, then data entries, then data.
	off := dirSize + dirEntrySize*len(types) // root
	typeDirOff := make([]int, len(types))
	for t, tg := range types {
		typeDirOff[t] = off
		off += dirSize + dirEntrySize*len(tg.ids)
	}
	idDirOff := map[[2]int]int{}
	for t, tg := range types {
		for k, ig := range tg.ids {
			idDirOff[[2]int{t, k}] = off
			off += dirSize + dirEntrySize*len(ig.items)
		}
	}
	dataEntryOff := make([]int, len(res))
	for i := range res {
		dataEntryOff[i] = off
		off += dataEntrySize
	}
	dataOff := make([]int, len(res))
	for i, r := range res {
		off = (off + 7) &^ 7
		dataOff[i] = off
		off += len(r.Data)
	}
	size := (off + 7) &^ 7

	sec := make([]byte, size)
	le := binary.LittleEndian
	writeDir := func(at, n int) { le.PutUint16(sec[at+14:], uint16(n)) } // NumberOfIdEntries
	writeEntry := func(at int, id uint16, target uint32) {
		le.PutUint32(sec[at:], uint32(id))
		le.PutUint32(sec[at+4:], target)
	}
	writeDir(0, len(types))
	for t, tg := range types {
		writeEntry(dirSize+dirEntrySize*t, tg.typ, subdirFlag|uint32(typeDirOff[t]))
		writeDir(typeDirOff[t], len(tg.ids))
		for k, ig := range tg.ids {
			writeEntry(typeDirOff[t]+dirSize+dirEntrySize*k, ig.id, subdirFlag|uint32(idDirOff[[2]int{t, k}]))
			lo := idDirOff[[2]int{t, k}]
			writeDir(lo, len(ig.items))
			for n, i := range ig.items {
				writeEntry(lo+dirSize+dirEntrySize*n, res[i].Lang, uint32(dataEntryOff[i]))
			}
		}
	}
	for i, r := range res {
		le.PutUint32(sec[dataEntryOff[i]:], uint32(dataOff[i])) // RVA, relocated by the linker
		le.PutUint32(sec[dataEntryOff[i]+4:], uint32(len(r.Data)))
		copy(sec[dataOff[i]:], r.Data)
	}

	var out bytes.Buffer
	relocOff := fileHeaderSize + sectionHeaderSize + len(sec)
	symOff := relocOff + relocSize*len(res)
	// IMAGE_FILE_HEADER
	binary.Write(&out, le, struct {
		Machine, NumberOfSections         uint16
		TimeDateStamp                     uint32
		PointerToSymbolTable, NumSymbols  uint32
		SizeOfOptionalHeader, Characteris uint16
	}{machineAMD64, 1, 0, uint32(symOff), 1, 0, 0})
	// IMAGE_SECTION_HEADER
	binary.Write(&out, le, struct {
		Name                                   [8]byte
		VirtualSize, VirtualAddress            uint32
		SizeOfRawData, PointerToRawData        uint32
		PointerToRelocations, PointerToLineNos uint32
		NumberOfRelocations, NumberOfLineNos   uint16
		Characteristics                        uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(len(sec)), fileHeaderSize + sectionHeaderSize,
		uint32(relocOff), 0, uint16(len(res)), 0, sectionFlags})
	out.Write(sec)
	for i := range res {
		binary.Write(&out, le, uint32(dataEntryOff[i]))
		binary.Write(&out, le, uint32(0)) // symbol 0: the section
		binary.Write(&out, le, uint16(relAddr32NB))
	}
	// Section symbol.
	binary.Write(&out, le, struct {
		Name          [8]byte
		Value         uint32
		SectionNumber int16
		Type          uint16
		StorageClass  uint8
		NumAux        uint8
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 1, 0, symClassStatic, 0})
	binary.Write(&out, le, uint32(4)) // empty string table
	return out.Bytes(), nil
}
