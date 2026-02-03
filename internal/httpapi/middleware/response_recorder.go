package middleware

import (
	"bufio"
	"errors"
	"net"
	"net/http"
)

type responseRecorder struct {
	http.ResponseWriter
	status    int
	bytes     int64
	bodyLimit int
	body      []byte
}

func newResponseRecorder(w http.ResponseWriter, bodyLimit int) *responseRecorder {
	if bodyLimit < 0 {
		bodyLimit = 0
	}
	return &responseRecorder{ResponseWriter: w, bodyLimit: bodyLimit}
}

func (r *responseRecorder) Status() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}

func (r *responseRecorder) Bytes() int64 { return r.bytes }

func (r *responseRecorder) PeekBody() []byte { return r.body }

func (r *responseRecorder) WriteHeader(statusCode int) {
	if r.status == 0 {
		r.status = statusCode
	}
	r.ResponseWriter.WriteHeader(statusCode)
}

func (r *responseRecorder) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}

	if r.bodyLimit > 0 && len(r.body) < r.bodyLimit && len(p) > 0 {
		remaining := r.bodyLimit - len(r.body)
		if remaining > 0 {
			if len(p) <= remaining {
				r.body = append(r.body, p...)
			} else {
				r.body = append(r.body, p[:remaining]...)
			}
		}
	}

	n, err := r.ResponseWriter.Write(p)
	r.bytes += int64(n)
	return n, err
}

func (r *responseRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *responseRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := r.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("hijacker not supported")
	}
	return h.Hijack()
}

func (r *responseRecorder) Push(target string, opts *http.PushOptions) error {
	p, ok := r.ResponseWriter.(http.Pusher)
	if !ok {
		return http.ErrNotSupported
	}
	return p.Push(target, opts)
}

