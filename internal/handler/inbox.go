package handler

import (
	"net/http"

	"scout-nav/internal/store"
)

type InboxHandler struct{ st *store.Store }

func NewInboxHandler(st *store.Store) *InboxHandler { return &InboxHandler{st: st} }

func (h *InboxHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.st.ListInbox(q.Get("status"), q.Get("hostname"), q.Get("browser"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取收件箱失败")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *InboxHandler) Stats(w http.ResponseWriter, _ *http.Request) {
	stats, err := h.st.InboxStats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取统计失败")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (h *InboxHandler) Patch(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "条目 ID 无效")
		return
	}
	var body struct {
		Action           string `json:"action"`
		TargetCategoryID int64  `json:"target_category_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	switch body.Action {
	case "file":
		if body.TargetCategoryID <= 0 {
			writeErr(w, http.StatusBadRequest, "请选择目标分类")
			return
		}
		bookmarkID, err := h.st.FileIntoBookmarks(id, body.TargetCategoryID)
		if err != nil {
			writeErr(w, http.StatusNotFound, "条目不存在或归类失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bookmark_id": bookmarkID})
	case "ignore":
		if err := h.st.SetInboxStatus(id, "ignored", nil); err != nil {
			writeErr(w, http.StatusNotFound, "条目不存在")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	case "restore":
		if err := h.st.SetInboxStatus(id, "pending", nil); err != nil {
			writeErr(w, http.StatusNotFound, "条目不存在")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	default:
		writeErr(w, http.StatusBadRequest, "未知操作")
	}
}

func (h *InboxHandler) Batch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs              []int64 `json:"ids"`
		Action           string  `json:"action"`
		TargetCategoryID int64   `json:"target_category_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if body.Action == "file" && body.TargetCategoryID <= 0 {
		writeErr(w, http.StatusBadRequest, "请选择目标分类")
		return
	}
	done, err := h.st.BatchInbox(body.IDs, body.Action, body.TargetCategoryID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"done": done})
}

// Dedupe 一键处理重复：导航页有的，收件箱重复项忽略；导航页没有的只保留一条。
func (h *InboxHandler) Dedupe(w http.ResponseWriter, _ *http.Request) {
	ignored, err := h.st.AutoResolveDuplicates()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "处理重复失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ignored": ignored})
}

// Duplicates 返回收件箱内部按归一化 URL 聚成的重复组，供界面合并。
func (h *InboxHandler) Duplicates(w http.ResponseWriter, _ *http.Request) {
	groups, err := h.st.InboxDuplicates()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取重复项失败")
		return
	}
	writeJSON(w, http.StatusOK, groups)
}

// Merge 把多余重复项合并到保留项，写 inbox_merges 可追溯。
func (h *InboxHandler) Merge(w http.ResponseWriter, r *http.Request) {
	var body struct {
		KeptID    int64   `json:"kept_id"`
		MergedIDs []int64 `json:"merged_ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	done, err := h.st.MergeInboxDuplicates(body.KeptID, body.MergedIDs)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"merged": done})
}
