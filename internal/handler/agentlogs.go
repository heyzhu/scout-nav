package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"scout-nav/internal/store"
)

// ── 采集端上报（访问码鉴权，与 ping/bookmarks 一致） ──────────

type agentLogsPayload struct {
	AgentType    string               `json:"agent_type"`
	AgentVersion string               `json:"agent_version"`
	AccessCode   string               `json:"access_code"`
	Hostname     string               `json:"hostname"`
	Logs         []store.AgentLogEntry `json:"logs"`
}

// logLimiter 对上报接口做轻量限流：同一 IP 每分钟最多 30 次。
// 日志是排查手段，不该被高频刷爆表；正常客户端每次批量上报，远低于这个阈值。
type logLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newLogLimiter() *logLimiter { return &logLimiter{hits: map[string][]time.Time{}} }

func (l *logLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cut := now.Add(-time.Minute)
	recent := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if t.After(cut) {
			recent = append(recent, t)
		}
	}
	if len(recent) >= 30 {
		l.hits[ip] = recent
		return false
	}
	l.hits[ip] = append(recent, now)
	return true
}

func (h *AgentHandler) Logs(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "读取日志内容失败")
		return
	}
	var p agentLogsPayload
	if err := json.Unmarshal(data, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON 格式错误")
		return
	}
	if !h.authorized(r, p.AccessCode) {
		writeErr(w, http.StatusUnauthorized, "访问码无效")
		return
	}
	if !h.logLimiter.allow(clientIP(r)) {
		writeErr(w, http.StatusTooManyRequests, "日志上报过于频繁，请稍后再试")
		return
	}
	if p.Hostname == "" {
		p.Hostname = "unknown-host"
	}
	received, err := h.st.InsertAgentLogs(p.AgentType, p.AgentVersion, p.Hostname, p.Logs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "日志写入失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "received": received})
}

// ── 后台只读日志视图 ────────────────────────────────────────

type AgentLogsAdminHandler struct{ st *store.Store }

func NewAgentLogsAdminHandler(st *store.Store) *AgentLogsAdminHandler {
	return &AgentLogsAdminHandler{st: st}
}

func (h *AgentLogsAdminHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	logs, err := h.st.ListAgentLogs(store.AgentLogFilter{
		AgentType: q.Get("agent_type"),
		Level:     q.Get("level"),
		Hostname:  q.Get("hostname"),
		Since:     q.Get("since"),
		Limit:     atoiDefault(q.Get("limit"), 200),
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取日志失败")
		return
	}
	writeJSON(w, http.StatusOK, logs)
}

func (h *AgentLogsAdminHandler) Clear(w http.ResponseWriter, _ *http.Request) {
	if err := h.st.ClearAgentLogs(); err != nil {
		writeErr(w, http.StatusInternalServerError, "清空日志失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *AgentLogsAdminHandler) Merges(w http.ResponseWriter, _ *http.Request) {
	rows, err := h.st.ListInboxMerges()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取合并记录失败")
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// atoiDefault 避免为可选查询参数引入额外依赖。
func atoiDefault(s string, fallback int) int {
	n := 0
	for _, c := range strings.TrimSpace(s) {
		if c < '0' || c > '9' {
			return fallback
		}
		n = n*10 + int(c-'0')
		if n > 100000 {
			return fallback
		}
	}
	if n == 0 {
		return fallback
	}
	return n
}
