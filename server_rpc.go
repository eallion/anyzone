//go:build server

package main

import (
	"encoding/json"
	"fmt"

	"anyzone/internal/core/config"
	"anyzone/internal/provider"
)

type rpcHandler func(app *App, args []json.RawMessage) (any, error)

func rpcResult[T any](value T, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return value, nil
}

func rpcDone(err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return nil, nil
}

// decodeRPCArgs 将位置参数严格解码到目标变量，参数数量或类型不符时返回错误。
func decodeRPCArgs(raw []json.RawMessage, targets ...any) error {
	if len(raw) != len(targets) {
		return fmt.Errorf("参数数量错误：期望 %d 个，实际 %d 个", len(targets), len(raw))
	}
	for i := range raw {
		if err := json.Unmarshal(raw[i], targets[i]); err != nil {
			return fmt.Errorf("第 %d 个参数格式错误: %w", i+1, err)
		}
	}
	return nil
}

func redactSettingsForSession(result any, hasValidSession bool) any {
	if hasValidSession {
		return result
	}
	settings, ok := result.(config.Settings)
	if !ok {
		return result
	}
	settings.ProxyURL = ""
	settings.HiddenZones = []string{}
	return settings
}

// buildRPCMethods 显式列出浏览器可调用的 App 方法，避免反射暴露内部辅助方法。
func buildRPCMethods() map[string]rpcHandler {
	return map[string]rpcHandler{
		"IsPinConfigured": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			return app.IsPinConfigured(), nil
		},
		"SetupPin": func(app *App, raw []json.RawMessage) (any, error) {
			var pin string
			if err := decodeRPCArgs(raw, &pin); err != nil {
				return nil, err
			}
			return rpcDone(app.SetupPin(pin))
		},
		"VerifyPin": func(app *App, raw []json.RawMessage) (any, error) {
			var pin string
			if err := decodeRPCArgs(raw, &pin); err != nil {
				return nil, err
			}
			return rpcDone(app.VerifyPin(pin))
		},
		"Lock": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			app.Lock()
			return nil, nil
		},
		"ResetApp": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			return rpcDone(app.ResetApp())
		},
		"GetSettings": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			return app.GetSettings(), nil
		},
		"SaveSettings": func(app *App, raw []json.RawMessage) (any, error) {
			var settings config.Settings
			if err := decodeRPCArgs(raw, &settings); err != nil {
				return nil, err
			}
			return rpcDone(app.SaveSettings(settings))
		},
		"ListAccounts": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			return rpcResult(app.ListAccounts())
		},
		"GetAccountDetail": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID string
			if err := decodeRPCArgs(raw, &accountID); err != nil {
				return nil, err
			}
			return rpcResult(app.GetAccountDetail(accountID))
		},
		"AddAccount": func(app *App, raw []json.RawMessage) (any, error) {
			var name, providerType, credsJSON, customProxy string
			if err := decodeRPCArgs(raw, &name, &providerType, &credsJSON, &customProxy); err != nil {
				return nil, err
			}
			return rpcResult(app.AddAccount(name, providerType, credsJSON, customProxy))
		},
		"UpdateAccount": func(app *App, raw []json.RawMessage) (any, error) {
			var id, name, providerType, credsJSON, customProxy string
			if err := decodeRPCArgs(raw, &id, &name, &providerType, &credsJSON, &customProxy); err != nil {
				return nil, err
			}
			return rpcDone(app.UpdateAccount(id, name, providerType, credsJSON, customProxy))
		},
		"DeleteAccount": func(app *App, raw []json.RawMessage) (any, error) {
			var id string
			if err := decodeRPCArgs(raw, &id); err != nil {
				return nil, err
			}
			return rpcDone(app.DeleteAccount(id))
		},
		"TestAccountConnection": func(app *App, raw []json.RawMessage) (any, error) {
			var providerType, credsJSON string
			if err := decodeRPCArgs(raw, &providerType, &credsJSON); err != nil {
				return nil, err
			}
			return rpcDone(app.TestAccountConnection(providerType, credsJSON))
		},
		"TestAccountByID": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID string
			if err := decodeRPCArgs(raw, &accountID); err != nil {
				return nil, err
			}
			return rpcDone(app.TestAccountByID(accountID))
		},
		"ListZones": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID string
			if err := decodeRPCArgs(raw, &accountID); err != nil {
				return nil, err
			}
			return rpcResult(app.ListZones(accountID))
		},
		"ListAllZones": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			return rpcResult(app.ListAllZones())
		},
		"CheckZonesNSBatch": func(app *App, raw []json.RawMessage) (any, error) {
			var items []ZoneCheckReq
			if err := decodeRPCArgs(raw, &items); err != nil {
				return nil, err
			}
			return app.CheckZonesNSBatch(items), nil
		},
		"ToggleHideZone": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID, zoneName string
			var hide bool
			if err := decodeRPCArgs(raw, &accountID, &zoneName, &hide); err != nil {
				return nil, err
			}
			return rpcDone(app.ToggleHideZone(accountID, zoneName, hide))
		},
		"RestoreAllHiddenZones": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			return rpcDone(app.RestoreAllHiddenZones())
		},
		"ListRecords": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID, zoneID, zoneName string
			if err := decodeRPCArgs(raw, &accountID, &zoneID, &zoneName); err != nil {
				return nil, err
			}
			return rpcResult(app.ListRecords(accountID, zoneID, zoneName))
		},
		"CreateRecord": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID, zoneID, zoneName string
			var record provider.Record
			if err := decodeRPCArgs(raw, &accountID, &zoneID, &zoneName, &record); err != nil {
				return nil, err
			}
			return rpcResult(app.CreateRecord(accountID, zoneID, zoneName, record))
		},
		"UpdateRecord": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID, zoneID, zoneName string
			var record provider.Record
			if err := decodeRPCArgs(raw, &accountID, &zoneID, &zoneName, &record); err != nil {
				return nil, err
			}
			return rpcResult(app.UpdateRecord(accountID, zoneID, zoneName, record))
		},
		"DeleteRecord": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID, zoneID, zoneName, recordID string
			if err := decodeRPCArgs(raw, &accountID, &zoneID, &zoneName, &recordID); err != nil {
				return nil, err
			}
			return rpcDone(app.DeleteRecord(accountID, zoneID, zoneName, recordID))
		},
		"BatchUpdateRecords": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID, zoneID, zoneName string
			var records []provider.Record
			if err := decodeRPCArgs(raw, &accountID, &zoneID, &zoneName, &records); err != nil {
				return nil, err
			}
			return rpcResult(app.BatchUpdateRecords(accountID, zoneID, zoneName, records))
		},
		"BatchDeleteRecords": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID, zoneID, zoneName string
			var recordIDs []string
			if err := decodeRPCArgs(raw, &accountID, &zoneID, &zoneName, &recordIDs); err != nil {
				return nil, err
			}
			return rpcResult(app.BatchDeleteRecords(accountID, zoneID, zoneName, recordIDs))
		},
		"PreviewRecordMigration": func(app *App, raw []json.RawMessage) (any, error) {
			var req provider.MigrationRequest
			if err := decodeRPCArgs(raw, &req); err != nil {
				return nil, err
			}
			return rpcResult(app.PreviewRecordMigration(req))
		},
		"ExecuteRecordMigration": func(app *App, raw []json.RawMessage) (any, error) {
			var req provider.MigrationRequest
			if err := decodeRPCArgs(raw, &req); err != nil {
				return nil, err
			}
			return rpcResult(app.ExecuteRecordMigration(req))
		},
		"GetZoneLines": func(app *App, raw []json.RawMessage) (any, error) {
			var accountID, zoneID, zoneName string
			if err := decodeRPCArgs(raw, &accountID, &zoneID, &zoneName); err != nil {
				return nil, err
			}
			return rpcResult(app.GetZoneLines(accountID, zoneID, zoneName))
		},
		"GetProviderMetas": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			return app.GetProviderMetas(), nil
		},
		"GetAppVersion": func(app *App, raw []json.RawMessage) (any, error) {
			if err := decodeRPCArgs(raw); err != nil {
				return nil, err
			}
			return app.GetAppVersion(), nil
		},
		"ChangePin": func(app *App, raw []json.RawMessage) (any, error) {
			var oldPin, newPin string
			if err := decodeRPCArgs(raw, &oldPin, &newPin); err != nil {
				return nil, err
			}
			return rpcDone(app.ChangePin(oldPin, newPin))
		},
	}
}
