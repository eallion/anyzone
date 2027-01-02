package desktopui

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"anyzone/internal/core/config"
	"anyzone/internal/provider"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// OpenAccountDialog 打开新增（accountID 为空）或编辑账号对话框。
func (m *Model) OpenAccountDialog(accountID string) {
	m.touch()
	m.accountDialog.Set(&accountDialogState{AccountID: accountID})
}

type accountFormState struct {
	name     string
	provider string
	proxy    string
	cred     config.Credentials
	dpMode   string
	err      error
}

func credSignalsFromDetail(kind string, c config.Credentials) (dpMode, token, ak, sk, region, btAccountID, dpID, dpToken, dpAk, dpSk, pbKey, pbSecret, srvURL, srvKey string) {
	switch kind {
	case "token":
		token = c.ApiToken
		if token == "" {
			token = c.Token
		}
	case "aksk":
		ak = c.AccessKeyId
		if ak == "" {
			ak = c.ApiKey
		}
		sk = c.AccessKeySecret
		if sk == "" {
			sk = c.ApiSecret
		}
		region = c.Region
	case "dnspod":
		if c.AccessKeyId != "" || c.ApiKey != "" {
			dpMode = "secret"
			dpAk = c.AccessKeyId
			if dpAk == "" {
				dpAk = c.ApiKey
			}
			dpSk = c.AccessKeySecret
			if dpSk == "" {
				dpSk = c.ApiSecret
			}
		} else {
			dpMode = "token"
			dpID = c.TokenId
			dpToken = c.Token
		}
	case "baota":
		btAccountID = c.AccountID
		ak = c.AccessKeyId
		sk = c.AccessKeySecret
	case "porkbun":
		pbKey = c.ApiKey
		if pbKey == "" {
			pbKey = c.AccessKeyId
		}
		pbSecret = c.SecretApiKey
		if pbSecret == "" {
			pbSecret = c.ApiSecret
		}
	default:
		srvURL = c.ServerUrl
		srvKey = c.ApiToken
		if srvKey == "" {
			srvKey = c.ApiKey
		}
	}
	if dpMode == "" {
		dpMode = "token"
	}
	return
}

func collectAccountCreds(meta provider.ProviderMeta, token, ak, sk, region, btAccountID, dpMode, dpID, dpToken, dpAk, dpSk, pbKey, pbSecret, srvURL, srvKey string) (string, error) {
	kind := meta.CredKind
	if kind == "token" {
		token = strings.TrimSpace(token)
		if token == "" {
			return "", errors.New("请输入 API Token")
		}
		raw, _ := json.Marshal(map[string]string{"api_token": token})
		return string(raw), nil
	}
	if kind == "aksk" {
		ak, sk, region = strings.TrimSpace(ak), strings.TrimSpace(sk), strings.TrimSpace(region)
		if ak == "" || sk == "" {
			return "", errors.New("请输入 Key 与 Secret")
		}
		obj := map[string]string{"access_key_id": ak, "access_key_secret": sk}
		if region != "" {
			obj["region"] = region
		}
		raw, _ := json.Marshal(obj)
		return string(raw), nil
	}
	if kind == "dnspod" {
		if dpMode == "secret" {
			dpAk, dpSk = strings.TrimSpace(dpAk), strings.TrimSpace(dpSk)
			if dpAk == "" || dpSk == "" {
				return "", errors.New("请输入 SecretId 和 SecretKey")
			}
			raw, _ := json.Marshal(map[string]string{"access_key_id": dpAk, "access_key_secret": dpSk})
			return string(raw), nil
		}
		dpID, dpToken = strings.TrimSpace(dpID), strings.TrimSpace(dpToken)
		if dpID == "" || dpToken == "" {
			return "", errors.New("请输入 DNSPod Token ID 和 Token")
		}
		raw, _ := json.Marshal(map[string]string{"token_id": dpID, "token": dpToken})
		return string(raw), nil
	}
	if kind == "baota" {
		btAccountID, ak, sk = strings.TrimSpace(btAccountID), strings.TrimSpace(ak), strings.TrimSpace(sk)
		if btAccountID == "" || ak == "" || sk == "" {
			return "", errors.New("请输入 Account ID、Access Key 和 Secret Key")
		}
		raw, _ := json.Marshal(map[string]string{
			"account_id":        btAccountID,
			"access_key_id":     ak,
			"access_key_secret": sk,
		})
		return string(raw), nil
	}
	if kind == "porkbun" {
		pbKey, pbSecret = strings.TrimSpace(pbKey), strings.TrimSpace(pbSecret)
		if pbKey == "" || pbSecret == "" {
			return "", errors.New("请输入 Porkbun API Key 和 Secret API Key")
		}
		raw, _ := json.Marshal(map[string]string{"api_key": pbKey, "secret_api_key": pbSecret})
		return string(raw), nil
	}
	srvURL, srvKey = strings.TrimSpace(srvURL), strings.TrimSpace(srvKey)
	if srvURL == "" || srvKey == "" {
		return "", errors.New("请输入服务器地址和 API Key")
	}
	raw, _ := json.Marshal(map[string]string{"server_url": srvURL, "api_token": srvKey})
	return string(raw), nil
}

