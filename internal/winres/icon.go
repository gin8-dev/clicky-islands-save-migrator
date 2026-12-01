package winres

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
)

// EncodeICO builds an .ico file with one PNG-compressed 32-bit image per entry (Windows Vista+).
func EncodeICO(images []image.Image) ([]byte, error) {
	if len(images) == 0 {
		return nil, errors.New("no images")
	}
	var pngs [][]byte
	for _, img := range images {
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if w < 1 || w > 256 || h < 1 || h > 256 {
			return nil, fmt.Errorf("icon size %dx%d out of range", w, h)
		}
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			return nil, err
		}
		pngs = append(pngs, b.Bytes())
	}
	le := binary.LittleEndian
	var out bytes.Buffer
	binary.Write(&out, le, [3]uint16{0, 1, uint16(len(pngs))})
	off := 6 + 16*len(pngs)
	for i, p := range pngs {
		b := images[i].Bounds()
		binary.Write(&out, le, [4]uint8{dim(b.Dx()), dim(b.Dy()), 0, 0})
		binary.Write(&out, le, [2]uint16{1, 32})
		binary.Write(&out, le, [2]uint32{uint32(len(p)), uint32(off)})
		off += len(p)
	}
	for _, p := range pngs {
		out.Write(p)
	}
	return out.Bytes(), nil
}

// dim encodes an icon dimension (256 is stored as 0).
func dim(n int) uint8 {
	if n >= 256 {
		return 0
	}
	return uint8(n)
}

// IconResources converts an .ico file into RT_ICON resources (IDs firstID...) and one
// RT_GROUP_ICON resource with groupID, which Explorer shows as the application icon.
func IconResources(ico []byte, groupID, firstID uint16) ([]Resource, error) {
	le := binary.LittleEndian
	if len(ico) < 6 || le.Uint16(ico[0:]) != 0 || le.Uint16(ico[2:]) != 1 {
		return nil, errors.New("not an .ico file")
	}
	n := int(le.Uint16(ico[4:]))
	if n == 0 || len(ico) < 6+16*n {
		return nil, errors.New("truncated .ico file")
	}
	var res []Resource
	var group bytes.Buffer
	binary.Write(&group, le, [3]uint16{0, 1, uint16(n)})
	for i := 0; i < n; i++ {
		e := ico[6+16*i:]
		size, off := le.Uint32(e[8:]), le.Uint32(e[12:])
		if uint64(off)+uint64(size) > uint64(len(ico)) {
			return nil, errors.New("icon image outside the file")
		}
		id := firstID + uint16(i)
		res = append(res, Resource{Type: TypeIcon, ID: id, Lang: LangNeutral, Data: ico[off : off+size]})
		group.Write(e[:12]) // width, height, colors, reserved, planes, bit count, bytes in resource
		binary.Write(&group, le, id)
	}
	res = append(res, Resource{Type: TypeGroupIcon, ID: groupID, Lang: LangNeutral, Data: group.Bytes()})
	return res, nil
}
