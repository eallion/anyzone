package assets

import (
	_ "embed"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

//go:embed build/appicon.png
var iconPNG []byte

var iconOnce sync.Once

// GetAppIconPNG 返回内嵌的 512x512 应用图标字节流，避免启动时重复生成。
func GetAppIconPNG() []byte {
	iconOnce.Do(func() {})
	return iconPNG
}

// EnsureLinuxDesktopIntegration 仅在 Linux 开发环境下注册用户级图标与 Desktop Entry。
func EnsureLinuxDesktopIntegration() {
	if runtime.GOOS != "linux" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	iconDir := filepath.Join(home, ".local", "share", "icons", "hicolor", "512x512", "apps")
	iconPath := filepath.Join(iconDir, "anyzone.png")
	if _, err := os.Stat(iconPath); err != nil {
		_ = os.MkdirAll(iconDir, 0755)
		_ = os.WriteFile(iconPath, iconPNG, 0644)
	}

	if _, err := os.Stat("/usr/share/applications/anyzone.desktop"); err == nil {
		return
	}
	appsDir := filepath.Join(home, ".local", "share", "applications")
	desktopPath := filepath.Join(appsDir, "anyzone.desktop")
	if _, err := os.Stat(desktopPath); err == nil {
		return
	}
	execPath, err := os.Executable()
	if err != nil || execPath == "" {
		execPath = "anyzone"
	}
	_ = os.MkdirAll(appsDir, 0755)
	entry := "[Desktop Entry]\nVersion=1.0\nType=Application\nName=AnyZone\nGenericName=DNS Management\n" +
		"Comment=Universal DNS Management Desktop Client\nExec=env WEBKIT_DISABLE_DMABUF_RENDERER=1 " + execPath + "\n" +
		"Icon=anyzone\nTerminal=false\nCategories=Network;\nStartupWMClass=AnyZone\n"
	_ = os.WriteFile(desktopPath, []byte(entry), 0644)
}