func (m *Model) accountDialogView(st *accountDialogState, panel ui.Element) {
	editing := st.AccountID != ""
	metaByKey := metaMap(m.metas.Peek())
	metas := m.metas.Peek()
	defaultProvider := "cloudflare"
	if _, ok := metaByKey[defaultProvider]; !ok && len(metas) > 0 {
		defaultProvider = metas[0].Key
	}
	initState := accountFormState{provider: defaultProvider, dpMode: "token"}
	if editing {
		detail, err := m.app.GetAccountDetail(st.AccountID)
		if err != nil {
			initState.err = err
		} else {
			initState.name = fmt.Sprint(detail["name"])
			initState.provider = fmt.Sprint(detail["provider"])
			initState.proxy = fmt.Sprint(detail["custom_proxy"])
			var creds config.Credentials
			switch v := detail["credentials"].(type) {
			case config.Credentials:
				creds = v
			case *config.Credentials:
				if v != nil {
					creds = *v
				}
			default:
				if raw, mErr := json.Marshal(v); mErr == nil {
					_ = json.Unmarshal(raw, &creds)
				}
			}
			initState.cred = creds
		}
	}
	initMode := "token"
	if meta, ok := metaByKey[initState.provider]; ok {
		initMode, _, _, _, _, _, _, _, _, _, _, _, _, _ = credSignalsFromDetail(meta.CredKind, initState.cred)
	} else {
		initMode, _, _, _, _, _, _, _, _, _, _, _, _, _ = credSignalsFromDetail("token", initState.cred)
	}
	_, initToken, initAk, initSk, initRegion, initBtID, initDPID, initDPToken, initDPAk, initDPSk, initPBKey, initPBSecret, initSrvURL, initSrvKey := credSignalsFromDetail(func() string {
		if meta, ok := metaByKey[initState.provider]; ok {
			return meta.CredKind
		}
		return "token"
	}(), initState.cred)

	name := ui.NewSignal(initState.name)
	providerKey := ui.NewSignal(initState.provider)
	proxy := ui.NewSignal(initState.proxy)
	token := ui.NewSignal(initToken)
	ak := ui.NewSignal(initAk)
	sk := ui.NewSignal(initSk)
	region := ui.NewSignal(initRegion)
	btAccountID := ui.NewSignal(initBtID)
	dpMode := ui.NewSignal(initMode)
	dpID := ui.NewSignal(initDPID)
	dpToken := ui.NewSignal(initDPToken)
	dpAk := ui.NewSignal(initDPAk)
	dpSk := ui.NewSignal(initDPSk)
	pbKey := ui.NewSignal(initPBKey)
	pbSecret := ui.NewSignal(initPBSecret)
	srvURL := ui.NewSignal(initSrvURL)
	srvKey := ui.NewSignal(initSrvKey)
	initialErr := ""
	if initState.err != nil {
		initialErr = initState.err.Error()
	}
	errMsg := ui.NewSignal(initialErr)
	saving := ui.NewSignal(false)
	testing := ui.NewSignal(false)

	resetCred := func() {
		token.Set("")
		ak.Set("")
		sk.Set("")
		region.Set("")
		btAccountID.Set("")
		dpMode.Set("token")
		dpID.Set("")
		dpToken.Set("")
		dpAk.Set("")
		dpSk.Set("")
		pbKey.Set("")
		pbSecret.Set("")
		srvURL.Set("")
		srvKey.Set("")
	}
	ui.Watch(providerKey.Get, func(v, prev string) {
		if prev != "" && prev != v {
			resetCred()
			errMsg.Set("")
		}
	})

	closeDialog := func() {
		if saving.Peek() || testing.Peek() {
			return
		}
		m.accountDialog.Set(nil)
	}

	runTest := func() {
		if saving.Peek() || testing.Peek() {
			return
		}
		meta, ok := metaByKey[providerKey.Peek()]
		if !ok {
			errMsg.Set("暂不支持该 DNS 厂商")
			return
		}
		credsJSON, err := collectAccountCreds(meta, token.Peek(), ak.Peek(), sk.Peek(), region.Peek(), btAccountID.Peek(), dpMode.Peek(), dpID.Peek(), dpToken.Peek(), dpAk.Peek(), dpSk.Peek(), pbKey.Peek(), pbSecret.Peek(), srvURL.Peek(), srvKey.Peek())
		if err != nil {
			errMsg.Set(err.Error())
			return
		}
		errMsg.Set("")
		testing.Set(true)
		finish := func(err error) {
			testing.Set(false)
			if err != nil {
				m.notify("连通性测试失败", "error", err.Error())
				return
			}
			m.notify("连接测试成功，凭据有效", "success", "")
		}
		if m.ctx == nil {
			finish(m.app.TestAccountConnection(meta.Key, credsJSON))
			return
		}
		ctx := m.ctx
		go func() {
			err := m.app.TestAccountConnection(meta.Key, credsJSON)
			ctx.Post(func() { finish(err) })
		}()
	}

	runSave := func() {
		if saving.Peek() || testing.Peek() {
			return
		}
		nameVal := strings.TrimSpace(name.Peek())
		if nameVal == "" {
			errMsg.Set("请输入账号备注名称")
			return
		}
		meta, ok := metaByKey[providerKey.Peek()]
		if !ok {
			errMsg.Set("暂不支持该 DNS 厂商")
			return
		}
		credsJSON, err := collectAccountCreds(meta, token.Peek(), ak.Peek(), sk.Peek(), region.Peek(), btAccountID.Peek(), dpMode.Peek(), dpID.Peek(), dpToken.Peek(), dpAk.Peek(), dpSk.Peek(), pbKey.Peek(), pbSecret.Peek(), srvURL.Peek(), srvKey.Peek())
		if err != nil {
			errMsg.Set(err.Error())
			return
		}
		errMsg.Set("")
		saving.Set(true)
		finish := func(err error) {
			saving.Set(false)
			if err != nil {
				errMsg.Set(err.Error())
				return
			}
			m.notify(map[bool]string{true: "账号配置已更新", false: "账号已添加并加密保存"}[editing], "success", "")
			m.settings.Set(m.app.GetSettings())
			if err := m.reloadAccounts(); err != nil {
				m.notify("刷新账号列表失败", "error", err.Error())
			}
			m.accountDialog.Set(nil)
		}
		if m.ctx == nil {
			if editing {
				finish(m.app.UpdateAccount(st.AccountID, nameVal, meta.Key, credsJSON, strings.TrimSpace(proxy.Peek())))
			} else {
				_, err := m.app.AddAccount(nameVal, meta.Key, credsJSON, strings.TrimSpace(proxy.Peek()))
				finish(err)
			}
			return
		}
		ctx := m.ctx
		go func() {
			var err error
			if editing {
				err = m.app.UpdateAccount(st.AccountID, nameVal, meta.Key, credsJSON, strings.TrimSpace(proxy.Peek()))
			} else {
				_, err = m.app.AddAccount(nameVal, meta.Key, credsJSON, strings.TrimSpace(proxy.Peek()))
			}
			ctx.Post(func() { finish(err) })
		}()
	}

	title := "添加云厂商账号"
	desc := "选择 DNS 云平台并填写访问凭据，凭据将使用 PIN 派生密钥加密保存。"
	if editing {
		title = fmt.Sprintf("修改账号配置 - %s", initState.name)
		desc = "更新账号名称、凭据或专属代理配置。"
	}
	providerKeys := make([]string, 0, len(metas))
	for _, meta := range metas {
		providerKeys = append(providerKeys, meta.Key)
	}

	panel.Label(title).Style(dialogPanelStyle, s.Width(560), s.Gap(12))
	ui.Text(title).Style(dialogTitleStyle)
	ui.Text(desc).Style(smallText)
	ui.Show(func() bool { return errMsg.Get() != "" }, func() {
		ui.Column().Style(errorBannerStyle).Children(func() {
			ui.Text("无法保存").Style(s.FontWeight(s.Semibold))
			ui.Text(func() string { return errMsg.Get() })
		})
	})

	ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(430), s.MinHeight(0)).Children(func() {
		ui.Column().Style(colGap12, s.Width(s.Fill)).Children(func() {
			ui.Field("账号备注名称", func() {
				ui.TextInput(name).Placeholder("例如：个人 Cloudflare / 公司阿里云").Label("账号备注名称").AutoFocus().Style(inputStyle)
			})
			ui.Field("DNS 云平台", func() {
				actionSelect(providerKey, providerKeys, func(k string) string {
					return providerDisplayName(k, metaByKey)
				}).Label("DNS 云平台").Style(s.Width(s.Fill))
			})
			ui.DynamicOn(providerKey.Get, func(p string) {
				meta, ok := metaByKey[p]
				if !ok {
					return
				}
				if meta.Help != "" {
					ui.Text(meta.Help).Style(mutedText)
				}
				ui.Column().Style(colGap12, s.Width(s.Fill)).Children(func() {
					switch meta.CredKind {
					case "token":
						SensitiveField("API Token / Personal Access Token", token)
					case "aksk":
						akLabel := meta.AKLabel
						if akLabel == "" {
							akLabel = "API Key"
						}
						skLabel := meta.SKLabel
						if skLabel == "" {
							skLabel = "API Secret"
						}
						SensitiveField(akLabel, ak)
						SensitiveField(skLabel, sk)
						if meta.NeedsRegion {
							ui.Field("服务地域 Region（可选）", func() {
								ui.TextInput(region).Placeholder("例如 cn-south-1 / cn-north-4 / cn-hangzhou").Label("服务地域 Region（可选）").Style(inputStyle)
							})
						}
					case "dnspod":
						ui.RadioGroup(func() {
							ui.Radio(dpMode, "token", "DNSPod Token").Style(interactiveCursorStyle)
							ui.Radio(dpMode, "secret", "腾讯云 API 密钥").Style(interactiveCursorStyle)
						}).Label("认证方式").Style(s.Direction(s.Horizontal), s.Gap(16))
						ui.Show(func() bool { return dpMode.Get() == "token" }, func() {
							SensitiveField("DNSPod Token ID", dpID)
							SensitiveField("DNSPod Token 密钥", dpToken)
						}, func() {
							SensitiveField("SecretId", dpAk)
							SensitiveField("SecretKey", dpSk)
						})
					case "baota":
						ui.Field("Account ID", func() {
							ui.TextInput(btAccountID).Placeholder("acct_...").Label("Account ID").Style(inputStyle)
						})
						SensitiveField("Access Key", ak)
						SensitiveField("Secret Key", sk)
					case "porkbun":
						SensitiveField("Porkbun API Key", pbKey)
						SensitiveField("Porkbun Secret API Key", pbSecret)
					default:
						ui.Field("服务器 API 地址", func() {
							ui.TextInput(srvURL).Placeholder("例如 http://192.168.1.100:8081").Label("服务器 API 地址").Style(inputStyle)
						})
						SensitiveField("X-API-Key", srvKey)
					}
				})
			})
			ui.Field("专属代理（可选）", func() {
				ui.TextInput(proxy).Placeholder("留空则继承全局代理设置").Label("专属代理（可选）").Style(inputStyle)
			})
			ui.Row().Style(s.Width(s.Fill)).Children(func() {
				actionButton("测试连通性").Disabled(func() bool { return saving.Get() || testing.Get() }).OnClick(runTest)
			})
		})
	})

	ui.Row().Style(dialogActions).Children(func() {
		actionButton("取消").Disabled(func() bool { return saving.Get() || testing.Get() }).OnClick(closeDialog)
		saveLabel := "保存账号"
		if editing {
			saveLabel = "保存修改"
		}
		primaryButton(saveLabel).Disabled(func() bool { return saving.Get() || testing.Get() }).OnClick(runSave)
	})
}
