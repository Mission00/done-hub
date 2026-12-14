package oidc

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"done-hub/common/config"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

const SmartAdminCenterCallback = "/oauth/smart-admin-center"

func ValidContactScopes(value string) bool {
	return value == "phone email" || value == "phone" || value == "email" || value == "none"
}

func ValidateSmartAdminCenterConfig() error {
	if !ValidContactScopes(config.SmartAdminCenterContactScopes) {
		return errors.New("Smart Admin Center 联系方式授权范围无效")
	}
	if strings.TrimSpace(config.SmartAdminCenterClientId) == "" || strings.TrimSpace(config.SmartAdminCenterClientSecret) == "" {
		return errors.New("请先填写 Smart Admin Center 的客户端 ID 和密钥")
	}
	if len(config.SmartAdminCenterIssuer) > 512 {
		return errors.New("Smart Admin Center 签发者地址过长")
	}
	for _, address := range []string{config.SmartAdminCenterIssuer, config.ServerAddress} {
		u, err := url.Parse(address)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") ||
			u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return errors.New("请检查 Smart Admin Center 签发者地址和本站服务器地址")
		}
	}
	return nil
}

// 只缓存发现文档和公钥，独立于通用 OIDC 渠道。客户端凭据和回调地址每次读取当前配置。
var smartAdminProvider struct {
	sync.Mutex
	issuer   string
	provider *oidc.Provider
	expires  time.Time
}

func getSmartAdminProvider(ctx context.Context, issuer string) (*oidc.Provider, error) {
	smartAdminProvider.Lock()
	if smartAdminProvider.issuer == issuer && time.Now().Before(smartAdminProvider.expires) {
		provider := smartAdminProvider.provider
		smartAdminProvider.Unlock()
		return provider, nil
	}
	smartAdminProvider.Unlock()

	ctx = oidc.ClientContext(ctx, &http.Client{Timeout: 10 * time.Second})
	provider, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, err
	}
	if provider.Endpoint().AuthURL == "" || provider.Endpoint().TokenURL == "" {
		return nil, errors.New("Smart Admin Center 发现文档缺少授权或令牌地址")
	}
	smartAdminProvider.Lock()
	defer smartAdminProvider.Unlock()
	smartAdminProvider.issuer = issuer
	smartAdminProvider.provider = provider
	smartAdminProvider.expires = time.Now().Add(15 * time.Minute)
	return provider, nil
}

func SmartAdminCenterConfig(ctx context.Context) (*OIDCConfig, error) {
	if err := ValidateSmartAdminCenterConfig(); err != nil {
		return nil, err
	}
	client := &oauth2.Config{
		ClientID:     config.SmartAdminCenterClientId,
		ClientSecret: config.SmartAdminCenterClientSecret,
		RedirectURL:  strings.TrimRight(config.ServerAddress, "/") + SmartAdminCenterCallback,
		Scopes:       []string{oidc.ScopeOpenID, "profile"},
	}
	provider, err := getSmartAdminProvider(ctx, config.SmartAdminCenterIssuer)
	if err != nil {
		return nil, err
	}
	client.Endpoint = provider.Endpoint()
	// 中心只接受表单中的 client_id 和 client_secret。
	client.Endpoint.AuthStyle = oauth2.AuthStyleInParams
	return &OIDCConfig{
		Provider:     provider,
		OAuth2Config: client,
		Verifier:     provider.Verifier(&oidc.Config{ClientID: client.ClientID, SupportedSigningAlgs: []string{oidc.RS256}}),
	}, nil
}
