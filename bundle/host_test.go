package bundle

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStaticTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatalf("create sub dir: %v", err)
	}
	files := map[string]string{
		"index.html":     "<html><body>hello</body></html>",
		"app.js":         "export const value = 1;",
		"styles.css":     "body { color: red; }",
		"sub/index.html": "<p>sub</p>",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatalf("write secret: %v", err)
	}
	return root
}

func serveRequest(t *testing.T, handler http.Handler, requestPath string) *http.Response {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.URL.Path = requestPath
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Result()
}

func TestStaticHandlerServesIndexWithSecurityHeaders(t *testing.T) {
	root := writeStaticTree(t)
	handler, err := NewStaticHandler(root, HostOptions{})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}

	response := serveRequest(t, handler, "/")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if !strings.Contains(string(body), "hello") {
		t.Fatalf("body = %q", string(body))
	}
	if got := response.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/html") {
		t.Fatalf("content type = %q", got)
	}
	csp := response.Header.Get("Content-Security-Policy")
	if csp == "" {
		t.Fatalf("missing CSP header")
	}
	if !strings.Contains(csp, "http://wails.localhost") {
		t.Fatalf("CSP must allow the Wails host to embed the frame: %q", csp)
	}
	if !strings.Contains(csp, "http://wails.localhost:*") {
		t.Fatalf("CSP must allow a port-bearing Wails host origin: %q", csp)
	}
	if response.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff header")
	}
}

func TestStaticHandlerServesModuleScriptType(t *testing.T) {
	handler, err := NewStaticHandler(writeStaticTree(t), HostOptions{})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}
	response := serveRequest(t, handler, "/app.js")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
	if got := response.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/javascript") {
		t.Fatalf("content type = %q, want text/javascript", got)
	}
}

func TestStaticHandlerRejectsTraversal(t *testing.T) {
	root := writeStaticTree(t)
	handler, err := NewStaticHandler(root, HostOptions{})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}
	for _, path := range []string{"/../secret.txt", "/sub/../../secret.txt", `\..\secret.txt`} {
		response := serveRequest(t, handler, path)
		if response.StatusCode != http.StatusNotFound {
			t.Fatalf("path %q status = %d, want 404", path, response.StatusCode)
		}
		_ = response.Body.Close()
	}
}

func TestStaticHandlerRejectsDirectoryWithoutIndex(t *testing.T) {
	root := writeStaticTree(t)
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatalf("create empty dir: %v", err)
	}
	handler, err := NewStaticHandler(root, HostOptions{})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}

	response := serveRequest(t, handler, "/empty/")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.StatusCode)
	}
	_ = response.Body.Close()
}

func TestStaticHandlerRejectsMethod(t *testing.T) {
	handler, err := NewStaticHandler(writeStaticTree(t), HostOptions{})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", recorder.Code)
	}
}

func TestStaticHandlerRejectsEscapingSymlink(t *testing.T) {
	root := writeStaticTree(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	link := filepath.Join(root, "escape.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	handler, err := NewStaticHandler(root, HostOptions{})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}
	response := serveRequest(t, handler, "/escape.txt")
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", response.StatusCode)
	}
	_ = response.Body.Close()
}

func TestHostServeReturnsLoopbackURL(t *testing.T) {
	host := NewHost()
	t.Cleanup(func() { _ = host.Close() })

	url, err := host.Serve(writeStaticTree(t), HostOptions{})
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	if !strings.HasPrefix(url, "http://127.0.0.1:") {
		t.Fatalf("url = %q, want loopback", url)
	}

	response, err := http.Get(url)
	if err != nil {
		t.Fatalf("get %s: %v", url, err)
	}
	body, _ := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK || !strings.Contains(string(body), "hello") {
		t.Fatalf("status = %d body = %q", response.StatusCode, string(body))
	}
}

func TestHostServeRejectsMissingDirectory(t *testing.T) {
	host := NewHost()
	t.Cleanup(func() { _ = host.Close() })

	if _, err := host.Serve(filepath.Join(t.TempDir(), "missing"), HostOptions{}); err == nil {
		t.Fatalf("want error for missing directory")
	}
	if _, err := host.Serve("", HostOptions{}); err == nil {
		t.Fatalf("want error for empty directory")
	}
	if err := host.Close(); err != nil {
		t.Fatalf("close host: %v", err)
	}
	if _, err := host.Serve(writeStaticTree(t), HostOptions{}); err == nil {
		t.Fatalf("want error after close")
	}
}

func TestHostServeServerClosesIndividually(t *testing.T) {
	host := NewHost()
	t.Cleanup(func() { _ = host.Close() })

	server, err := host.ServeServer(writeStaticTree(t), HostOptions{})
	if err != nil {
		t.Fatalf("serve server: %v", err)
	}
	if server.URL() == "" {
		t.Fatalf("server url is empty")
	}
	response, err := http.Get(server.URL())
	if err != nil {
		t.Fatalf("get %s: %v", server.URL(), err)
	}
	_ = response.Body.Close()

	if err := server.Close(); err != nil {
		t.Fatalf("close server: %v", err)
	}
	if _, err := http.Get(server.URL()); err == nil {
		t.Fatalf("closed server should refuse connections")
	}
	if err := server.Close(); err != nil {
		t.Fatalf("double close should be safe: %v", err)
	}
}
