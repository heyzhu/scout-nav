package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"scout-nav/internal/config"
	"scout-nav/internal/store"
)

type AgentHandler struct {
	auth       *Auth
	st         *store.Store
	cfg        config.Config
	logLimiter *logLimiter
}

func NewAgentHandler(auth *Auth, st *store.Store, cfg config.Config) *AgentHandler {
	return &AgentHandler{auth: auth, st: st, cfg: cfg, logLimiter: newLogLimiter()}
}

type agentPayload struct {
	AgentVersion string             `json:"agent_version"`
	AccessCode   string             `json:"access_code"`
	Hostname     string             `json:"hostname"`
	Browsers     []store.UploadBrowser `json:"browsers"`
}

func (h *AgentHandler) authorized(r *http.Request, bodyCode string) bool {
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		return header != "Bearer " && h.auth.CheckCode(strings.TrimPrefix(header, "Bearer "))
	}
	return bodyCode != "" && h.auth.CheckCode(bodyCode)
}

func (h *AgentHandler) Ping(w http.ResponseWriter, r *http.Request) {
	var body struct{ AccessCode string `json:"access_code"` }
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
	if !h.authorized(r, body.AccessCode) {
		writeErr(w, http.StatusUnauthorized, "访问码无效")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "version": h.cfg.AgentVersion, "server": "1.0.0",
	})
}

func (h *AgentHandler) Upload(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 10<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "读取上传内容失败")
		return
	}
	var p agentPayload
	if err := json.Unmarshal(data, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON 格式错误")
		return
	}
	if !h.authorized(r, p.AccessCode) {
		writeErr(w, http.StatusUnauthorized, "访问码无效")
		return
	}
	if p.Hostname == "" {
		p.Hostname = "unknown-host"
	}
	count := 0
	for _, b := range p.Browsers {
		count += len(b.Items)
	}
	if count > 5000 || len(data) > 8<<20 {
		writeErr(w, http.StatusRequestEntityTooLarge, "单次上传条目过多或文件过大")
		return
	}
	added, duplicated, err := h.st.InsertUpload(p.Hostname, p.Browsers)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "入库失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"received": added, "duplicates": duplicated, "ok": true})
}
