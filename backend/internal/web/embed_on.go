//go:build embed

package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	htmlpkg "html"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

const (
	// NonceHTMLPlaceholder is the placeholder for nonce in HTML script tags
	NonceHTMLPlaceholder = "__CSP_NONCE_VALUE__"
)

//go:embed all:dist
var frontendFS embed.FS

// PublicSettingsProvider is an interface to fetch public settings
type PublicSettingsProvider interface {
	GetPublicSettingsForInjection(ctx context.Context) (any, error)
}

// FrontendServer serves the embedded frontend with settings injection
type FrontendServer struct {
	distFS      fs.FS
	fileServer  http.Handler
	baseHTML    []byte
	appHTML     []byte
	cache       *HTMLCache
	appCache    *HTMLCache
	settings    PublicSettingsProvider
	overrideDir string // local file override directory
}

// NewFrontendServer creates a new frontend server with settings injection
func NewFrontendServer(settingsProvider PublicSettingsProvider) (*FrontendServer, error) {
	if settingsProvider == nil {
		return nil, errors.New("public settings provider is required")
	}
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		return nil, err
	}

	// Read base HTML once
	file, err := distFS.Open("index.html")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	baseHTML, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}

	cache := NewHTMLCache()
	cache.SetBaseHTML(baseHTML)
	appHTML := stripStaticSEOSnapshot(baseHTML)
	appCache := NewHTMLCache()
	appCache.SetBaseHTML(appHTML)

	return &FrontendServer{
		distFS:      distFS,
		fileServer:  http.FileServer(http.FS(distFS)),
		baseHTML:    baseHTML,
		appHTML:     appHTML,
		cache:       cache,
		appCache:    appCache,
		settings:    settingsProvider,
		overrideDir: filepath.Join("data", "public"),
	}, nil
}

// InvalidateCache invalidates the HTML cache (call when settings change)
func (s *FrontendServer) InvalidateCache() {
	if s != nil && s.cache != nil {
		s.cache.Invalidate()
	}
	if s != nil && s.appCache != nil {
		s.appCache.Invalidate()
	}
}

// Middleware returns the Gin middleware handler
func (s *FrontendServer) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path

		// Skip API routes
		if shouldBypassEmbeddedFrontend(path) {
			c.Next()
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		// Try local override first (allows serving files like downloads from data/public)
		if s.tryServeOverride(c, cleanPath) {
			return
		}
		if cleanPath == "logo.png" && serveLegacyLogo(c, s.distFS) {
			return
		}

		// Public SEO pages are built as .html files but exposed with clean URLs.
		// Serve them explicitly so crawlers receive the correct content type.
		if !strings.Contains(pathpkg.Base(cleanPath), ".") && s.servePrettyHTML(c, cleanPath+".html") {
			return
		}

		// Keep the crawlable snapshot for the public root, but never use it as the
		// runtime shell for authenticated or client-side SPA routes. The snapshot
		// is rendered before Vue mounts, so reusing it here causes a visible
		// homepage flash on every deep link.
		if cleanPath == "index.html" || !s.fileExists(cleanPath) {
			if path == "/" && shouldServeStaticSEOSnapshot(c.GetHeader("User-Agent")) {
				s.serveIndexHTML(c)
			} else {
				s.serveAppHTML(c)
			}
			return
		}

		// Serve static files normally (hashed assets get long-lived cache headers)
		if isFingerprintedEmbeddedAssetPath(cleanPath) {
			applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
		}
		s.fileServer.ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}

func (s *FrontendServer) servePrettyHTML(c *gin.Context, htmlPath string) bool {
	file, err := s.distFS.Open(htmlPath)
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		return false
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
	return true
}

