package desktopui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"anyzone/internal/service"

	"github.com/egoist/mygo"
)

var (
	configSaveDialog = func(parent *mygo.Window, defaultPath string) (string, error) {
		return mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      parent,
			Title:       "导出 AnyZone 配置",
			DefaultPath: defaultPath,
			Filters: []mygo.FileFilter{
				{Name: "JSON 配置文件", Extensions: []string{"json"}},
			},
		})
	}
	configOpenDialog = func(parent *mygo.Window) (string, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: parent,
			Title:  "导入 AnyZone 配置",
			Filters: []mygo.FileFilter{
				{Name: "JSON 配置文件", Extensions: []string{"json"}},
			},
		})
		if err != nil {
			return "", err
		}
		if len(paths) == 0 {
			return "", nil
		}
		return paths[0], nil
	}
)

const defaultConfigExportName = "anyzone-backup.json"

func writeConfigFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(path, 0600)
}

func (m *Model) exportConfigToFile() (string, error) {
	path, err := configSaveDialog(m.window, defaultConfigExportName)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if filepath.Ext(path) == "" {
		path += ".json"
	}
	data, err := m.app.ExportConfigJSON()
	if err != nil {
		return "", err
	}
	if err := writeConfigFile(path, data); err != nil {
		return "", err
	}
	return path, nil
}

func (m *Model) importConfigFromFile() (string, error) {
	path, err := configOpenDialog(m.window)
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Size() > service.MaxConfigImportBytes {
		return "", fmt.Errorf("配置文件过大，最大允许 %d MiB", service.MaxConfigImportBytes>>20)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if len(raw) == 0 {
		return "", errors.New("配置文件为空")
	}
	if err := m.app.ImportConfigJSON(raw); err != nil {
		return "", err
	}
	return path, nil
}

// ExportConfig 通过原生保存对话框导出完整配置；取消时不做任何事。
func (m *Model) ExportConfig() error {
	m.touch()
	path, err := m.exportConfigToFile()
	if err != nil {
		m.notify("导出配置失败", "error", err.Error())
		return err
	}
	if path == "" {
		return nil
	}
	m.notify("配置已导出", "success", path)
	return nil
}

func (m *Model) applyImportedConfig(path string) {
	st := m.app.GetSettings()
	configured := m.app.IsPinConfigured()
	m.settings.Set(st)
	m.pinConfigured.Set(configured)
	m.lock(true)
	m.applyTheme(st.Theme)
	if configured {
		m.phase.Set(PhaseUnlock)
		m.notify("配置导入成功，请使用对应 PIN 解锁", "success", path)
	} else {
		m.phase.Set(PhaseSetup)
		m.notify("配置导入成功，请设置新的 PIN 码", "success", path)
	}
}

// ImportConfig 通过原生打开对话框导入配置；成功后锁定并要求对应 PIN 解锁。
func (m *Model) ImportConfig() error {
	m.touch()
	path, err := m.importConfigFromFile()
	if err != nil {
		m.notify("导入配置失败", "error", err.Error())
		return err
	}
	if path == "" {
		return nil
	}
	m.applyImportedConfig(path)
	return nil
}

func (m *Model) startExportConfig(onDone func(err error)) {
	if m.ctx == nil {
		err := m.ExportConfig()
		if onDone != nil {
			onDone(err)
		}
		return
	}
	ctx := m.ctx
	go func() {
		path, err := m.exportConfigToFile()
		ctx.Post(func() {
			if err != nil {
				m.notify("导出配置失败", "error", err.Error())
			} else if path != "" {
				m.notify("配置已导出", "success", path)
			}
			if onDone != nil {
				onDone(err)
			}
		})
	}()
}

func (m *Model) startImportConfig(onDone func(err error)) {
	if m.ctx == nil {
		err := m.ImportConfig()
		if onDone != nil {
			onDone(err)
		}
		return
	}
	ctx := m.ctx
	go func() {
		path, err := m.importConfigFromFile()
		ctx.Post(func() {
			if err != nil {
				m.notify("导入配置失败", "error", err.Error())
			} else if path != "" {
				m.applyImportedConfig(path)
			}
			if onDone != nil {
				onDone(err)
			}
		})
	}()
}
