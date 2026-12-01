package handler

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"scout-nav/internal/store"
)

type BookmarkHandler struct{ st *store.Store }

func NewBookmarkHandler(st *store.Store) *BookmarkHandler { return &BookmarkHandler{st: st} }

// 图标存在 icon 字段里（data URI），直接随列表返回会让响应体膨胀到 MB 级。
// 列表统一改写成 /api/icon/{id}?v=hash，交给浏览器按图片缓存。
func slimIcons(items []store.Bookmark) {
	for i := range items {
		if !strings.HasPrefix(items[i].Icon, "data:") {
			continue
		}
		sum := sha1.Sum([]byte(items[i].Icon))
		items[i].IconURL = fmt.Sprintf("/api/icon/%d?v=%s", items[i].ID, hex.EncodeToString(sum[:6]))
		items[i].Icon = ""
	}
}

func (h *BookmarkHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.st.ListBookmarks(r.URL.Query().Get("q"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取书签失败")
		return
	}
	slimIcons(items)
	writeJSON(w, http.StatusOK, items)
}

func (h *BookmarkHandler) PublicList(w http.ResponseWriter, _ *http.Request) {
	items, err := h.st.ListPublicBookmarks()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取书签失败")
		return
	}
	slimIcons(items)
	writeJSON(w, http.StatusOK, items)
}

// Icon 输出图标原始字节，长缓存；版本号来自内容哈希，换图标即换地址。
// 私有分类的图标要求登录，未登录一律 404，避免按 id 探测。
func BookmarkIcon(st *store.Store, authed func(*http.Request) bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := parseID(r, "id")
		if err != nil || id <= 0 {
			http.NotFound(w, r)
			return
		}
		b, err := st.GetBookmark(id)
		if err != nil || !strings.HasPrefix(b.Icon, "data:") {
			http.NotFound(w, r)
			return
		}
		if cat, err := st.GetCategory(b.CategoryID); err == nil && cat.Private && !authed(r) {
			http.NotFound(w, r)
			return
		}
		comma := strings.Index(b.Icon, ",")
		if comma < 0 {
			http.NotFound(w, r)
			return
		}
		meta := b.Icon[len("data:"):comma]
		data, err := base64.StdEncoding.DecodeString(b.Icon[comma+1:])
		if err != nil || len(data) == 0 {
			http.NotFound(w, r)
			return
		}
		ct := meta
		if i := strings.Index(ct, ";"); i >= 0 {
			ct = ct[:i]
		}
		if ct == "" {
			ct = "image/png"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		_, _ = w.Write(data)
	}
}

type bookmarkBody struct {
	CategoryID  int64  `json:"category_id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	ExternalURL string `json:"external_url"`
	Icon        string `json:"icon"`
	Description string `json:"description"`
	Source      string `json:"source"`
}

func validBookmark(b bookmarkBody) bool {
	if b.CategoryID <= 0 || strings.TrimSpace(b.Title) == "" {
		return false
	}
	u := strings.TrimSpace(b.URL)
	return u != "" && (strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://"))
}

func (h *BookmarkHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body bookmarkBody
	if err := decodeJSON(r, &body); err != nil || !validBookmark(body) {
		writeErr(w, http.StatusBadRequest, "请填写有效的标题、分类和 http(s) 地址")
		return
	}
	b := store.Bookmark{CategoryID: body.CategoryID, Title: body.Title, URL: body.URL, ExternalURL: body.ExternalURL, Icon: body.Icon, Description: body.Description, Source: body.Source}
	id, err := h.st.CreateBookmark(b)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败，请确认分类存在")
		return
	}
	created, _ := h.st.GetBookmark(id)
	out := []store.Bookmark{created}
	slimIcons(out)
	writeJSON(w, http.StatusCreated, out[0])
}

func (h *BookmarkHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "书签 ID 无效")
		return
	}
	var body bookmarkBody
	if err := decodeJSON(r, &body); err != nil || !validBookmark(body) {
		writeErr(w, http.StatusBadRequest, "请填写有效的标题、分类和 http(s) 地址")
		return
	}
	b := store.Bookmark{ID: id, CategoryID: body.CategoryID, Title: body.Title, URL: body.URL, ExternalURL: body.ExternalURL, Icon: body.Icon, Description: body.Description}
	// 列表里的图标是派生的图片地址，前端编辑后回传会是空串：
	// 空图标按“保持原样”处理，避免一次改名就把抓取到的图标清掉。
	if strings.TrimSpace(b.Icon) == "" {
		if cur, err := h.st.GetBookmark(id); err == nil {
			b.Icon = cur.Icon
		}
	}
	if err := h.st.UpdateBookmark(b); err != nil {
		writeErr(w, http.StatusNotFound, "书签不存在")
		return
	}
	updated, _ := h.st.GetBookmark(id)
	out := []store.Bookmark{updated}
	slimIcons(out)
	writeJSON(w, http.StatusOK, out[0])
}

func (h *BookmarkHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "书签 ID 无效")
		return
	}
	if err := h.st.DeleteBookmark(id); err != nil {
		writeErr(w, http.StatusNotFound, "书签不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *BookmarkHandler) Reorder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CategoryID int64   `json:"category_id"`
		IDs        []int64 `json:"ids"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if err := h.st.ReorderBookmarks(body.CategoryID, body.IDs); err != nil {
		writeErr(w, http.StatusInternalServerError, "排序保存失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
