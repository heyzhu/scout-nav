package middleware

import (
	"compress/gzip"
	"net/http"
	"strconv"
	"strings"
)

// Gzip 对 JSON / HTML / JS / CSS 等文本响应做压缩。
// 图标已改为独立图片地址，接口主体都在几十 KB 量级，压缩后通常只剩 1/5。
func Gzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || strings.HasPrefix(r.URL.Path, "/download/") {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{ResponseWriter: w}
		defer gw.Close()
		next.ServeHTTP(gw, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	decided     bool
	compressing bool
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if !w.decided {
		w.decide(code)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *gzipResponseWriter) Write(b []byte) (int, error) {
	if !w.decided {
		w.decide(http.StatusOK)
	}
	if w.compressing {
		return w.gz.Write(b)
	}
	return w.ResponseWriter.Write(b)
}

func (w *gzipResponseWriter) Flush() {
	if w.compressing {
		_ = w.gz.Flush()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *gzipResponseWriter) Close() {
	if w.gz != nil {
		_ = w.gz.Close()
	}
}

func (w *gzipResponseWriter) decide(code int) {
	w.decided = true
	if code == http.StatusNoContent || code == http.StatusNotModified {
		return
	}
	if w.Header().Get("Content-Encoding") != "" {
		return
	}
	if !compressible(w.Header().Get("Content-Type")) {
		return
	}
	// 过小的响应压缩收益不抵开销，直接放行。
	if n, err := strconv.Atoi(w.Header().Get("Content-Length")); err == nil && n < 512 {
		return
	}
	w.Header().Del("Content-Length")
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Add("Vary", "Accept-Encoding")
	w.gz = gzip.NewWriter(w.ResponseWriter)
	w.compressing = true
}

func compressible(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if ct == "" {
		return false
	}
	switch {
	case strings.HasPrefix(ct, "text/"):
		return true
	case strings.HasPrefix(ct, "application/json"),
		strings.HasPrefix(ct, "application/javascript"),
		strings.HasPrefix(ct, "application/xml"),
		strings.HasPrefix(ct, "application/manifest+json"),
		strings.HasPrefix(ct, "image/svg+xml"):
		return true
	}
	return false
}
