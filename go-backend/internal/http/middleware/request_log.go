package middleware

import (
	"bufio"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

// Unwrap preserves ResponseController features such as per-response deadlines.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hj.Hijack()
}

func (w *statusWriter) FlushError() error {
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *statusWriter) Flush() {
	_ = w.FlushError()
}

func (w *statusWriter) ReadFrom(r io.Reader) (int64, error) {
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(r)
	}
	return io.Copy(w.ResponseWriter, r)
}

func (w *statusWriter) Push(target string, opts *http.PushOptions) error {
	if p, ok := w.ResponseWriter.(http.Pusher); ok {
		return p.Push(target, opts)
	}
	return http.ErrNotSupported
}

const slowRequestLogThreshold = time.Second

func shouldLogHTTPRequest(path string, status int) bool {
	if status >= 400 {
		return true
	}
	verbose := strings.ToLower(strings.TrimSpace(os.Getenv("DX3FV_VERBOSE_LOG")))
	if verbose == "1" || verbose == "true" || verbose == "yes" {
		return true
	}
	switch path {
	case "/flow/upload", "/flow/config", "/flow/test",
		"/system-info",
		"/api/v1/config/list", "/api/v1/config/get", "/api/v1/public/config/get",
		"/api/v1/node/list", "/api/v1/tunnel/list", "/api/v1/forward/list",
		"/api/v1/forward-page-group/list", "/api/v1/ix-route/list", "/api/v1/ix-path/list",
		"/api/v1/ix-port/pool/list", "/api/v1/ix-port/resource/list", "/api/v1/ix-port/lease/list",
		"/api/v1/business-health/list", "/api/v1/announcement/get",
		"/api/v1/system/version", "/api/v1/system/upgrade/status", "/api/v1/system/storage",
		"/api/v1/user/package", "/api/v1/monitor/nodes", "/api/v1/monitor/tunnels":
		return false
	default:
		return true
	}
}

func RequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(sw, r)
		elapsed := time.Since(start)
		isLongLivedWS := r.URL.Path == "/system-info" && sw.status < 400
		if (!isLongLivedWS && elapsed >= slowRequestLogThreshold) || shouldLogHTTPRequest(r.URL.Path, sw.status) {
			log.Printf("%s %s -> %d (%s)", r.Method, r.URL.Path, sw.status, elapsed.String())
		}
	})
}
