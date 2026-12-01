package handler

import (
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	nethtml "golang.org/x/net/html"

	"scout-nav/internal/store"
)

type CheckState struct {
	Running bool   `json:"running"`
	Total   int    `json:"total"`
	Done    int    `json:"done"`
	Found   int    `json:"found"`
	Started string `json:"started_at"`
}

type ExtrasHandler struct {
	st      *store.Store
	mu      sync.Mutex
	check   CheckState
	favIcon CheckState
}

func NewExtrasHandler(st *store.Store) *ExtrasHandler {
	return &ExtrasHandler{st: st}
}

var fetchClient = &http.Client{Timeout: 7 * time.Second}

// 链接检测单独用更长超时的客户端：不少站点首包就要 5 秒以上。
var probeClient = &http.Client{
	Timeout: 12 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 6 {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

var probeSlowClient = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 6 {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

func (h *ExtrasHandler) Favicon(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r, "id")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "书签 ID 无效")
		return
	}
	b, err := h.st.GetBookmark(id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "书签不存在")
		return
	}
	icon := fetchFavicon(b.URL)
	if icon != "" {
		norm := store.NormalizeURL(b.URL)
		_, _ = h.st.DB.Exec(`INSERT INTO favicons(url,icon_path,fetched_at) VALUES(?,?,datetime('now')) ON CONFLICT(url) DO UPDATE SET icon_path=excluded.icon_path,fetched_at=datetime('now')`, norm, icon)
		_, _ = h.st.DB.Exec(`UPDATE bookmarks SET icon=?,updated_at=datetime('now') WHERE id=?`, icon, id)
	}
	// 图标可能是几十 KB 的 data URI，不再回传内容，只告诉前端是否抓到。
	writeJSON(w, http.StatusOK, map[string]any{"ok": icon != ""})
}

func fetchIconData(candidates []string) string {
	for _, c := range candidates {
		res, err := fetchClient.Get(c)
		if err != nil {
			continue
		}
		ct := res.Header.Get("Content-Type")
		if res.StatusCode == http.StatusOK && strings.HasPrefix(ct, "image/") {
			data, err := io.ReadAll(io.LimitReader(res.Body, 128<<10))
			res.Body.Close()
			if err == nil && len(data) > 0 {
				return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data)
			}
		}
		res.Body.Close()
	}
	return ""
}

func fetchFavicon(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	candidates := iconCandidates(u, raw)
	candidates = append(candidates, u.Scheme+"://"+u.Host+"/favicon.ico")
	return fetchIconData(candidates)
}

// iconCandidates 打开目标页面，收集 <link rel="icon"> 指向的图标地址。
func iconCandidates(u *url.URL, raw string) []string {
	candidates := []string{}
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		return candidates
	}
	req.Header.Set("User-Agent", browserUA)
	resp, err := fetchClient.Do(req)
	if err != nil || resp == nil {
		return candidates
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		return candidates
	}
	doc, parseErr := nethtml.Parse(io.LimitReader(resp.Body, 2<<20))
	if parseErr != nil {
		return candidates
	}
	var walk func(*nethtml.Node)
	walk = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode && strings.EqualFold(n.Data, "link") {
			rel := ""
			href := ""
			for _, a := range n.Attr {
				if strings.EqualFold(a.Key, "rel") {
					rel = a.Val
				}
				if strings.EqualFold(a.Key, "href") {
					href = a.Val
				}
			}
			if strings.Contains(strings.ToLower(rel), "icon") && href != "" {
				if abs, e := u.Parse(href); e == nil {
					candidates = append(candidates, abs.String())
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return candidates
}

// peekPage 同时取页面标题与图标：手动添加网址时用来免填写。
// 只读取文件头部 512KB，避免个别站点把整页塞满。
func peekPage(raw string) (title string, icon string) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", ""
	}
	req, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		return "", ""
	}
	req.Header.Set("User-Agent", browserUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	resp, err := fetchClient.Do(req)
	if err != nil || resp == nil {
		return "", ""
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", ""
	}
	doc, parseErr := nethtml.Parse(io.LimitReader(resp.Body, 512<<10))
	if parseErr != nil {
		return "", ""
	}
	candidates := []string{}
	inTitle := false
	var walk func(*nethtml.Node)
	walk = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			switch strings.ToLower(n.Data) {
			case "title":
				inTitle = true
			case "link":
				rel, href := "", ""
				for _, a := range n.Attr {
					if strings.EqualFold(a.Key, "rel") {
						rel = a.Val
					}
					if strings.EqualFold(a.Key, "href") {
						href = a.Val
					}
				}
				if strings.Contains(strings.ToLower(rel), "icon") && href != "" {
					if abs, e := u.Parse(href); e == nil {
						candidates = append(candidates, abs.String())
					}
				}
			}
		}
		if n.Type == nethtml.TextNode && inTitle && title == "" {
			title = strings.TrimSpace(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == nethtml.ElementNode && strings.EqualFold(n.Data, "title") {
			inTitle = false
		}
	}
	walk(doc)
	title = strings.Join(strings.Fields(title), " ")
	if r := []rune(title); len(r) > 120 {
		title = string(r[:120])
	}
	candidates = append(candidates, u.Scheme+"://"+u.Host+"/favicon.ico")
	icon = fetchIconData(candidates)
	return title, icon
}

