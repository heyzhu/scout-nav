package handler

import (
	"net/http"

	"scout-nav/internal/store"
)

type UIPreferencesHandler struct{ st *store.Store }

func NewUIPreferencesHandler(st *store.Store) *UIPreferencesHandler {
	return &UIPreferencesHandler{st: st}
}

func (h *UIPreferencesHandler) Get(w http.ResponseWriter, _ *http.Request) {
	prefs, err := h.st.GetUiPreferences()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取界面偏好失败")
		return
	}
	writeJSON(w, http.StatusOK, prefs)
}

func (h *UIPreferencesHandler) Update(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := h.st.SetUiPreferences(body); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存界面偏好失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
