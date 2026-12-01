package migrate

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

func fixture(owned, pool []string, st []status) []byte {
	b := append(put(0), put(0x1001b)...)
	b = append(b, put(4)...)
	b = append(b, put(4)...)
	b = append(b, encString("unlocked_artifacts")...)
	b = append(b, encArray(owned)...)
	b = append(b, encString("artifacts_pool")...)
	b = append(b, encArray(pool)...)
	b = append(b, encString("selected_artifacts_dict")...)
	b = append(b, put(0x5001b)...)
	b = append(b, put(2)...)
	b = append(b, put(4)...)
	b = append(b, put(0)...)
	b = append(b, encString("achievements_status")...)
	b = append(b, encStatus(st)...) // add a fifth root field
	binary.LittleEndian.PutUint32(b[12:], 5)
	b = append(b, encString("max_current_achievements")...)
	b = append(b, put(2)...)
	b = append(b, put(3)...)
	binary.LittleEndian.PutUint32(b, uint32(len(b)-4))
	return b
}

func TestMigration(t *testing.T) {
	var pool, owned []string
	var defaults, old []status
	for i := 0; i < 45; i++ {
		a := fmt.Sprintf("item_%d_artifact", i)
		n := 4
		if i < 30 {
			n = 5
		}
		for j := 0; j < n; j++ {
			pool = append(pool, a)
		}
		s := status{fmt.Sprintf("item_%d_achievement", i), 0}
		defaults = append(defaults, s)
		if i < 32 {
			old = append(old, status{s.name, 3})
		}
		if i < 10 {
			owned = append(owned, a)
		}
	}
	src := fixture(owned, nil, old)
	don := fixture(nil, pool, defaults)
	copySrc := append([]byte{}, src...)
	out, r, e := Migrate(src, don, true)
	if e != nil {
		t.Fatal(e)
	}
	if r.PoolAfter != 160 || r.NewIDs != 35 || r.StatusAfter != 45 || !bytes.Equal(src, copySrc) {
		t.Fatal(r)
	}
	_, st, e := readStatus(out)
	if e != nil || st[0].value != 3 || st[44].value != 0 {
		t.Fatal(st, e)
	}
	out2, _, e := Migrate(out, don, true)
	if e != nil || out2 != nil {
		t.Fatal("not idempotent", e)
	}
	out3, r, e := Migrate(src, don, false)
	if e != nil || out3 == nil || r.StatusAfter != 32 {
		t.Fatal(r, e)
	}
	partial := fixture(owned, []string{pool[50], pool[50]}, old)
	_, r, e = Migrate(partial, don, false)
	if e != nil || r.PoolAfter != 157 || r.NewIDs != 34 {
		t.Fatal(r, e)
	}
	bad := append([]byte{}, don...)
	bad[0]++
	if _, _, e = Migrate(src, bad, true); e == nil {
		t.Fatal("accepted malformed length")
	}
	if _, _, e = Migrate(src, fixture(nil, pool[:209], defaults), true); e == nil {
		t.Fatal("accepted incomplete reference")
	}
}
