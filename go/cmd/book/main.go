// Command book serves the checked-in GitHub book and a loopback-only Go lab.
// From the go directory run: go run ./cmd/book
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

//go:embed web/*.html web/*.css web/*.js
var web embed.FS

type view struct {
	Total int
	*page
	Groups []section
	Code   string
}
type reader struct {
	*catalog
	layout *template.Template
	static map[string]asset
}
type asset struct {
	mime string
	data []byte
}

func newReader(root fs.FS) (*reader, error) {
	catalog, err := buildCatalog(root)
	if err != nil {
		return nil, err
	}
	layout, err := template.ParseFS(web, "web/*.html")
	if err != nil {
		return nil, err
	}
	notes, err := json.Marshal(catalog.Pages["/book/reading.md"].Notes)
	if err != nil {
		return nil, err
	}
	app := &reader{catalog: catalog, layout: layout, static: map[string]asset{
		"/index.json": {"application/json", catalog.Index},
		"/notes.json": {"application/json", notes},
	}}
	for file, mime := range map[string]string{
		"web/style.css":                 "text/css; charset=utf-8",
		"web/reader.js":                 "text/javascript; charset=utf-8",
		"web/lab.js":                    "text/javascript; charset=utf-8",
		"book/assets/dsh-excerpts.json": "application/json",
		"web/compare.js":                "text/javascript; charset=utf-8",
		"book/assets/compare.png":       "image/png",
		"book/assets/reader.png":        "image/png",
		"book/assets/overview.svg":      "image/svg+xml",
		"book/assets/loop.svg":          "image/svg+xml",
	} {
		var src fs.FS = web
		if strings.HasPrefix(file, "book/") {
			src = root
		}
		data, err := fs.ReadFile(src, file)
		if err != nil {
			return nil, err
		}
		app.static["/"+file] = asset{mime, data}
	}
	return app, nil
}

func (r *reader) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	host := req.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if host != "127.0.0.1" && host != "localhost" {
		http.Error(w, "仅供本机访问", http.StatusForbidden)
		return
	}
	if req.Method != "GET" && req.Method != "HEAD" {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "只读页面", http.StatusMethodNotAllowed)
		return
	}
	url := req.URL.Path
	switch url {
	case "/":
		http.Redirect(w, req, home, http.StatusFound)
		return
	case "/api/trace":
		ctx, cancel := context.WithTimeout(req.Context(), 3*time.Second)
		defer cancel()
		data, err := r.run(ctx, req.URL.Query())
		if err != nil {
			http.Error(w, "无法运行这个例子", http.StatusBadRequest)
			return
		}
		h.Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(data)
		return
	case "/favicon.ico":
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if a, ok := r.static[url]; ok {
		h.Set("Content-Type", a.mime)
		_, _ = w.Write(a.data)
		return
	}
	data := view{Groups: r.Groups, Total: len(r.Chapters), page: r.Pages[url]}
	if source, ok := r.Sources[url]; ok {
		if req.URL.Query().Has("raw") {
			h.Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write(source)
			return
		}
		data.page = &page{entry: entry{Title: url[1:], URL: url}, Area: "源代码", Sample: "report"}
		data.Code = string(source)
	}
	if data.page == nil {
		http.NotFound(w, req)
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	if err := r.layout.ExecuteTemplate(w, "book.html", data); err != nil {
		log.Print("页面输出中断")
	}
}

func main() {
	port := flag.Int("port", 7331, "本地阅读端口，0 表示自动选择")
	flag.Parse()
	if *port < 0 || *port > 65535 || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	root, err := os.OpenRoot("..")
	if err != nil {
		log.Fatal(err)
	}
	app, err := newReader(root.FS())
	_ = root.Close()
	if err != nil {
		log.Fatalf("请在完整仓库的 go 目录启动阅读器。%v", err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(*port))
	if err != nil {
		log.Fatalf("无法启动本地服务，可加 -port 0 选择可用端口。%v", err)
	}
	fmt.Printf("打开 http://%s/ 阅读，按 Ctrl+C 退出。\n", listener.Addr())
	server := &http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 45 * time.Second}
	log.Fatal(server.Serve(listener))
}
