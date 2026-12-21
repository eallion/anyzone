package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"anyzone/internal/core/config"
)

type StoreData struct {
	Settings config.Settings  `json:"settings"`
	Accounts []config.Account `json:"accounts"`
}

type Store struct {
	mu       sync.RWMutex
	filePath string
	data     StoreData
}

func NewStore() (*Store, error) {
	configPath, err := resolveConfigFilePath()
	if err != nil {
		return nil, err
	}

	return NewStoreAt(configPath)
}

// NewStoreAt 在指定配置文件路径初始化数据仓库
func NewStoreAt(configPath string) (*Store, error) {
	s := &Store{
		filePath: configPath,
		data: StoreData{
			Settings: config.DefaultSettings(),
			Accounts: make([]config.Account, 0),
		},
	}

	if err := s.load(); err != nil {
		// 如果文件不存在，初始化空文件
		if os.IsNotExist(err) {
			if err := s.save(); err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	return s, nil
}

// resolveConfigFilePath 自动判断便携模式或系统标准配置目录
func resolveConfigFilePath() (string, error) {
	// 检查当前目录下是否存在便携目录 anyzone_data
	portableDir := "anyzone_data"
	if fi, err := os.Stat(portableDir); err == nil && fi.IsDir() {
		return filepath.Join(portableDir, "anyzone.json"), nil
	}

	// 否则使用系统标准用户配置目录
	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		userConfigDir = "."
	}

	targetDir := filepath.Join(userConfigDir, "anyzone")
	if err := os.MkdirAll(targetDir, 0700); err != nil {
		return "", err
	}

	return filepath.Join(targetDir, "anyzone.json"), nil
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}

	data := StoreData{Settings: config.DefaultSettings(), Accounts: make([]config.Account, 0)}
	if err := json.Unmarshal(raw, &data); err != nil {
		backup, bakErr := os.ReadFile(s.filePath + ".bak")
		if bakErr == nil {
			recovered := StoreData{Settings: config.DefaultSettings(), Accounts: make([]config.Account, 0)}
			if json.Unmarshal(backup, &recovered) == nil {
				s.data = recovered
				return s.save()
			}
		}
		return err
	}
	if data.Accounts == nil {
		data.Accounts = make([]config.Account, 0)
	}
	// 兼容旧版本：开启过自动隐藏 NS 未生效域名时，清理当时写入的隐藏列表，
	// 现在所有域名均按厂商 API 返回结果展示，不再按公网 NS 归属隐藏。
	var legacy map[string]any
	if json.Unmarshal(raw, &legacy) == nil {
		if settingsMap, ok := legacy["settings"].(map[string]any); ok {
			if autoHide, ok := settingsMap["auto_hide_mismatched_ns"].(bool); ok && autoHide && len(data.Settings.HiddenZones) > 0 {
				data.Settings.HiddenZones = []string{}
				s.data = data
				return s.save()
			}
		}
	}
	s.data = data
	return nil
}

func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	if oldRaw, err := os.ReadFile(s.filePath); err == nil && len(oldRaw) > 0 {
		_ = os.WriteFile(s.filePath+".bak", oldRaw, 0600)
	}
	tmpPath := s.filePath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func cloneSettings(in config.Settings) config.Settings {
	out := in
	out.HiddenZones = append([]string{}, in.HiddenZones...)
	return out
}

func (s *Store) GetSettings() config.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSettings(s.data.Settings)
}

func (s *Store) SaveSettings(settings config.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.data.Settings
	s.data.Settings = cloneSettings(settings)
	if err := s.save(); err != nil {
		s.data.Settings = old
		return err
	}
	return nil
}

// SaveAll 原子更新全局设置与账号列表，避免密钥更新与密文落盘不一致
func (s *Store) SaveAll(settings config.Settings, accounts []config.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	oldData := s.data
	updatedAccounts := make([]config.Account, len(accounts))
	copy(updatedAccounts, accounts)
	s.data = StoreData{
		Settings: settings,
		Accounts: updatedAccounts,
	}
	if err := s.save(); err != nil {
		s.data = oldData
		return err
	}
	return nil
}

func (s *Store) ListAccounts() []config.Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	accounts := make([]config.Account, len(s.data.Accounts))
	copy(accounts, s.data.Accounts)
	return accounts
}

func (s *Store) AddAccount(acc config.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.data.Accounts
	next := append(append([]config.Account{}, old...), acc)
	s.data.Accounts = next
	if err := s.save(); err != nil {
		s.data.Accounts = old
		return err
	}
	return nil
}

func (s *Store) UpdateAccount(acc config.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, a := range s.data.Accounts {
		if a.ID == acc.ID {
			old := s.data.Accounts[i]
			s.data.Accounts[i] = acc
			if err := s.save(); err != nil {
				s.data.Accounts[i] = old
				return err
			}
			return nil
		}
	}
	return os.ErrNotExist
}

func (s *Store) DeleteAccount(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.data.Accounts
	filtered := make([]config.Account, 0, len(old))
	for _, a := range old {
		if a.ID != id {
			filtered = append(filtered, a)
		}
	}
	s.data.Accounts = filtered
	if err := s.save(); err != nil {
		s.data.Accounts = old
		return err
	}
	return nil
}

// Reset 清空全部数据与设置，恢复到初始未设置 PIN 状态
func (s *Store) Reset() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = StoreData{
		Settings: config.DefaultSettings(),
		Accounts: make([]config.Account, 0),
	}
	return s.save()
}

// ExportJSON 导出完整配置（包含设置与加密后的账号凭据）。
func (s *Store) ExportJSON() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return json.MarshalIndent(s.data, "", "  ")
}

// ParseStoreData 解析导入的配置内容，按默认设置补齐缺失字段。
func ParseStoreData(raw []byte) (StoreData, error) {
	data := StoreData{Settings: config.DefaultSettings(), Accounts: make([]config.Account, 0)}
	if err := json.Unmarshal(raw, &data); err != nil {
		return StoreData{}, fmt.Errorf("配置文件格式错误: %w", err)
	}
	if data.Accounts == nil {
		data.Accounts = make([]config.Account, 0)
	}
	return data, nil
}

// ReplaceData 原子替换全部配置与账号数据，失败时回滚内存状态。
func (s *Store) ReplaceData(data StoreData) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.data
	s.data = StoreData{Settings: cloneSettings(data.Settings), Accounts: append([]config.Account{}, data.Accounts...)}
	if err := s.save(); err != nil {
		s.data = old
		return err
	}
	return nil
}