// Preview 手动添加网址时识别标题与图标；带 SSRF 防护，只允许公网 http(s)。
func (h *ExtrasHandler) Preview(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimSpace(r.URL.Query().Get("url"))
	if raw == "" {
		writeErr(w, http.StatusBadRequest, "请先填写网址")
		return
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		writeErr(w, http.StatusBadRequest, "网址格式不正确")
		return
	}
	if privateHost(u.Hostname()) {
		writeErr(w, http.StatusBadRequest, "内网地址无法自动识别，请手动填写标题")
		return
	}
	title, icon := peekPage(u.String())
	if title == "" && icon == "" {
		writeErr(w, http.StatusBadGateway, "抓取失败，请手动填写标题")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"url": u.String(), "title": title, "icon": icon})
}


const browserUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

// 内网地址服务端根本连不通，直接标记 skip，不能算失效。
func privateHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "" {
		return true
	}
	if h == "localhost" || h == "::1" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
	}
	return !strings.Contains(h, ".")
}

// probe 判定逻辑：
//   - 先 HEAD；遇到 405/403/400/501 或网络层失败再换 GET（带 Range 只取头部字节）
//   - 404/410 才算失效；401/403/429/5xx 说明站点还活着，只是要登录或拦爬虫
//   - 域名解析不到 → 失效；超时/被墙/证书错误这类“连不上”只记为 warn，
//     不算失效（服务器网络和本地浏览器环境不同，误判成本太高）
//   - 内网/本机地址返回 skip，不计入失效
func probe(raw string) (string, int) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "dead", 0
	}
	if privateHost(u.Hostname()) {
		return "skip", 0
	}
	var lastErr error
	for attempt, cl := range []*http.Client{probeClient, probeSlowClient} {
		for _, method := range []string{http.MethodHead, http.MethodGet} {
			req, err := http.NewRequest(method, raw, nil)
			if err != nil {
				return "dead", 0
			}
			req.Header.Set("User-Agent", browserUA)
			req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
			req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
			if method == http.MethodGet {
				req.Header.Set("Range", "bytes=0-2048")
			}
			resp, err := cl.Do(req)
			if err != nil {
				lastErr = err
				continue
			}
			code := resp.StatusCode
			_, _ = io.CopyN(io.Discard, resp.Body, 4096)
			resp.Body.Close()

			if code == http.StatusNotFound || code == http.StatusGone {
				return "dead", code
			}
			switch code {
			case http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusBadRequest, http.StatusNotImplemented:
				continue // 换 GET 再确认一次，避免站点不支持 HEAD 被误判
			}
			return "ok", code
		}
		// 第二轮用更长超时再试一次，减少跨境线路抖动造成的误判。
		if attempt == 0 {
			time.Sleep(250 * time.Millisecond)
		}
	}
	var dnsErr *net.DNSError
	if errors.As(lastErr, &dnsErr) && dnsErr.IsNotFound {
		return "dead", 0
	}
	return "warn", 0
}

