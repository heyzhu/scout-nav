package handler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"

	"scout-nav/internal/config"
	"scout-nav/internal/store"
)

type AdminReleaseHandler struct {
	st  *store.Store
	cfg config.Config
}

func NewAdminReleaseHandler(st *store.Store, cfg config.Config) *AdminReleaseHandler {
	return &AdminReleaseHandler{st: st, cfg: cfg}
}

func safeFileName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		out = "asset.bin"
	}
	return out
}

func (h *AdminReleaseHandler) List(w http.ResponseWriter, _ *http.Request) {
	items, err := h.st.ListReleases()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取版本列表失败")
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *AdminReleaseHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Version string `json:"version"`
		Notes   string `json:"notes"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	body.Version = strings.TrimSpace(body.Version)
	if body.Version == "" {
		writeErr(w, http.StatusBadRequest, "请填写版本号")
		return
	}
	id, err := h.st.CreateRelease(body.Version, strings.TrimSpace(body.Notes))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建版本失败")
		return
	}
	rel, _ := h.st.GetRelease(id)
	writeJSON(w, http.StatusOK, rel)
}

func (h *AdminReleaseHandler) Update(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "版本编号无效")
		return
	}
	var body struct {
		Version string `json:"version"`
		Notes   string `json:"notes"`
		Active  bool   `json:"active"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	body.Version = strings.TrimSpace(body.Version)
	if body.Version == "" {
		writeErr(w, http.StatusBadRequest, "请填写版本号")
		return
	}
	if err := h.st.UpdateRelease(id, body.Version, strings.TrimSpace(body.Notes), body.Active); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	rel, _ := h.st.GetRelease(id)
	writeJSON(w, http.StatusOK, rel)
}

func (h *AdminReleaseHandler) Activate(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "版本编号无效")
		return
	}
	if err := h.st.ActivateRelease(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "设置失败")
		return
	}
	rel, _ := h.st.GetRelease(id)
	writeJSON(w, http.StatusOK, rel)
}

func (h *AdminReleaseHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "版本编号无效")
		return
	}
	rel, err := h.st.GetRelease(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "版本不存在")
		return
	}
	for _, f := range rel.Assets {
		h.removeFile(f.FileName)
	}
	if rel.FileName != "" && len(rel.Assets) == 0 {
		h.removeFile(rel.FileName)
	}
	if err := h.st.DeleteRelease(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *AdminReleaseHandler) removeFile(name string) {
	dir, err := filepath.Abs(h.cfg.DownloadDir)
	if err != nil {
		return
	}
	p, err := filepath.Abs(filepath.Join(dir, filepath.Base(name)))
	if err != nil || filepath.Dir(p) != dir {
		return
	}
	_ = os.Remove(p)
}

// Upload 同时支持：新建版本并上传文件（version + notes + file），
// 或向已有版本追加文件（release_id + file）。
func (h *AdminReleaseHandler) Upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 200<<20)
	if err := r.ParseMultipartForm(24 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "上传内容过大或格式错误")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "请选择要上传的文件")
		return
	}
	defer file.Close()

	var releaseID int64
	if raw := strings.TrimSpace(r.FormValue("release_id")); raw != "" {
		if _, err := fmt.Sscan(raw, &releaseID); err != nil {
			writeErr(w, http.StatusBadRequest, "版本编号无效")
			return
		}
		if _, err := h.st.GetRelease(releaseID); err != nil {
			writeErr(w, http.StatusNotFound, "版本不存在")
			return
		}
	} else {
		version := strings.TrimSpace(r.FormValue("version"))
		if version == "" {
			writeErr(w, http.StatusBadRequest, "请填写版本号")
			return
		}
		releaseID, err = h.st.CreateRelease(version, strings.TrimSpace(r.FormValue("notes")))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "创建版本失败")
			return
		}
	}

	name := safeFileName(header.Filename)
	dir, err := filepath.Abs(h.cfg.DownloadDir)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "下载目录无效")
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, "创建下载目录失败")
		return
	}
	dst := filepath.Join(dir, name)
	if _, err := os.Stat(dst); err == nil {
		ext := filepath.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		dst = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().Unix(), ext))
		name = filepath.Base(dst)
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "保存文件失败")
		return
	}
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(out, hash), io.LimitReader(file, 200<<20))
	closeErr := out.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(dst)
		writeErr(w, http.StatusInternalServerError, "写入文件失败")
		return
	}
	fileID, err := h.st.AddReleaseFile(releaseID, store.ReleaseFile{
		FileName: name, SHA256: hex.EncodeToString(hash.Sum(nil)), Size: size,
		Label: strings.TrimSpace(r.FormValue("label")),
	})
	if err != nil {
		_ = os.Remove(dst)
		writeErr(w, http.StatusInternalServerError, "登记文件失败")
		return
	}
	rel, _ := h.st.GetRelease(releaseID)
	writeJSON(w, http.StatusOK, map[string]any{"release": rel, "file_id": fileID})
}

func (h *AdminReleaseHandler) DeleteFile(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "文件编号无效")
		return
	}
	f, err := h.st.GetReleaseFile(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	if err := h.st.DeleteReleaseFile(id); err != nil {
		writeErr(w, http.StatusInternalServerError, "删除失败")
		return
	}
	h.removeFile(f.FileName)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *AdminReleaseHandler) Download(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(chi.URLParam(r, "name"))
	if name == "" {
		name = strings.TrimSpace(strings.TrimPrefix(r.URL.Path, "/download/"))
	}
	if decoded, err := url.PathUnescape(name); err == nil {
		name = decoded
	}
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	dir, err := filepath.Abs(h.cfg.DownloadDir)
	if err != nil {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	p := filepath.Join(dir, filepath.Base(name))
	abs, err := filepath.Abs(p)
	if err != nil || filepath.Dir(abs) != dir {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	info, err := os.Stat(abs)
	if err != nil || info.IsDir() {
		writeErr(w, http.StatusNotFound, "文件不存在")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+filepath.Base(abs)+"\"; filename*=UTF-8''"+url.PathEscape(filepath.Base(abs)))
	http.ServeFile(w, r, abs)
}
