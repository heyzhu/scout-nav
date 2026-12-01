package handler

import (
	"net/http"

	"scout-nav/internal/store"
)

type CategoryHandler struct{ st *store.Store }

func NewCategoryHandler(st *store.Store) *CategoryHandler { return &CategoryHandler{st: st} }

func (h *CategoryHandler) List(w http.ResponseWriter, _ *http.Request) {
	items, err := h.st.ListCategories()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取分类失败")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *CategoryHandler) PublicList(w http.ResponseWriter, _ *http.Request) {
	items, err := h.st.ListPublicCategories()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取分类失败")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *CategoryHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name       string `json:"name"`
		Icon       string `json:"icon"`
		Private    bool   `json:"private"`
		LimitCount int    `json:"limit_count"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		writeErr(w, http.StatusBadRequest, "请填写分类名称")
		return
	}
	if body.LimitCount < 0 {
		body.LimitCount = 0
	}
	id, err := h.st.CreateCategory(body.Name, body.Icon, body.Private, body.LimitCount)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建失败")
		return
	}
	c, _ := h.st.GetCategory(id)
	writeJSON(w, http.StatusCreated, c)
}

func (h *CategoryHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "分类 ID 无效")
		return
	}
	var body struct {
		Name       string `json:"name"`
		Icon       string `json:"icon"`
		Private    bool   `json:"private"`
		LimitCount int    `json:"limit_count"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Name == "" {
		writeErr(w, http.StatusBadRequest, "请填写分类名称")
		return
	}
	if body.LimitCount < 0 {
		body.LimitCount = 0
	}
	if err := h.st.UpdateCategory(id, body.Name, body.Icon, body.Private, body.LimitCount); err != nil {
		writeErr(w, http.StatusNotFound, "分类不存在")
		return
	}
	c, _ := h.st.GetCategory(id)
	writeJSON(w, http.StatusOK, c)
}

func (h *CategoryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "分类 ID 无效")
		return
	}
	if err := h.st.DeleteCategory(id); err != nil {
		writeErr(w, http.StatusNotFound, "分类不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *CategoryHandler) Reorder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := h.st.ReorderCategories(body.IDs); err != nil {
		writeErr(w, http.StatusInternalServerError, "排序保存失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
