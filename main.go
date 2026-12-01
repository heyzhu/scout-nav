package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chiware "github.com/go-chi/chi/v5/middleware"

	"scout-nav/internal/config"
	"scout-nav/internal/handler"
	"scout-nav/internal/middleware"
	"scout-nav/internal/store"
)

func main() {
	cfg := config.Load()
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("数据库初始化失败: %v", err)
	}
	defer st.Close()
	_ = st.EnsureRelease(cfg.AgentVersion)
	st.ResetLinkChecksOnUpgrade("2")
	st.UpgradeLicenseDefault(handler.DefaultLicense)
	if cfg.SeedDir != "" {
		if n, err := st.SeedReleaseFiles(cfg.SeedDir, cfg.DownloadDir); err != nil {
			log.Printf("预置客户端登记失败: %v", err)
		} else if n > 0 {
			log.Printf("已登记 %d 个镜像内置客户端文件", n)
		}
	}

	auth := handler.NewAuth(st, cfg)
	r := chi.NewRouter()
	r.Use(chiware.Recoverer)
	r.Use(chiware.RealIP)
	r.Use(middleware.Gzip)

	// 健康检查：给容器编排 / 面板探活用，不需要登录。
	r.Get("/api/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		code := http.StatusOK
		ok := st.DB.Ping() == nil
		if !ok {
			code = http.StatusServiceUnavailable
		}
		w.WriteHeader(code)
		fmt.Fprintf(w, `{"ok":%t,"version":%q}`, ok, cfg.AgentVersion)
	})

	r.Get("/api/auth/status", auth.Status)
	r.Post("/api/auth/setup", auth.Setup)
	r.Post("/api/auth/login", auth.Login)
	r.Post("/api/auth/logout", auth.Logout)

	agentH := handler.NewAgentHandler(auth, st, cfg)
	r.Post("/api/agent/ping", agentH.Ping)
	r.Post("/api/agent/bookmarks", agentH.Upload)
	r.Post("/api/agent/logs", agentH.Logs)
	r.Get("/api/releases/latest", handler.NewReleaseHandler(st).Latest)

	publicCats := handler.NewCategoryHandler(st)
	publicMarks := handler.NewBookmarkHandler(st)
	r.Get("/api/public/categories", publicCats.PublicList)
	r.Get("/api/public/bookmarks", publicMarks.PublicList)
	// 图标直出：列表里只给地址，图片走浏览器缓存，避免每次把 base64 全量传一遍。
	r.Get("/api/icon/{id}", handler.BookmarkIcon(st, auth.Authenticated))
	appearanceH := handler.NewAppearanceHandler(st, cfg)
	r.Get("/api/appearance", appearanceH.Get)
	r.Put("/api/appearance", http.HandlerFunc(auth.Require(http.HandlerFunc(appearanceH.Update)).ServeHTTP))
	r.Post("/api/appearance/background", http.HandlerFunc(auth.Require(http.HandlerFunc(appearanceH.UploadBackground)).ServeHTTP))

	siteH := handler.NewSiteHandler(st, cfg.AgentVersion)
	r.Get("/api/site", siteH.Get)
	r.Put("/api/site", http.HandlerFunc(auth.Require(http.HandlerFunc(siteH.Update)).ServeHTTP))

	r.Route("/api", func(api chi.Router) {
		api.Use(auth.Require)
		api.Post("/auth/password", auth.Password)

		cats := handler.NewCategoryHandler(st)
		api.Get("/categories", cats.List)
		api.Post("/categories", cats.Create)
		api.Put("/categories", cats.Reorder)
		api.Delete("/categories/{id}", cats.Delete)
		api.Put("/categories/{id}", cats.Update)

		marks := handler.NewBookmarkHandler(st)
		api.Get("/bookmarks", marks.List)
		api.Post("/bookmarks", marks.Create)
		api.Put("/bookmarks", marks.Reorder)
		api.Delete("/bookmarks/{id}", marks.Delete)
		api.Put("/bookmarks/{id}", marks.Update)

		ioh := handler.NewIOHandler(st)
		api.Get("/export", ioh.Export)
		api.Post("/import", ioh.Import)

		inboxH := handler.NewInboxHandler(st)
		api.Get("/inbox/stats", inboxH.Stats)
		api.Get("/inbox", inboxH.List)
		api.Patch("/inbox/{id}", inboxH.Patch)
		api.Post("/inbox/batch", inboxH.Batch)
		api.Post("/inbox/dedupe", inboxH.Dedupe)
		api.Get("/inbox/duplicates", inboxH.Duplicates)
		api.Post("/inbox/merge", inboxH.Merge)

		extras := handler.NewExtrasHandler(st)
		api.Get("/bookmarks/preview", extras.Preview)
		api.Post("/bookmarks/{id}/favicon", extras.Favicon)
		api.Post("/bookmarks/favicon-all", extras.FetchAllFavicons)
		api.Get("/bookmarks/favicon-status", extras.FaviconStatus)
		api.Post("/bookmarks/check-links", extras.CheckLinks)
		api.Get("/bookmarks/link-status", extras.LinkStatus)

		dupH := handler.NewDuplicatesHandler(st)
		api.Get("/duplicates", dupH.List)
		api.Post("/duplicates/resolve", dupH.Resolve)

		uiPrefsH := handler.NewUIPreferencesHandler(st)
		api.Get("/ui/preferences", uiPrefsH.Get)
		api.Put("/ui/preferences", uiPrefsH.Update)

		logsH := handler.NewAgentLogsAdminHandler(st)
		api.Get("/agent/logs", logsH.List)
		api.Delete("/agent/logs", logsH.Clear)
		api.Get("/inbox/merges", logsH.Merges)

		backupH := handler.NewBackupHandler(st, cfg.DBPath)
		api.Get("/backup", backupH.Export)
		api.Post("/backup/restore", backupH.Restore)

		relAdmin := handler.NewAdminReleaseHandler(st, cfg)
		api.Get("/releases", relAdmin.List)
		api.Post("/releases", relAdmin.Create)
		api.Post("/releases/upload", relAdmin.Upload)
		api.Put("/releases/{id}", relAdmin.Update)
		api.Delete("/releases/{id}", relAdmin.Delete)
		api.Post("/releases/{id}/activate", relAdmin.Activate)
		api.Delete("/release-files/{id}", relAdmin.DeleteFile)

		api.NotFound(func(w http.ResponseWriter, _ *http.Request) {
			handler.WriteNotFound(w)
		})
	})

	dist, err := fs.Sub(webDist, "web/dist")
	if err != nil {
		log.Fatalf("前端资源读取失败: %v", err)
	}
	fileServer := http.FileServer(http.FS(dist))
	releaseH := handler.NewAdminReleaseHandler(st, cfg)
	r.Get("/download/{name}", releaseH.Download)
	serveIndex := func(w http.ResponseWriter) {
		data, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.Error(w, "前端资源缺失，请先执行 npm run build", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(injectBaseTag(data, cfg.BasePath))
	}
	r.Handle("/*", http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		p := req.URL.Path
		if strings.HasPrefix(p, "/assets/") || p == "/favicon.svg" {
			// 文件名带内容哈希，可以放心长缓存；首屏 JS 不再每次回源。
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			fileServer.ServeHTTP(w, req)
			return
		}
		if strings.HasPrefix(p, "/extensions/") {
			// 浏览器扩展与客户端下载一样免登录：未配置访问码也能装客户端收集书签。
			fileServer.ServeHTTP(w, req)
			return
		}
		authed := auth.Authenticated(req)
		if p == "/" || p == "/download" {
			serveIndex(w)
			return
		}
		if p == "/login" {
			if authed {
				http.Redirect(w, req, "/", http.StatusFound)
				return
			}
			serveIndex(w)
			return
		}
		if !auth.Configured() || !authed {
			http.Redirect(w, req, "/login", http.StatusFound)
			return
		}
		if p != "/" {
			if _, err := fs.Stat(dist, strings.TrimPrefix(p, "/")); err == nil {
				fileServer.ServeHTTP(w, req)
				return
			}
		}
		serveIndex(w)
	}))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           withBasePath(cfg.BasePath, r),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("斥候导航已启动: http://localhost:%s", cfg.Port)
	if cfg.BasePath != "" {
		log.Printf("应用挂载前缀: %s（网关/反代会保留该前缀转发）", cfg.BasePath)
	}

	// 可选的「统一网关」形态要求进程额外监听一个 Unix Socket：网关按 socket 找
	// 上游，只开 TCP 时网关入口会 502。socket 必须 0666 —— 网关是另一个用户来连的。
	if cfg.SocketPath != "" {
		_ = os.Remove(cfg.SocketPath)
		ln, err := net.Listen("unix", cfg.SocketPath)
		if err != nil {
			log.Printf("Unix Socket 监听失败（%s）: %v，将只提供 TCP 服务", cfg.SocketPath, err)
		} else {
			if err := os.Chmod(cfg.SocketPath, 0o666); err != nil {
				log.Printf("Unix Socket 权限设置失败: %v", err)
			}
			log.Printf("已监听 Unix Socket: %s", cfg.SocketPath)
			go func() {
				if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
					log.Printf("Unix Socket 服务退出: %v", err)
				}
			}()
		}
	}

	log.Fatal(srv.ListenAndServe())
}

