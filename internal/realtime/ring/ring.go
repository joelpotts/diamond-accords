// Package ring is a fixed-capacity buffer of the latest values of a
// sequence, indexed by their seq: the hub keeps each game's last ~500
// encoded frames in one so a reconnecting viewer can resume from
// Last-Event-ID (§11.5).
package ring

// Buffer keeps the last Cap values pushed. Seqs must be pushed in order,
// with no gaps (a game's event seqs). Not safe for concurrent use: the
// hub's topic lock guards it.
type Buffer[T any] struct {
	vals   []T
	start  int   // index of the oldest value
	n      int   // values held
	oldest int64 // seq of vals[start]; 0 when empty
}

// New returns an empty buffer holding up to capacity values.
func New[T any](capacity int) *Buffer[T] {
	if capacity < 1 {
		capacity = 1
	}
	return &Buffer[T]{vals: make([]T, capacity)}
}

// Cap is the capacity.
func (b *Buffer[T]) Cap() int { return len(b.vals) }

// Len is how many values are held.
func (b *Buffer[T]) Len() int { return b.n }

// OldestSeq is the seq of the oldest value held, 0 when empty.
func (b *Buffer[T]) OldestSeq() int64 { return b.oldest }

// LatestSeq is the seq of the newest value held, 0 when empty.
func (b *Buffer[T]) LatestSeq() int64 {
	if b.n == 0 {
		return 0
	}
	return b.oldest + int64(b.n) - 1
}

// Push adds the value for seq, which must follow the latest (or start the
// buffer). It panics otherwise: a gap would make Since lie.
func (b *Buffer[T]) Push(seq int64, v T) {
	switch {
	case b.n == 0:
		b.oldest = seq
	case seq != b.LatestSeq()+1:
		panic("ring: seq out of order")
	}
	if b.n < len(b.vals) {
		b.vals[(b.start+b.n)%len(b.vals)] = v
		b.n++
		return
	}
	b.vals[b.start] = v // overwrite the oldest
	b.start = (b.start + 1) % len(b.vals)
	b.oldest++
}

// Since returns the values with seq > after, oldest first. ok is false
// when values after `after` have already been dropped (after <
// OldestSeq-1): the caller must fetch the missing ones elsewhere. An empty
// buffer, or after >= LatestSeq, returns nothing with ok true.
func (b *Buffer[T]) Since(after int64) (vals []T, ok bool) {
	if b.n == 0 || after >= b.LatestSeq() {
		return nil, true
	}
	if after < b.oldest-1 {
		return nil, false
	}
	skip := int(max(0, after-b.oldest+1))
	return b.slice(skip, b.n), true
}

// Last returns up to n of the newest values, oldest first.
func (b *Buffer[T]) Last(n int) []T {
	n = min(max(n, 0), b.n)
	return b.slice(b.n-n, b.n)
}

// All returns every value held, oldest first.
func (b *Buffer[T]) All() []T { return b.slice(0, b.n) }

// slice copies values [from, to) counted from the oldest.
func (b *Buffer[T]) slice(from, to int) []T {
	out := make([]T, 0, to-from)
	for i := from; i < to; i++ {
		out = append(out, b.vals[(b.start+i)%len(b.vals)])
	}
	return out
}
