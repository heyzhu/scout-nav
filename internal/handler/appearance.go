package handler

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"scout-nav/internal/config"
	"scout-nav/internal/store"
)

type AppearanceHandler struct {
	st  *store.Store
	cfg config.Config
}

func NewAppearanceHandler(st *store.Store, cfg config.Config) *AppearanceHandler {
	return &AppearanceHandler{st: st, cfg: cfg}
}

func (h *AppearanceHandler) Get(w http.ResponseWriter, _ *http.Request) {
	theme := settingOr(h.st, "appearance.theme", "light")
	style := settingOr(h.st, "appearance.style", "minimal")
	background := settingOr(h.st, "appearance.background", "")
	width, _ := strconv.Atoi(settingOr(h.st, "appearance.tile_width", "258"))
	writeJSON(w, http.StatusOK, map[string]any{
		"theme": theme, "style": style, "background": background, "tile_width": width,
	})
}

func settingOr(st *store.Store, key, fallback string) string {
	if v, ok, err := st.GetSetting(key); err == nil && ok && v != "" {
		return v
	}
	return fallback
}

func (h *AppearanceHandler) Update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Theme      string `json:"theme"`
		Style      string `json:"style"`
		Background string `json:"background"`
		TileWidth  int    `json:"tile_width"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	if body.Theme != "" && body.Theme != "light" && body.Theme != "dark" {
		writeErr(w, http.StatusBadRequest, "主题仅支持 light 或 dark")
		return
	}
	if body.Style != "" && !map[string]bool{"minimal": true, "glass": true, "business": true, "anime": true}[body.Style] {
		writeErr(w, http.StatusBadRequest, "风格不支持")
		return
	}
	if body.Background != "" && !strings.HasPrefix(body.Background, "/download/") &&
		!strings.HasPrefix(body.Background, "http://") && !strings.HasPrefix(body.Background, "https://") {
		writeErr(w, http.StatusBadRequest, "背景地址不合法")
		return
	}
	if body.TileWidth < 0 || body.TileWidth > 600 {
		writeErr(w, http.StatusBadRequest, "按钮尺寸超出范围")
		return
	}
	save := func(key, value string) error {
		if value == "" {
			return nil
		}
		return h.st.SetSetting(key, value)
	}
	if err := save("appearance.theme", body.Theme); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	if err := save("appearance.style", body.Style); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存失败")
		return
	}
	if body.Background != "" {
		if err := h.st.SetSetting("appearance.background", body.Background); err != nil {
			writeErr(w, http.StatusInternalServerError, "保存失败")
			return
		}
	} else {
		_ = h.st.SetSetting("appearance.background", "")
	}
	if body.TileWidth > 0 {
		if err := h.st.SetSetting("appearance.tile_width", strconv.Itoa(body.TileWidth)); err != nil {
			writeErr(w, http.StatusInternalServerError, "保存失败")
			return
		}
	}
	h.Get(w, r)
}

func (h *AppearanceHandler) UploadBackground(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(12 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "图片过大或格式错误")
		return
	}
	fh, head, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "请选择图片")
		return
	}
	defer fh.Close()
	data, err := io.ReadAll(io.LimitReader(fh, 10<<20))
	if err != nil || len(data) == 0 {
		writeErr(w, http.StatusBadRequest, "读取图片失败")
		return
	}
	ext := strings.ToLower(filepath.Ext(head.Filename))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
	default:
		ext = ".png"
	}
	if err := os.MkdirAll(h.cfg.DownloadDir, 0o755); err != nil {
		writeErr(w, http.StatusInternalServerError, "创建目录失败")
		return
	}
	name := fmt.Sprintf("background-%d-%s%s", time.Now().UnixNano(), randomHex(4), ext)
	if err := os.WriteFile(filepath.Join(h.cfg.DownloadDir, name), data, 0o644); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存图片失败")
		return
	}
	url := "/download/" + name
	if err := h.st.SetSetting("appearance.background", url); err != nil {
		writeErr(w, http.StatusInternalServerError, "保存设置失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": url})
}
