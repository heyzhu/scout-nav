package handler

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"scout-nav/internal/config"
	"scout-nav/internal/store"
)

const sessionCookie = "scout_session"

type failRecord struct {
	count int
	until time.Time
}

type Auth struct {
	st       *store.Store
	cfg      config.Config
	mu       sync.RWMutex
	sessions map[string]time.Time
	failed   map[string]failRecord
}

func NewAuth(st *store.Store, cfg config.Config) *Auth {
	return &Auth{st: st, cfg: cfg, sessions: map[string]time.Time{}, failed: map[string]failRecord{}}
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashCode(salt, code string) string {
	sum := sha256.Sum256([]byte(salt + ":" + code))
	return hex.EncodeToString(sum[:])
}

func (a *Auth) Configured() bool {
	v, ok, err := a.st.GetSetting("access_code_hash")
	return err == nil && ok && v != ""
}

func (a *Auth) CheckCode(code string) bool {
	salt, ok, err := a.st.GetSetting("salt")
	if err != nil || !ok {
		return false
	}
	want, ok, err := a.st.GetSetting("access_code_hash")
	if err != nil || !ok {
		return false
	}
	got := hashCode(salt, code)
	return subtle.ConstantTimeCompare([]byte(want), []byte(got)) == 1
}

func (a *Auth) setCode(code string) error {
	salt := randomHex(16)
	if err := a.st.SetSetting("salt", salt); err != nil {
		return err
	}
	return a.st.SetSetting("access_code_hash", hashCode(salt, code))
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (a *Auth) rateLimited(ip string) bool {
	a.mu.RLock()
	rec := a.failed[ip]
	a.mu.RUnlock()
	return rec.until.After(time.Now())
}

func (a *Auth) markFailed(ip string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	rec := a.failed[ip]
	if time.Now().After(rec.until) {
		rec = failRecord{}
	}
	rec.count++
	if rec.count >= 5 {
		rec.until = time.Now().Add(10 * time.Minute)
		rec.count = 0
	}
	a.failed[ip] = rec
}

func (a *Auth) clearFailed(ip string) {
	a.mu.Lock()
	delete(a.failed, ip)
	a.mu.Unlock()
}

func (a *Auth) issue(w http.ResponseWriter, r *http.Request) {
	token := randomHex(32)
	a.mu.Lock()
	a.sessions[token] = time.Now().Add(a.cfg.SessionTTL)
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(a.cfg.BaseURL, "https://"),
		Expires:  time.Now().Add(a.cfg.SessionTTL),
		MaxAge:   int(a.cfg.SessionTTL.Seconds()),
	})
}

func (a *Auth) Valid(token string) bool {
	if token == "" {
		return false
	}
	a.mu.RLock()
	exp, ok := a.sessions[token]
	a.mu.RUnlock()
	if !ok {
		return false
	}
	if exp.Before(time.Now()) {
		a.mu.Lock()
		delete(a.sessions, token)
		a.mu.Unlock()
		return false
	}
	return true
}

func (a *Auth) token(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (a *Auth) Authenticated(r *http.Request) bool { return a.Valid(a.token(r)) }

func (a *Auth) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.Authenticated(r) {
			writeErr(w, http.StatusUnauthorized, "请先登录")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (a *Auth) Setup(w http.ResponseWriter, r *http.Request) {
	if a.Configured() {
		writeErr(w, http.StatusConflict, "访问码已设置")
		return
	}
	var body struct {
		Code    string `json:"code"`
		Confirm string `json:"confirm"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if len(body.Code) < 4 {
		writeErr(w, http.StatusBadRequest, "访问码至少 4 位")
		return
	}
	if body.Code != body.Confirm {
		writeErr(w, http.StatusBadRequest, "两次输入的访问码不一致")
		return
	}
	if err := a.setCode(body.Code); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	a.issue(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	if !a.Configured() {
		writeErr(w, http.StatusConflict, "尚未设置访问码")
		return
	}
	ip := clientIP(r)
	if a.rateLimited(ip) {
		writeErr(w, http.StatusTooManyRequests, "尝试次数过多，请 10 分钟后再试")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !a.CheckCode(body.Code) {
		a.markFailed(ip)
		writeErr(w, http.StatusUnauthorized, "访问码错误")
		return
	}
	a.clearFailed(ip)
	a.issue(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Auth) Logout(w http.ResponseWriter, r *http.Request) {
	token := a.token(r)
	a.mu.Lock()
	delete(a.sessions, token)
	a.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Auth) Password(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if !a.CheckCode(body.Old) {
		writeErr(w, http.StatusUnauthorized, "当前访问码错误")
		return
	}
	if len(body.New) < 4 {
		writeErr(w, http.StatusBadRequest, "新访问码至少 4 位")
		return
	}
	if err := a.setCode(body.New); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *Auth) Status(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"setup":         a.Configured(),
		"authenticated": a.Authenticated(r),
	})
}
