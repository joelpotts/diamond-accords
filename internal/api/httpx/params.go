package httpx

import (
	"net/http"
	"strconv"
)

// ParseLimitOffset reads ?limit= and ?offset= for list endpoints. A
// missing limit is defaultLimit; a limit above maxLimit is clamped to it. A
// limit below 1, a negative offset or a non-number is a 400 bad_request.
func ParseLimitOffset(r *http.Request, defaultLimit, maxLimit int) (limit, offset int, err error) {
	q := r.URL.Query()
	limit = defaultLimit
	if s := q.Get("limit"); s != "" {
		if limit, err = strconv.Atoi(s); err != nil || limit < 1 {
			return 0, 0, BadRequest("limit %q: want a whole number of at least 1", s)
		}
	}
	if s := q.Get("offset"); s != "" {
		if offset, err = strconv.Atoi(s); err != nil || offset < 0 {
			return 0, 0, BadRequest("offset %q: want a whole number of at least 0", s)
		}
	}
	return min(limit, maxLimit), offset, nil
}

// ParseCursor reads a seq cursor, e.g. ?after=120 for event pages: results
// start after that seq. A missing cursor is 0 (from the start); a negative
// value or a non-number is a 400 bad_request.
func ParseCursor(r *http.Request, name string) (int64, error) {
	s := r.URL.Query().Get(name)
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, BadRequest("%s %q: want a whole number of at least 0", name, s)
	}
	return n, nil
}
