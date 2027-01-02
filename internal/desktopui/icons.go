package desktopui

import (
	"embed"
	"path/filepath"
	"strings"
	"sync"

	"anyzone/internal/core/assets"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed assets/providers/*
var providerAssets embed.FS

var (
	appBitmapOnce sync.Once
	appBitmap     *ui.Bitmap

	providerMu      sync.Mutex
	providerBitmaps = map[string]*ui.Bitmap{}
	providerSVGs    = map[string]*ui.SVG{}
	providerFailed  = map[string]bool{}

	iconOnce  sync.Once
	iconCache = map[string]*ui.SVG{}
)

const (
	svgCheck        = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12l5 5L20 7"/></svg>`
	svgChevronRight = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M9 6l6 6-6 6"/></svg>`
	svgChevronDown  = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9l6 6 6-6"/></svg>`
	svgCopy         = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg>`
	svgEdit         = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20h4l10.5-10.5a2.1 2.1 0 0 0-3-3L5 17v3z"/><path d="M13.5 6.5l4 4"/></svg>`
	svgTrash        = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 7h16"/><path d="M9 7V4h6v3"/><path d="M6 7l1 13h10l1-13"/><path d="M10 11v6M14 11v6"/></svg>`
	svgPlus         = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>`
	svgRefresh      = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 11a8 8 0 1 0-2.3 5.7"/><path d="M20 4v7h-7"/></svg>`
	svgBroadcast    = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><circle cx="12" cy="12" r="2"/><path d="M8.5 8.5a5 5 0 0 0 0 7M15.5 8.5a5 5 0 0 1 0 7M5.5 5.5a9 9 0 0 0 0 13M18.5 5.5a9 9 0 0 1 0 13"/></svg>`
	svgSort         = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 5v14M8 19l-3-3M8 19l3-3M16 19V5M16 5l-3 3M16 5l3 3"/></svg>`
	svgEye          = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.6-6 10-6 10 6 10 6-3.6 6-10 6-10-6-10-6z"/><circle cx="12" cy="12" r="2.5"/></svg>`
	svgEyeOff       = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 3l18 18"/><path d="M10.6 6.2A10.7 10.7 0 0 1 12 6c6.4 0 10 6 10 6a17 17 0 0 1-3 3.7M6.3 7.4A17 17 0 0 0 2 12s3.6 6 10 6c1.4 0 2.7-.3 3.9-.7"/><path d="M9.9 9.9a3 3 0 0 0 4.2 4.2"/></svg>`
	svgLock         = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/></svg>`
	svgGlobe        = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.8 5.6 3.8 9s-1.3 6.4-3.8 9c-2.5-2.6-3.8-5.6-3.8-9S9.5 5.6 12 3z"/></svg>`
	svgMore         = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><circle cx="5" cy="12" r="1.7"/><circle cx="12" cy="12" r="1.7"/><circle cx="19" cy="12" r="1.7"/></svg>`
	svgSwap         = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 8h15M15 4l4 4-4 4M20 16H5M9 12l-4 4 4 4"/></svg>`
)

func parseIcon(name, raw string) *ui.SVG {
	iconOnce.Do(func() {})
	if svg, ok := iconCache[name]; ok {
		return svg
	}
	svg, err := ui.ParseSVG([]byte(raw))
	if err != nil {
		return nil
	}
	iconCache[name] = svg
	return svg
}

func iconElement(name, raw string, size float32) ui.Element {
	svg := parseIcon(name, raw)
	if svg == nil {
		return ui.Box().Style(s.Width(size), s.Height(size))
	}
	return ui.Icon(svg).Style(s.Width(size), s.Height(size))
}

func appIconElement(size float32) ui.Element {
	appBitmapOnce.Do(func() {
		if bmp, err := ui.DecodeBitmapScaled(assets.GetAppIconPNG(), 128); err == nil {
			appBitmap = bmp
		}
	})
	if appBitmap == nil {
		return iconElement("globe", svgGlobe, size)
	}
	return ui.Image(appBitmap).Fit(ui.Contain).Style(s.Width(size), s.Height(size), s.Radius(6))
}

func providerLogoAsset(providerKey string) string {
	switch providerKey {
	case "cloudflare":
		return "cloudflare.svg"
	case "aliyun", "aliyun_esa":
		return "alibabacloud.svg"
	case "tencent_cloud":
		return "tencentcloud.svg"
	case "tencent_edgeone":
		return "edgeone.svg"
	case "dnspod":
		return "dnspod.png"
	case "huawei":
		return "huaweicloud.svg"
	case "porkbun":
		return "porkbun.svg"
	case "hetzner":
		return "hetzner.svg"
	case "digitalocean":
		return "digitalocean.svg"
	case "godaddy":
		return "godaddy.svg"
	case "volcengine":
		return "volcengine.png"
	case "baota":
		return "baota.png"
	case "vultr":
		return "vultr.png"
	case "bunny":
		return "bunny.png"
	case "desec":
		return "desec.png"
	case "powerdns":
		return "powerdns.svg"
	}
	return ""
}

func providerLogoElement(providerKey string, size float32) ui.Element {
	file := providerLogoAsset(providerKey)
	if file == "" {
		return iconElement("globe", svgGlobe, size)
	}
	raw, err := providerAssets.ReadFile(filepath.Join("assets/providers", file))
	if err != nil {
		return iconElement("globe", svgGlobe, size)
	}
	providerMu.Lock()
	defer providerMu.Unlock()
	if strings.HasSuffix(file, ".svg") {
		svg, ok := providerSVGs[file]
		if !ok && !providerFailed[file] {
			parsed, parseErr := ui.ParseSVG(raw)
			if parseErr != nil {
				providerFailed[file] = true
			} else {
				svg = parsed
				providerSVGs[file] = svg
			}
		}
		if svg != nil {
			return ui.Image(svg).Fit(ui.Contain).Style(s.Width(size), s.Height(size))
		}
		return iconElement("globe", svgGlobe, size)
	}
	bmp, ok := providerBitmaps[file]
	if !ok && !providerFailed[file] {
		decoded, decodeErr := ui.DecodeBitmapScaled(raw, 64)
		if decodeErr != nil {
			providerFailed[file] = true
		} else {
			bmp = decoded
			providerBitmaps[file] = bmp
		}
	}
	if bmp == nil {
		return iconElement("globe", svgGlobe, size)
	}
	return ui.Image(bmp).Fit(ui.Contain).Style(s.Width(size), s.Height(size))
}
