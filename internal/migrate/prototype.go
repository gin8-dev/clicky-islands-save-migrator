// Package migrate contains the save migration logic.
//
// This file holds the v0.1 prototype algorithm, unchanged in behaviour. It finds keys by byte
// pattern and needs a fresh full-game save as its reference. M1/M2 replace it with a structural
// reader and an embedded reference (see docs/decisions.md); until then it is the reference
// implementation that the golden tests pin down.
package migrate

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	arrayHeader uint32 = 0x1001c // typed Array[String]
	dictHeader  uint32 = 0x5001b // typed Dictionary[String, int]
	// MaxSaveSize is the largest save file the tool accepts.
	MaxSaveSize = 128 << 20
)

type segment struct{ start, end int }

type status struct {
	name  string
	value int32
}

// Report summarises a migration.
type Report struct {
	Owned        int // artifacts owned (never changed)
	PoolBefore   int // artifact pool entries before
	PoolAfter    int // artifact pool entries after
	NewIDs       int // distinct artifact IDs added to the pool
	StatusBefore int // achievement entries before
	StatusAfter  int // achievement entries after
}

// Summary renders the report for humans.
func (r Report) Summary() string {
	return fmt.Sprintf("Owned artifacts: %d (unchanged)\nArtifact pool entries: %d -> %d\nDistinct artifact IDs restored: %d\nAchievement entries: %d -> %d",
		r.Owned, r.PoolBefore, r.PoolAfter, r.NewIDs, r.StatusBefore, r.StatusAfter)
}

func put(n uint32) []byte { return binary.LittleEndian.AppendUint32(nil, n) }

func word(b []byte, p int) (uint32, error) {
	if p < 0 || p > len(b)-4 {
		return 0, errors.New("truncated value")
	}
	return binary.LittleEndian.Uint32(b[p : p+4]), nil
}

func expect(b []byte, p int, n uint32) error {
	v, e := word(b, p)
	if e != nil {
		return e
	}
	if v != n {
		return fmt.Errorf("unexpected type at byte %d: %#x, expected %#x", p, v, n)
	}
	return nil
}

func encString(s string) []byte {
	b := append(put(4), put(uint32(len(s)))...)
	b = append(b, []byte(s)...)
	return append(b, make([]byte, (-len(s))&3)...)
}

func readString(b []byte, p int) (string, int, error) {
	if e := expect(b, p, 4); e != nil {
		return "", p, e
	}
	n, e := word(b, p+4)
	if e != nil || n > 4096 {
		return "", p, errors.New("invalid string length")
	}
	end := p + 8 + ((int(n) + 3) &^ 3)
	if end > len(b) {
		return "", p, errors.New("truncated string")
	}
	raw := b[p+8 : p+8+int(n)]
	if !utf8.Valid(raw) {
		return "", p, errors.New("invalid UTF-8")
	}
	return string(raw), end, nil
}

func key(b []byte, s string) (int, error) {
	k := encString(s)
	if bytes.Count(b, k) != 1 {
		return 0, fmt.Errorf("expected exactly one %s key", s)
	}
	return bytes.Index(b, k) + len(k), nil
}

func checkRoot(b []byte) error {
	if len(b) < 16 || len(b) > MaxSaveSize {
		return errors.New("unsupported save size")
	}
	if e := expect(b, 0, uint32(len(b)-4)); e != nil {
		return errors.New("invalid payload length")
	}
	if e := expect(b, 4, 0x1001b); e != nil {
		return e
	}
	return expect(b, 8, 4)
}

func readArray(b []byte, k, next string) (segment, []string, error) {
	var s segment
	p, e := key(b, k)
	if e != nil {
		return s, nil, e
	}
	s.start = p
	for i, v := range []uint32{arrayHeader, 4} {
		if e = expect(b, p+4*i, v); e != nil {
			return s, nil, e
		}
	}
	n, e := word(b, p+8)
	if e != nil || n > 10000 {
		return s, nil, errors.New("invalid array size")
	}
	p += 12
	a := make([]string, 0, n)
	for i := uint32(0); i < n; i++ {
		var v string
		v, p, e = readString(b, p)
		if e != nil {
			return s, nil, e
		}
		if !strings.HasSuffix(v, "_artifact") {
			return s, nil, fmt.Errorf("unexpected artifact ID %q", v)
		}
		a = append(a, v)
	}
	s.end = p
	v, _, e := readString(b, p)
	if e != nil || v != next {
		return s, nil, fmt.Errorf("unexpected boundary after %s", k)
	}
	return s, a, nil
}

func readStatus(b []byte) (segment, []status, error) {
	var s segment
	p, e := key(b, "achievements_status")
	if e != nil {
		return s, nil, e
	}
	s.start = p
	for i, v := range []uint32{dictHeader, 4, 2} {
		if e = expect(b, p+4*i, v); e != nil {
			return s, nil, e
		}
	}
	n, e := word(b, p+12)
	if e != nil || n > 1000 {
		return s, nil, errors.New("invalid status count")
	}
	p += 16
	a := make([]status, 0, n)
	seen := map[string]bool{}
	for i := uint32(0); i < n; i++ {
		var v string
		v, p, e = readString(b, p)
		if e != nil {
			return s, nil, e
		}
		if seen[v] || !strings.HasSuffix(v, "_achievement") {
			return s, nil, fmt.Errorf("invalid or duplicate achievement %q", v)
		}
		seen[v] = true
		if e = expect(b, p, 2); e != nil {
			return s, nil, e
		}
		x, e := word(b, p+4)
		if e != nil {
			return s, nil, e
		}
		p += 8
		a = append(a, status{v, int32(x)})
	}
	s.end = p
	v, _, e := readString(b, p)
	if e != nil || (v != "achievements_progress" && v != "max_current_achievements" && v != "achievements_meta") {
		return s, nil, errors.New("unexpected achievement dictionary boundary")
	}
	return s, a, nil
}

