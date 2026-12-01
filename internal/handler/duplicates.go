package handler

import (
	"net/http"

	"scout-nav/internal/store"
)

type DuplicatesHandler struct{ st *store.Store }

func NewDuplicatesHandler(st *store.Store) *DuplicatesHandler {
	return &DuplicatesHandler{st: st}
}

func (h *DuplicatesHandler) List(w http.ResponseWriter, _ *http.Request) {
	groups, err := h.st.DuplicateGroups()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取重复项失败")
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

func (h *DuplicatesHandler) Resolve(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Keep   store.DuplicateEntry   `json:"keep"`
		Remove []store.DuplicateEntry `json:"remove"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Keep.Kind == "" || body.Keep.ID <= 0 || len(body.Remove) == 0 {
		writeErr(w, http.StatusBadRequest, "请指定保留项与要删除的重复项")
		return
	}
	done, err := h.st.ResolveDuplicates(body.Keep, body.Remove)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": done})
}