func (s *FrontendServer) fileExists(path string) bool {
	file, err := s.distFS.Open(path)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

// tryServeOverride checks if a local override file exists and serves it.
// Files in overrideDir take precedence over embedded files.
func (s *FrontendServer) tryServeOverride(c *gin.Context, cleanPath string) bool {
	if s.overrideDir == "" {
		return false
	}
	filePath := filepath.Join(s.overrideDir, filepath.Clean("/"+cleanPath))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	// Overrides may change without a new name.
	c.File(filePath)
	c.Abort()
	return true
}

func (s *FrontendServer) serveIndexHTML(c *gin.Context) {
	s.serveHTML(c, s.baseHTML, s.cache)
}

// serveAppHTML serves the empty runtime shell used by SPA routes. Public SEO
// routes and the root page keep their static snapshot, while deep links start
// directly at the Vue mount point without showing that snapshot first.
func (s *FrontendServer) serveAppHTML(c *gin.Context) {
	s.serveHTML(c, s.appHTML, s.appCache)
}

func (s *FrontendServer) serveHTML(c *gin.Context, baseHTML []byte, cache *HTMLCache) {
	// Get nonce from context (generated by SecurityHeaders middleware)
	nonce := middleware.GetNonceFromContext(c)

	// Check cache first
	cached := cache.Get()
	if cached != nil {
		// Check If-None-Match for 304 response
		if match := c.GetHeader("If-None-Match"); match == cached.ETag {
			c.Status(http.StatusNotModified)
			c.Abort()
			return
		}

		// Replace nonce placeholder with actual nonce before serving
		content := replaceNoncePlaceholder(cached.Content, nonce)

		c.Header("ETag", cached.ETag)
		c.Header("Cache-Control", "no-cache") // Must revalidate
		c.Data(http.StatusOK, "text/html; charset=utf-8", content)
		c.Abort()
		return
	}

	// Cache miss - fetch settings and render
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	settings, err := s.settings.GetPublicSettingsForInjection(ctx)
	if err != nil {
		// Fallback: serve without injection
		c.Data(http.StatusOK, "text/html; charset=utf-8", baseHTML)
		c.Abort()
		return
	}

	settingsJSON, err := json.Marshal(settings)
	if err != nil {
		// Fallback: serve without injection
		c.Data(http.StatusOK, "text/html; charset=utf-8", baseHTML)
		c.Abort()
		return
	}

	rendered := injectSettingsInto(baseHTML, settingsJSON)
	cache.Set(rendered, settingsJSON)

	// Replace nonce placeholder with actual nonce before serving
	content := replaceNoncePlaceholder(rendered, nonce)

	cached = cache.Get()
	if cached != nil {
		c.Header("ETag", cached.ETag)
	}
	c.Header("Cache-Control", "no-cache")
	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

func (s *FrontendServer) injectSettings(settingsJSON []byte) []byte {
	return injectSettingsInto(s.baseHTML, settingsJSON)
}

func injectSettingsInto(baseHTML, settingsJSON []byte) []byte {
	// Create the script tag to inject with nonce placeholder
	// The placeholder will be replaced with actual nonce at request time
	script := []byte(`<script nonce="` + NonceHTMLPlaceholder + `">window.__APP_CONFIG__=` + string(settingsJSON) + `;</script>`)

	// Inject before </head>
	headClose := []byte("</head>")
	baseHTML = injectSiteFavicon(baseHTML, settingsJSON)
	result := bytes.Replace(baseHTML, headClose, append(script, headClose...), 1)

	// Keep the route-specific static title generated by the SEO build. Vue
	// updates the title after boot for authenticated and custom-brand routes;
	// rewriting it here would hide the crawlable homepage metadata.
	return result
}

// stripStaticSEOSnapshot removes the build-time public snapshot and its
// styles from index.html while preserving the actual app mount point. The
// generated index contains exactly one #app wrapper, so replacing its inner
// content avoids a brittle dependency on the snapshot's nested markup.
func stripStaticSEOSnapshot(html []byte) []byte {
	cleaned := removeHTMLBlockByMarker(html, []byte(`<style id="seo-snapshot-style">`), []byte(`</style>`))
	appMarker := []byte(`<div id="app">`)
	appStart := bytes.Index(cleaned, appMarker)
	if appStart == -1 {
		return cleaned
	}
	contentStart := appStart + len(appMarker)
	closingMarker := []byte(`</div>`)
	closingRelative := bytes.LastIndex(cleaned[contentStart:], closingMarker)
	if closingRelative == -1 {
		return cleaned
	}
	closingStart := contentStart + closingRelative
	result := make([]byte, 0, len(cleaned)-(closingStart-contentStart))
	result = append(result, cleaned[:contentStart]...)
	result = append(result, cleaned[closingStart:]...)
	return result
}

func removeHTMLBlockByMarker(html, openMarker, closeMarker []byte) []byte {
	start := bytes.Index(html, openMarker)
	if start == -1 {
		return html
	}
	contentStart := start + len(openMarker)
	closeRelative := bytes.Index(html[contentStart:], closeMarker)
	if closeRelative == -1 {
		return html
	}
	end := contentStart + closeRelative + len(closeMarker)
	result := make([]byte, 0, len(html)-(end-start))
	result = append(result, html[:start]...)
	result = append(result, html[end:]...)
	return result
}

// shouldServeStaticSEOSnapshot keeps crawlable HTML for bots and link
// unfurlers, while normal browsers receive the runtime shell immediately.
// An empty user agent is treated as a crawler-friendly request so direct
// command-line fetches and SEO checks still receive the snapshot.
func shouldServeStaticSEOSnapshot(userAgent string) bool {
	ua := strings.ToLower(strings.TrimSpace(userAgent))
	if ua == "" {
		return true
	}
	for _, marker := range []string{
		"bot",
		"crawler",
		"spider",
		"slurp",
		"facebookexternalhit",
		"linkedinbot",
		"twitterbot",
		"whatsapp",
		"telegram",
	} {
		if strings.Contains(ua, marker) {
			return true
		}
	}
	return false
}

// injectSiteTitle replaces the static <title> in HTML with the configured site name.
// This ensures the browser tab shows the correct title before JS executes.
func injectSiteTitle(html, settingsJSON []byte) []byte {
	var cfg struct {
		SiteName    string `json:"site_name"`
		SiteTagline string `json:"site_tagline"`
	}
	if err := json.Unmarshal(settingsJSON, &cfg); err != nil || cfg.SiteName == "" {
		return html
	}

	// Find and replace the existing <title>...</title>
	titleStart := bytes.Index(html, []byte("<title>"))
	titleEnd := bytes.Index(html, []byte("</title>"))
	if titleStart == -1 || titleEnd == -1 || titleEnd <= titleStart {
		return html
	}

	// 后缀跟随站点业务定位（默认销售文案）；后台可通过 site_tagline 配置覆盖
	suffix := strings.TrimSpace(cfg.SiteTagline)
	// Do not expose the legacy upstream default as a custom tagline.
	if suffix == "" || suffix == "AI API Gateway" {
		suffix = "ChatGPT 代充值与成品号"
	}
	newTitle := []byte("<title>" + htmlpkg.EscapeString(cfg.SiteName) + " - " + htmlpkg.EscapeString(suffix) + "</title>")
	var buf bytes.Buffer
	buf.Write(html[:titleStart])
	buf.Write(newTitle)
	buf.Write(html[titleEnd+len("</title>"):])
	return buf.Bytes()
}

// replaceNoncePlaceholder replaces the nonce placeholder with actual nonce value
func replaceNoncePlaceholder(html []byte, nonce string) []byte {
	return bytes.ReplaceAll(html, []byte(NonceHTMLPlaceholder), []byte(nonce))
}

// ServeEmbeddedFrontend returns a middleware for serving embedded frontend
// This is the legacy function for backward compatibility when no settings provider is available
func ServeEmbeddedFrontend() gin.HandlerFunc {
	distFS, err := fs.Sub(frontendFS, "dist")
	if err != nil {
		panic("failed to get dist subdirectory: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(distFS))
	overrideDir := filepath.Join("data", "public")

	return func(c *gin.Context) {
		path := c.Request.URL.Path

		if shouldBypassEmbeddedFrontend(path) {
			c.Next()
			return
		}

		cleanPath := strings.TrimPrefix(path, "/")
		if cleanPath == "" {
			cleanPath = "index.html"
		}

		if tryServeOverrideFile(c, overrideDir, cleanPath) {
			return
		}
		if cleanPath == "logo.png" && serveLegacyLogo(c, distFS) {
			return
		}

		if cleanPath == "index.html" {
			if path == "/" && shouldServeStaticSEOSnapshot(c.GetHeader("User-Agent")) {
				serveIndexHTML(c, distFS)
			} else {
				serveAppHTML(c, distFS)
			}
			return
		}

		if file, err := distFS.Open(cleanPath); err == nil {
			_ = file.Close()
			if isFingerprintedEmbeddedAssetPath(cleanPath) {
				applyStaticAssetCacheHeaders(c.Writer.Header(), cleanPath)
			}
			fileServer.ServeHTTP(c.Writer, c.Request)
			c.Abort()
			return
		}

		if !strings.Contains(pathpkg.Base(cleanPath), ".") {
			htmlPath := cleanPath + ".html"
			if file, err := distFS.Open(htmlPath); err == nil {
				defer func() { _ = file.Close() }()
				if content, readErr := io.ReadAll(file); readErr == nil {
					c.Header("Cache-Control", "no-cache")
					c.Data(http.StatusOK, "text/html; charset=utf-8", content)
					c.Abort()
					return
				}
			}
		}

		serveAppHTML(c, distFS)
	}
}

// tryServeOverrideFile is a standalone version of tryServeOverride for legacy usage.
func tryServeOverrideFile(c *gin.Context, overrideDir, cleanPath string) bool {
	if overrideDir == "" {
		return false
	}
	filePath := filepath.Join(overrideDir, filepath.Clean("/"+cleanPath))
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return false
	}
	// Overrides may change without a new name.
	c.File(filePath)
	c.Abort()
	return true
}

func shouldBypassEmbeddedFrontend(path string) bool {
	trimmed := strings.TrimSpace(path)
	return strings.HasPrefix(trimmed, "/api/") ||
		strings.HasPrefix(trimmed, "/v1/") ||
		strings.HasPrefix(trimmed, "/v1beta/") ||
		strings.HasPrefix(trimmed, "/backend-api/") ||
		strings.HasPrefix(trimmed, "/antigravity/") ||
		strings.HasPrefix(trimmed, "/setup/") ||
		trimmed == "/health" ||
		trimmed == "/health/live" ||
		trimmed == "/health/ready" ||
		trimmed == "/responses" ||
		strings.HasPrefix(trimmed, "/responses/") ||
		trimmed == "/alpha/search" ||
		// Codex 自定义供应商把 base_url 直接当作根（不带 /v1），模型清单会请求
		// /models。若这里不放行，该请求会被 SPA 中间件当成深路由返回 index.html，
		// 客户端解析失败后只能退回本地缓存，新模型（如 GPT-6.3）就不会出现在选择器里。
		trimmed == "/models" ||
		trimmed == "/chat/completions" ||
		trimmed == "/embeddings" ||
		strings.HasPrefix(trimmed, "/videos/") ||
		strings.HasPrefix(trimmed, "/images/")
}

func serveIndexHTML(c *gin.Context, fsys fs.FS) {
	serveHTMLFromFS(c, fsys, false)
}

func serveAppHTML(c *gin.Context, fsys fs.FS) {
	serveHTMLFromFS(c, fsys, true)
}

func serveHTMLFromFS(c *gin.Context, fsys fs.FS, appShell bool) {
	file, err := fsys.Open("index.html")
	if err != nil {
		c.String(http.StatusNotFound, "Frontend not found")
		c.Abort()
		return
	}
	defer func() { _ = file.Close() }()

	content, err := io.ReadAll(file)
	if err != nil {
		c.String(http.StatusInternalServerError, "Failed to read index.html")
		c.Abort()
		return
	}
	if appShell {
		content = stripStaticSEOSnapshot(content)
	}

	c.Data(http.StatusOK, "text/html; charset=utf-8", content)
	c.Abort()
}

func HasEmbeddedFrontend() bool {
	_, err := frontendFS.ReadFile("dist/index.html")
	return err == nil
}

// Keep old clients requesting a PNG working after the move to logo.svg.
func serveLegacyLogo(c *gin.Context, dist fs.FS) bool {
	if _, err := fs.Stat(dist, "logo.png"); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if _, err := fs.Stat(dist, "icon-192.png"); err != nil {
		return false
	}
	c.FileFromFS("/icon-192.png", http.FS(dist))
	c.Abort()
	return true
}

// Only Vite's content-addressed embedded files have an immutable URL.
var viteAsset = regexp.MustCompile(`^assets/[^/]+-[A-Za-z0-9_-]{8}\.[A-Za-z0-9]+$`)

func isFingerprintedEmbeddedAssetPath(p string) bool { return viteAsset.MatchString(p) }

var inlineIcon = regexp.MustCompile(`^data:image/(png|jpeg|gif|webp|x-icon);base64,[A-Za-z0-9+/]+={0,2}$`)

// Only replace known build templates, never user-supplied HTML or a custom link.
func injectSiteFavicon(page, settings []byte) []byte {
	var cfg struct {
		Logo string `json:"site_logo"`
	}
	if json.Unmarshal(settings, &cfg) != nil {
		return page
	}
	src := strings.TrimSpace(cfg.Logo)
	if src == "" || strings.ContainsAny(src, "\\\r\n\t") || strings.Contains(src, NonceHTMLPlaceholder) {
		return page
	}
	u, err := url.Parse(src)
	if err != nil || u.User != nil {
		return page
	}
	local := strings.HasPrefix(src, "/") && !strings.HasPrefix(src, "//")
	if !local && !(u.Scheme == "https" && u.Hostname() != "") && !inlineIcon.MatchString(src) {
		return page
	}
	link := []byte(`<link rel="icon" href="` + htmlpkg.EscapeString(src) + `" />`)
	for _, prev := range []string{`<link rel="icon" type="image/png" href="/logo.png" />`, `<link rel="icon" href="/logo.png" />`, `<link rel="icon" type="image/svg+xml" href="/logo.svg" />`, `<link rel="icon" href="/favicon.ico" />`} {
		page = bytes.Replace(page, []byte(prev), link, 1)
	}
	return page
}
