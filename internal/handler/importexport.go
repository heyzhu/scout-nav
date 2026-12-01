package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"scout-nav/internal/importer"
	"scout-nav/internal/store"
)

type IOHandler struct{ st *store.Store }

func NewIOHandler(st *store.Store) *IOHandler { return &IOHandler{st: st} }

func (h *IOHandler) Export(w http.ResponseWriter, r *http.Request) {
	cats, err := h.st.ListCategories()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取分类失败")
		return
	}
	marks, err := h.st.ListBookmarks("")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取书签失败")
		return
	}
	day := time.Now().Format("20060102")
	switch r.URL.Query().Get("format") {
	case "html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="scout-nav-%s.html"`, day))
		_, _ = w.Write(importer.RenderHTML(cats, marks))
	case "json":
		b := importer.Backup{Version: 1, ExportedAt: time.Now().Format(time.RFC3339), Categories: cats, Bookmarks: marks}
		data, err := json.MarshalIndent(b, "", "  ")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "生成备份失败")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="scout-nav-%s.json"`, day))
		_, _ = w.Write(data)
	default:
		writeErr(w, http.StatusBadRequest, "format 仅支持 html 或 json")
	}
}

// Import 只把文件里的网址放进收件箱，不创建分类、也不改动导航页。
func (h *IOHandler) Import(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "上传文件过大或格式错误")
		return
	}
	fh, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "请选择文件")
		return
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, 12<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "读取文件失败")
		return
	}

	type entry struct{ folder, title, url, icon string }
	entries := []entry{}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		backup, err := importer.ParseJSON(data)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "JSON 备份解析失败："+err.Error())
			return
		}
		catNames := map[int64]string{}
		for _, c := range backup.Categories {
			catNames[c.ID] = c.Name
		}
		for _, b := range backup.Bookmarks {
			entries = append(entries, entry{catNames[b.CategoryID], b.Title, b.URL, b.Icon})
		}
	} else {
		groups, err := importer.ParseHTML(data)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "HTML 解析失败")
			return
		}
		for _, g := range groups {
			folder := strings.Join(g.Path, " / ")
			for _, item := range g.Items {
				entries = append(entries, entry{folder, item.Title, item.URL, ""})
			}
		}
	}

	added, duplicates := 0, 0
	for _, e := range entries {
		if strings.TrimSpace(e.url) == "" {
			continue
		}
		dup, err := h.st.InsertImportedInbox(e.folder, e.title, e.url, e.icon)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "写入收件箱失败")
			return
		}
		added++
		if dup {
			duplicates++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"added": added, "skipped": duplicates})
}