func (h *ExtrasHandler) CheckLinks(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	if h.check.Running {
		state := h.check
		h.mu.Unlock()
		writeJSON(w, http.StatusOK, state)
		return
	}
	marks, err := h.st.ListBookmarks("")
	if err != nil {
		h.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, "读取书签失败")
		return
	}
	h.check = CheckState{Running: true, Total: len(marks), Started: time.Now().Format("2006-01-02 15:04:05")}
	state := h.check
	h.mu.Unlock()

	go func() {
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for _, b := range marks {
			sem <- struct{}{}
			wg.Add(1)
			go func(b store.Bookmark) {
				defer wg.Done()
				defer func() { <-sem }()
				status, code := probe(b.URL)
				_, _ = h.st.DB.Exec(`INSERT INTO link_checks(url,status,http_code,checked_at) VALUES(?,?,?,datetime('now')) ON CONFLICT(url) DO UPDATE SET status=excluded.status,http_code=excluded.http_code,checked_at=datetime('now')`, b.URL, status, code)
				h.mu.Lock()
				h.check.Done++
				h.mu.Unlock()
			}(b)
		}
		wg.Wait()
		h.mu.Lock()
		h.check.Running = false
		h.mu.Unlock()
	}()
	writeJSON(w, http.StatusOK, state)
}

func (h *ExtrasHandler) FetchAllFavicons(w http.ResponseWriter, _ *http.Request) {
	h.mu.Lock()
	if h.favIcon.Running {
		state := h.favIcon
		h.mu.Unlock()
		writeJSON(w, http.StatusOK, state)
		return
	}
	marks, err := h.st.ListBookmarks("")
	if err != nil {
		h.mu.Unlock()
		writeErr(w, http.StatusInternalServerError, "读取书签失败")
		return
	}
	h.favIcon = CheckState{Running: true, Total: len(marks), Started: time.Now().Format("2006-01-02 15:04:05")}
	state := h.favIcon
	h.mu.Unlock()

	go func() {
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for _, b := range marks {
			sem <- struct{}{}
			wg.Add(1)
			go func(b store.Bookmark) {
				defer wg.Done()
				defer func() { <-sem }()
				icon := fetchFavicon(b.URL)
				if icon != "" {
					norm := store.NormalizeURL(b.URL)
					_, _ = h.st.DB.Exec(`INSERT INTO favicons(url,icon_path,fetched_at) VALUES(?,?,datetime('now')) ON CONFLICT(url) DO UPDATE SET icon_path=excluded.icon_path,fetched_at=datetime('now')`, norm, icon)
					_, _ = h.st.DB.Exec(`UPDATE bookmarks SET icon=?,updated_at=datetime('now') WHERE id=?`, icon, b.ID)
				}
				h.mu.Lock()
				if icon != "" {
					h.favIcon.Found++
				}
				h.favIcon.Done++
				h.mu.Unlock()
			}(b)
		}
		wg.Wait()
		h.mu.Lock()
		h.favIcon.Running = false
		h.mu.Unlock()
	}()
	writeJSON(w, http.StatusOK, state)
}

func (h *ExtrasHandler) FaviconStatus(w http.ResponseWriter, _ *http.Request) {
	h.mu.Lock()
	state := h.favIcon
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, state)
}

type linkItem struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Status    string `json:"status"`
	HTTPCode  int    `json:"http_code"`
	CheckedAt string `json:"checked_at"`
}

// LinkStatus 返回逐条结果（只保留仍存在于导航页的网址），前端据此列出失效链接。
func (h *ExtrasHandler) LinkStatus(w http.ResponseWriter, _ *http.Request) {
	rows, err := h.st.DB.Query(`SELECT b.id, b.title, lc.url, lc.status, COALESCE(lc.http_code,0), COALESCE(lc.checked_at,'')
		FROM link_checks lc JOIN bookmarks b ON b.url = lc.url
		GROUP BY lc.url
		ORDER BY CASE lc.status WHEN 'dead' THEN 0 WHEN 'ok' THEN 2 ELSE 1 END, b.title`)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "读取检测结果失败")
		return
	}
	defer rows.Close()
	items := []linkItem{}
	dead := 0
	for rows.Next() {
		var it linkItem
		if err := rows.Scan(&it.ID, &it.Title, &it.URL, &it.Status, &it.HTTPCode, &it.CheckedAt); err != nil {
			continue
		}
		if it.Status == "dead" {
			dead++
		}
		items = append(items, it)
	}
	h.mu.Lock()
	state := h.check
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"state": state, "dead": dead, "items": items})
}
