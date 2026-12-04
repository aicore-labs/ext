package bundle

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// DefaultUIHostCSP 是宿主静态 UI 服务的默认内容安全策略。
//
// 脚本与样式只允许同源；扩展需要访问远程接口时按 permissions.network
// 追加 connect-src，不在此处放开。
const DefaultUIHostCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; " +
	"media-src 'self' blob:; object-src 'none'; base-uri 'none'; " + FrameAncestors

// FrameAncestors 是允许嵌入扩展 UI 的宿主来源。
//
// 扩展静态服务是独立的 loopback origin，生产构建的宿主是
// http://wails.localhost（无端口），开发/调试模式的宿主可能带端口
// （例如 http://wails.localhost:9245），因此必须同时允许端口通配。
// 开发模式还可能是 localhost/127.0.0.1 的 Vite 端口。
const FrameAncestors = "frame-ancestors 'self' http://wails.localhost http://wails.localhost:* " +
	"https://wails.localhost https://wails.localhost:* " +
	"http://localhost:* http://127.0.0.1:* https://localhost:* https://127.0.0.1:*"

// HostOptions 控制静态 UI 服务的响应头与入口文件。
type HostOptions struct {
	// ContentSecurityPolicy 为空时使用 DefaultUIHostCSP。
	ContentSecurityPolicy string
	// IndexFile 是目录请求使用的入口文件，默认 index.html。
	IndexFile string
}

// Server 是一个只监听 loopback 的静态 UI 服务。
type Server struct {
	url      string
	server   *http.Server
	listener net.Listener
	once     sync.Once
	err      error
}

// URL 返回可加载的根地址（以 / 结尾）。
func (s *Server) URL() string {
	return s.url
}

// Close 关闭该服务；可重复调用。
func (s *Server) Close() error {
	s.once.Do(func() {
		_ = s.listener.Close()
		s.err = s.server.Close()
	})
	return s.err
}

// Host 管理多个只监听 loopback 的静态 UI 服务。
type Host struct {
	mu      sync.Mutex
	servers []*Server
	closed  bool
}

// NewHost 创建一个静态 UI 宿主。
func NewHost() *Host {
	return &Host{}
}

// Serve 为指定目录启动一个随机端口的 loopback 静态服务，返回可加载的 URL。
func (h *Host) Serve(directory string, options HostOptions) (string, error) {
	server, err := h.ServeServer(directory, options)
	if err != nil {
		return "", err
	}
	return server.URL(), nil
}

// ServeServer 与 Serve 相同，但返回可单独关闭的服务句柄。
func (h *Host) ServeServer(directory string, options HostOptions) (*Server, error) {
	if directory == "" {
		return nil, fmt.Errorf("bundle: serve directory is required")
	}
	info, err := os.Stat(directory)
	if err != nil {
		return nil, fmt.Errorf("stat serve directory %q: %w", directory, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("bundle: %q is not a directory", directory)
	}

	handler, err := NewStaticHandler(directory, options)
	if err != nil {
		return nil, err
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen loopback: %w", err)
	}

	server := &Server{
		url:      "http://" + listener.Addr().String() + "/",
		server:   &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second},
		listener: listener,
	}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = listener.Close()
		return nil, fmt.Errorf("bundle: host is closed")
	}
	h.servers = append(h.servers, server)
	h.mu.Unlock()

	go func() { _ = server.server.Serve(listener) }()
	return server, nil
}

// Close 关闭全部静态服务。
func (h *Host) Close() error {
	h.mu.Lock()
	servers := h.servers
	h.servers = nil
	h.closed = true
	h.mu.Unlock()

	firstErr := error(nil)
	for _, server := range servers {
		if err := server.Close(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("shutdown static host: %w", err)
		}
	}
	return firstErr
}

// NewStaticHandler 创建只读静态文件处理器。
//
// 不提供目录列表，拒绝 .. 段、反斜杠与逃逸根目录的符号链接；入口文件
// 缺失时返回 404，由前端展示错误页。
func NewStaticHandler(directory string, options HostOptions) (http.Handler, error) {
	root, err := filepath.Abs(directory)
	if err != nil {
		return nil, fmt.Errorf("resolve serve directory %q: %w", directory, err)
	}
	resolved, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("resolve serve directory %q: %w", directory, err)
	}

	index := options.IndexFile
	if index == "" {
		index = "index.html"
	}
	csp := options.ContentSecurityPolicy
	if csp == "" {
		csp = DefaultUIHostCSP
	}

	return &staticHandler{root: resolved, index: index, csp: csp}, nil
}

type staticHandler struct {
	root  string
	index string
	csp   string
}

func (h *staticHandler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	relative, ok := requestFile(request.URL.Path, h.index)
	if !ok {
		http.NotFound(writer, request)
		return
	}

	full := filepath.Join(h.root, filepath.FromSlash(relative))
	if !within(h.root, full) {
		http.NotFound(writer, request)
		return
	}

	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		http.NotFound(writer, request)
		return
	}

	resolved, err := filepath.EvalSymlinks(full)
	if err != nil || !within(h.root, resolved) {
		http.NotFound(writer, request)
		return
	}

	writer.Header().Set("X-Content-Type-Options", "nosniff")
	writer.Header().Set("Referrer-Policy", "no-referrer")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Content-Security-Policy", h.csp)
	if contentType := contentTypeFor(relative); contentType != "" {
		writer.Header().Set("Content-Type", contentType)
	}
	http.ServeFile(writer, request, resolved)
}

func requestFile(requestPath, index string) (string, bool) {
	if requestPath == "" {
		requestPath = "/"
	}
	if strings.ContainsRune(requestPath, 0) || strings.Contains(requestPath, `\`) {
		return "", false
	}
	// 不依赖 http.ServeFile 内部对 .. 的拒绝：这里先显式拒绝，
	// 保证行为与错误码稳定（统一 404）。
	for _, segment := range strings.Split(requestPath, "/") {
		if segment == ".." {
			return "", false
		}
	}
	cleaned := path.Clean(requestPath)
	if !strings.HasPrefix(cleaned, "/") {
		return "", false
	}

	relative := strings.TrimPrefix(cleaned, "/")
	if relative == "" || strings.HasSuffix(requestPath, "/") {
		relative = path.Join(relative, index)
	}
	if relative == "" || strings.HasPrefix(relative, "../") {
		return "", false
	}
	return relative, true
}

func contentTypeFor(relative string) string {
	switch strings.ToLower(path.Ext(relative)) {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json", ".map":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".wasm":
		return "application/wasm"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".ico":
		return "image/x-icon"
	case ".woff":
		return "font/woff"
	case ".woff2":
		return "font/woff2"
	case ".ttf":
		return "font/ttf"
	case ".txt", ".md":
		return "text/plain; charset=utf-8"
	default:
		return ""
	}
}