// withBasePath 让应用能被挂在子路径下（网关/反代是「保留前缀」转发的）。
// 路径带前缀就剥掉再交给路由；不带前缀（局域网直连端口）照常处理，
// 所以同一个二进制既能走网关也能直连，不用编译两份。
func withBasePath(base string, h http.Handler) http.Handler {
	base = "/" + strings.Trim(base, "/")
	if base == "/" {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		p := req.URL.Path
		if p != base && !strings.HasPrefix(p, base+"/") {
			h.ServeHTTP(w, req)
			return
		}
		r2 := req.Clone(req.Context())
		r2.URL.Path = strings.TrimPrefix(p, base)
		if r2.URL.Path == "" {
			r2.URL.Path = "/"
		}
		r2.URL.RawPath = ""
		h.ServeHTTP(w, r2)
	})
}

// injectBaseTag 往 index.html 里塞一个 <base href>。
//
// 为什么需要：Vite 产物用相对路径引用 assets，页面处于 /admin/settings 这类
// 子路由时，相对路径会被解析成 /admin/assets/* 而 404。有了 <base href="/">，
// 浏览器永远按应用根解析；挂到子路径（如 /nav）时 href 跟着变成 /nav/。
// 前端也从 document.baseURI 读出这个前缀，用来拼站内接口地址。
func injectBaseTag(html []byte, base string) []byte {
	href := "/"
	if b := strings.Trim(base, "/"); b != "" {
		href = "/" + b + "/"
	}
	tag := []byte(`<base href="` + href + `">`)
	head := []byte("<head>")
	if i := bytes.Index(html, head); i >= 0 {
		out := make([]byte, 0, len(html)+len(tag))
		out = append(out, html[:i+len(head)]...)
		out = append(out, tag...)
		out = append(out, html[i+len(head):]...)
		return out
	}
	return html
}