func encArray(a []string) []byte {
	b := append(put(arrayHeader), put(4)...)
	b = append(b, put(uint32(len(a)))...)
	for _, v := range a {
		b = append(b, encString(v)...)
	}
	return b
}

func encStatus(a []status) []byte {
	b := append(put(dictHeader), put(4)...)
	b = append(b, put(2)...)
	b = append(b, put(uint32(len(a)))...)
	for _, v := range a {
		b = append(b, encString(v.name)...)
		b = append(b, put(2)...)
		b = append(b, put(uint32(v.value))...)
	}
	return b
}

// Migrate repairs src using the fresh full-game save ref. It returns a nil output when nothing
// needs changing. src and ref are never modified.
func Migrate(src, ref []byte, fixAchievements bool) ([]byte, Report, error) {
	var r Report
	fail := func(e error) ([]byte, Report, error) { return nil, r, e }
	if e := checkRoot(src); e != nil {
		return fail(fmt.Errorf("source: %w", e))
	}
	if e := checkRoot(ref); e != nil {
		return fail(fmt.Errorf("fresh save: %w", e))
	}
	if bytes.Equal(src, ref) {
		return fail(errors.New("source and fresh save are identical"))
	}
	_, owned, e := readArray(src, "unlocked_artifacts", "artifacts_pool")
	if e != nil {
		return fail(e)
	}
	ps, pool, e := readArray(src, "artifacts_pool", "selected_artifacts_dict")
	if e != nil {
		return fail(e)
	}
	_, dOwned, e := readArray(ref, "unlocked_artifacts", "artifacts_pool")
	if e != nil {
		return fail(e)
	}
	_, dPool, e := readArray(ref, "artifacts_pool", "selected_artifacts_dict")
	if e != nil {
		return fail(e)
	}
	ss, st, e := readStatus(src)
	if e != nil {
		return fail(e)
	}
	_, ds, e := readStatus(ref)
	if e != nil {
		return fail(e)
	}
	dIDs := map[string]bool{}
	for _, v := range dPool {
		dIDs[v] = true
	}
	if len(dOwned) != 0 || len(dPool) != 210 || len(dIDs) != 45 || len(ds) != 45 {
		return fail(errors.New("fresh reference must have 0 owned artifacts, 210 pool entries, 45 distinct artifact IDs and 45 achievement definitions (observed save format)"))
	}
	for _, v := range ds {
		if v.value != 0 {
			return fail(errors.New("fresh reference contains non-default achievement statuses"))
		}
	}
	seen := map[string]bool{}
	for _, v := range append(append([]string{}, owned...), pool...) {
		if !dIDs[v] {
			return fail(fmt.Errorf("source contains unknown artifact %q", v))
		}
		seen[v] = true
	}
	merged := append([]string{}, pool...)
	added := map[string]bool{}
	for _, v := range dPool {
		if !seen[v] {
			merged = append(merged, v)
			added[v] = true
		}
	}
	known := map[string]bool{}
	for _, v := range ds {
		known[v.name] = true
	}
	existing := map[string]bool{}
	for _, v := range st {
		if !known[v.name] {
			return fail(fmt.Errorf("source contains unknown achievement %q", v.name))
		}
		existing[v.name] = true
	}
	ms := append([]status{}, st...)
	if fixAchievements {
		for _, v := range ds {
			if !existing[v.name] {
				ms = append(ms, v)
			}
		}
	}
	r = Report{len(owned), len(pool), len(merged), len(added), len(st), len(ms)}
	if len(merged) == len(pool) && len(ms) == len(st) {
		return nil, r, nil
	}
	type patch struct {
		s segment
		b []byte
	}
	patches := []patch{}
	if len(merged) != len(pool) {
		patches = append(patches, patch{ps, encArray(merged)})
	}
	if len(ms) != len(st) {
		patches = append(patches, patch{ss, encStatus(ms)})
	}
	sort.Slice(patches, func(i, j int) bool { return patches[i].s.start > patches[j].s.start })
	out := append([]byte{}, src...)
	for _, p := range patches {
		out = bytes.Join([][]byte{out[:p.s.start], p.b, out[p.s.end:]}, nil)
	}
	binary.LittleEndian.PutUint32(out, uint32(len(out)-4))
	if e = checkRoot(out); e != nil {
		return fail(e)
	}
	_, vp, e := readArray(out, "artifacts_pool", "selected_artifacts_dict")
	if e != nil || !equalStrings(vp, merged) {
		return fail(errors.New("pool validation failed"))
	}
	_, vo, e := readArray(out, "unlocked_artifacts", "artifacts_pool")
	if e != nil || !equalStrings(vo, owned) {
		return fail(errors.New("ownership validation failed"))
	}
	_, vs, e := readStatus(out)
	if e != nil || len(vs) != len(ms) {
		return fail(errors.New("achievement validation failed"))
	}
	for i := range vs {
		if vs[i] != ms[i] {
			return fail(errors.New("achievement validation failed"))
		}
	}
	return out, r, nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
