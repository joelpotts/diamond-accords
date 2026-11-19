// Package ssetest reads text/event-stream bodies in tests (E5.3, E5.4,
// E5.6): each message becomes a Record, read with a deadline.
package ssetest

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"time"
)

// Record is one SSE message: the lines up to a blank line.
type Record struct {
	ID      string
	HasID   bool // an id: line was present (ID may still be "")
	Event   string
	Data    string // data: lines joined with "\n"
	Retry   string
	Comment string // the text of ": ..." lines, e.g. "keepalive"
}

// IsComment reports a comment-only record, like a keepalive.
func (r Record) IsComment() bool {
	return r.Comment != "" && !r.HasID && r.Event == "" && r.Data == "" && r.Retry == ""
}

// ErrTimeout is returned by Next when no record arrives in time.
var ErrTimeout = errors.New("ssetest: no record before the deadline")

// Reader parses a stream in the background.
type Reader struct {
	recs chan Record
	err  error // set before recs is closed
}

// NewReader starts reading body. It reads until EOF or an error; close
// the body to stop it.
func NewReader(body io.Reader) *Reader {
	r := &Reader{recs: make(chan Record, 1024)}
	go r.run(body)
	return r
}

func (r *Reader) run(body io.Reader) {
	defer close(r.recs)
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 64<<10), 16<<20) // snapshots are long lines
	var rec Record
	var data []string
	started := false
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			if started {
				rec.Data = strings.Join(data, "\n")
				r.recs <- rec
			}
			rec, data, started = Record{}, nil, false
			continue
		}
		started = true
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "":
			rec.Comment = value
		case "id":
			rec.ID, rec.HasID = value, true
		case "event":
			rec.Event = value
		case "data":
			data = append(data, value)
		case "retry":
			rec.Retry = value
		}
	}
	r.err = sc.Err()
	if r.err == nil {
		r.err = io.EOF
	}
}

// Next returns the next record, ErrTimeout, or the error that ended the
// stream (io.EOF when it ended cleanly).
func (r *Reader) Next(timeout time.Duration) (Record, error) {
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case rec, ok := <-r.recs:
		if !ok {
			return Record{}, r.err
		}
		return rec, nil
	case <-t.C:
		return Record{}, ErrTimeout
	}
}

// NextEvent is Next, skipping comments (keepalives).
func (r *Reader) NextEvent(timeout time.Duration) (Record, error) {
	deadline := time.Now().Add(timeout)
	for {
		rec, err := r.Next(time.Until(deadline))
		if err != nil || !rec.IsComment() {
			return rec, err
		}
	}
}
