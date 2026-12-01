package handler

import (
	"net/http"

	"scout-nav/internal/store"
)

type ReleaseHandler struct{ st *store.Store }

func NewReleaseHandler(st *store.Store) *ReleaseHandler { return &ReleaseHandler{st: st} }

func (h *ReleaseHandler) Latest(w http.ResponseWriter, _ *http.Request) {
	r, err := h.st.LatestRelease()
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"version": "0.4.3", "notes": "", "file_name": "", "sha256": ""})
		return
	}
	writeJSON(w, http.StatusOK, r)
}
