package main

import (
	"fmt"

	"anyzone/internal/core/config"
	"anyzone/internal/core/store"
	"anyzone/internal/service"
)

type App = service.App
type ZoneCheckReq = service.ZoneCheckReq
type providerFactoryFunc = service.ProviderFactoryFunc

const maxConfigImportBytes = service.MaxConfigImportBytes

func NewApp() (*App, error) {
	s, err := store.NewStore()
	if err != nil {
		return nil, fmt.Errorf("初始化本地数据仓库失败: %w", err)
	}
	return newAppWithStore(s), nil
}

func newAppWithStore(st *store.Store) *App {
	return service.NewAppWithStore(st)
}

func credentialHint(providerKey string, creds config.Credentials) string {
	return service.CredentialHint(providerKey, creds)
}
