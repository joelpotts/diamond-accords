// Package middleware holds the API's HTTP middleware. Each is a plain
// func(http.Handler) http.Handler. api.New chains them in a fixed order:
//
//	Recover → RequestID → Logger → routes
//
// None buffers a response, and the one ResponseWriter wrapper (statusWriter)
// passes flushes and deadlines through, so SSE handlers (E5) work behind
// all of them.
package middleware

import "net/http"

// statusWriter records the status and bytes written. It doesn't buffer.
//
// http.ResponseController looks for FlushError (or Flush) on the writer
// itself, then follows Unwrap. statusWriter implements FlushError so a
// flush counts as writing the headers, and Unwrap for everything else
// (SetWriteDeadline, Hijack, ...).
type statusWriter struct {
	http.ResponseWriter
	status int // 0 until the headers are sent
	bytes  int64
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

// FlushError flushes through to the real writer. A successful flush sends
// the headers, so it counts as a 200 if nothing set a status; a failed one
// (the writer can't flush) leaves the status for the error response.
func (w *statusWriter) FlushError() error {
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if err == nil && w.status == 0 {
		w.status = http.StatusOK
	}
	return err
}

// Flush is for handlers that type-assert http.Flusher.
func (w *statusWriter) Flush() { _ = w.FlushError() }

// Unwrap gives http.ResponseController the real writer.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// wrap returns w as a *statusWriter, reusing it if it already is one.
func wrap(w http.ResponseWriter) *statusWriter {
	if sw, ok := w.(*statusWriter); ok {
		return sw
	}
	return &statusWriter{ResponseWriter: w}
}
