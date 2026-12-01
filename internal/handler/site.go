package handler

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"scout-nav/internal/store"
)

const defaultSiteName = "斥候导航"
// DefaultLicense 是新安装默认使用的许可证标识（也会写进页脚）。
const DefaultLicense = "AGPL-3.0"

// 源码地址与许可证是项目自身元数据，不是用户可配置项：
// 直接返回常量，避免旧库里保存的空值把默认链接盖掉，后台也不再提供输入框。
const defaultRepoURL = "https://github.com/heyzhu/scout-nav"

type SiteHandler struct {
	st      *store.Store
	version string
}

func NewSiteHandler(st *store.Store, version string) *SiteHandler {
	return &SiteHandler{st: st, version: version}
}

func (h *SiteHandler) Get(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"name":         settingOr(h.st, "site.name", defaultSiteName),
		"license":      DefaultLicense,
		"repo_url":     defaultRepoURL,
		"feedback_url": settingOr(h.st, "site.feedback_url", ""),
		"version":      h.version,
	})
}

func (h *SiteHandler) Update(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		FeedbackURL string `json:"feedback_url"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.FeedbackURL = strings.TrimSpace(body.FeedbackURL)
	if body.Name == "" {
		writeErr(w, http.StatusBadRequest, "请填写站点名称")
		return
	}
	if utf8.RuneCountInString(body.Name) > 40 {
		writeErr(w, http.StatusBadRequest, "站点名称最多 40 个字")
		return
	}
	if body.FeedbackURL != "" {
		if !strings.HasPrefix(body.FeedbackURL, "http://") && !strings.HasPrefix(body.FeedbackURL, "https://") {
			writeErr(w, http.StatusBadRequest, "反馈地址需以 http(s) 开头")
			return
		}
		if len(body.FeedbackURL) > 300 {
			writeErr(w, http.StatusBadRequest, "链接过长")
			return
		}
	}
	// 许可证与源码仓库固定为项目常量，忽略客户端可能传来的同名旧字段。
	for key, value := range map[string]string{
		"site.name":         body.Name,
		"site.feedback_url": body.FeedbackURL,
	} {
		if err := h.st.SetSetting(key, value); err != nil {
			writeErr(w, http.StatusInternalServerError, "保存失败")
			return
		}
	}
	h.Get(w, r)
}
