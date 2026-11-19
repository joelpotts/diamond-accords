package ring

import (
	"slices"
	"testing"
)

func seqs(b *Buffer[int64], from, to int64) {
	for s := from; s <= to; s++ {
		b.Push(s, s)
	}
}

func TestEmpty(t *testing.T) {
	b := New[int64](3)
	if v, ok := b.Since(0); v != nil || !ok || b.Len() != 0 || b.OldestSeq() != 0 || b.LatestSeq() != 0 || len(b.Last(5)) != 0 {
		t.Fatalf("empty buffer: %v %v", v, ok)
	}
}

func TestWraparoundAndSince(t *testing.T) {
	b := New[int64](5)
	seqs(b, 1, 12) // holds 8..12
	if b.OldestSeq() != 8 || b.LatestSeq() != 12 || b.Len() != 5 {
		t.Fatalf("oldest %d latest %d len %d", b.OldestSeq(), b.LatestSeq(), b.Len())
	}
	for _, tc := range []struct {
		after int64
		want  []int64
		ok    bool
	}{
		{6, nil, false},                      // 7 is gone
		{7, []int64{8, 9, 10, 11, 12}, true}, // oldest-1: everything
		{8, []int64{9, 10, 11, 12}, true},
		{11, []int64{12}, true},
		{12, nil, true}, // up to date
		{20, nil, true},
	} {
		got, ok := b.Since(tc.after)
		if ok != tc.ok || !slices.Equal(got, tc.want) {
			t.Errorf("Since(%d) = %v %v, want %v %v", tc.after, got, ok, tc.want, tc.ok)
		}
	}
	if got := b.Last(2); !slices.Equal(got, []int64{11, 12}) {
		t.Errorf("Last(2) = %v", got)
	}
	if got := b.Last(99); !slices.Equal(got, []int64{8, 9, 10, 11, 12}) {
		t.Errorf("Last(99) = %v", got)
	}
}

func TestStartsAtAnySeq(t *testing.T) {
	b := New[int64](3)
	seqs(b, 101, 102)
	if got, ok := b.Since(100); !ok || !slices.Equal(got, []int64{101, 102}) {
		t.Fatalf("%v %v", got, ok)
	}
}

func TestPushOutOfOrderPanics(t *testing.T) {
	b := New[int64](3)
	b.Push(1, 1)
	defer func() {
		if recover() == nil {
			t.Fatal("no panic for a gap")
		}
	}()
	b.Push(3, 3)
}
