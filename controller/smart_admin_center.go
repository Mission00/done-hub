package controller

import (
	"context"
	"encoding/gob"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"done-hub/common"
	"done-hub/common/config"
	"done-hub/common/oidc"
	"done-hub/common/utils"
	"done-hub/model"

	gooidc "github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"golang.org/x/oauth2"
	"gorm.io/gorm"
)

const smartAdminCenterSession = "smart_admin_center_flow"

// 登录和主动绑定共用回调。动作及目标账号只取自发起时的签名会话。
type smartAdminCenterFlow struct {
	State, Nonce, Verifier string
	Issuer, ClientID       string
	ContactScopes          string
	BindUserID             int
	ExpiresAt              int64
}

func init() {
	gob.Register(smartAdminCenterFlow{})
}

func SmartAdminCenterEndpoint(c *gin.Context) {
	startSmartAdminCenter(c, 0)
}

func SmartAdminCenterBind(c *gin.Context) {
	id := c.GetInt("id")
	if id <= 0 || sessions.Default(c).Get("id") != id {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "请先登录要绑定的账号"})
		return
	}
	startSmartAdminCenter(c, id)
}

func startSmartAdminCenter(c *gin.Context, bindUserID int) {
	if !config.SmartAdminCenterAuthEnabled {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "管理员未开启 Smart Admin Center 登录"})
		return
	}
	issuer := config.SmartAdminCenterIssuer
	client, err := oidc.SmartAdminCenterConfig(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "无法获取 Smart Admin Center 配置，请检查签发者地址及网络"})
		return
	}

	flow := smartAdminCenterFlow{
		State:      oauth2.GenerateVerifier(),
		Nonce:      oauth2.GenerateVerifier(),
		Verifier:   oauth2.GenerateVerifier(),
		Issuer:     issuer,
		ClientID:   client.OAuth2Config.ClientID,
		BindUserID: bindUserID,
		ExpiresAt:  time.Now().Add(10 * time.Minute).Unix(),
	}
	// 绑定已有用户和关闭注册时只申请基础资料，避免索取不需要的联系方式。
	if bindUserID == 0 && config.RegisterEnabled && config.SmartAdminCenterContactScopes != "none" {
		flow.ContactScopes = config.SmartAdminCenterContactScopes
		client.OAuth2Config.Scopes = append(client.OAuth2Config.Scopes, strings.Fields(flow.ContactScopes)...)
	}
	session := sessions.Default(c)
	session.Set(smartAdminCenterSession, flow)
	if err := session.Save(); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "无法保存授权会话，请重试"})
		return
	}
	loginURL := client.OAuth2Config.AuthCodeURL(flow.State, gooidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier))
	c.JSON(http.StatusOK, gin.H{"success": true, "data": loginURL, "message": ""})
}

func SmartAdminCenterAuth(c *gin.Context) {
	if !config.SmartAdminCenterAuthEnabled {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "管理员未开启 Smart Admin Center 登录"})
		return
	}
	session := sessions.Default(c)
	flow, ok := session.Get(smartAdminCenterSession).(smartAdminCenterFlow)
	if !ok || flow.State == "" || flow.State != c.Query("state") {
		c.JSON(http.StatusForbidden, gin.H{"success": false, "message": "授权状态无效，请重新发起授权"})
		return
	}
	session.Delete(smartAdminCenterSession)
	if session.Save() != nil || flow.ExpiresAt <= time.Now().Unix() ||
		flow.Issuer != config.SmartAdminCenterIssuer || flow.ClientID != config.SmartAdminCenterClientId ||
		(flow.BindUserID != 0 && session.Get("id") != flow.BindUserID) {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "授权会话已失效，请重新发起授权"})
		return
	}
	code := c.Query("code")
	if code == "" || c.Query("error") != "" {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "未获得 Smart Admin Center 授权"})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 15*time.Second)
	defer cancel()
	idToken, err := flow.exchange(ctx, code)
	if err != nil {
		common.APIRespondWithError(c, http.StatusOK, err)
		return
	}

	if flow.BindUserID != 0 {
		if err := model.BindSmartAdminCenter(flow.BindUserID, idToken.Issuer, idToken.Subject); err != nil {
			common.APIRespondWithError(c, http.StatusOK, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"success": true, "message": "bind"})
		return
	}

	user, err := model.GetUserBySmartAdminCenter(idToken.Issuer, idToken.Subject)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		user, err = registerSmartAdminCenterUser(c, idToken, flow.ContactScopes)
	} else if err != nil {
		err = errors.New("无法查询 Smart Admin Center 绑定账号")
	}
	if err != nil {
		common.APIRespondWithError(c, http.StatusOK, err)
		return
	}
	if user.DeletedAt.Valid || user.Status != config.UserStatusEnabled {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "用户已被封禁或不存在"})
		return
	}
	setupLogin(user, c)
}

func (flow smartAdminCenterFlow) exchange(ctx context.Context, code string) (*gooidc.IDToken, error) {
	client, err := oidc.SmartAdminCenterConfig(ctx)
	if err != nil {
		return nil, errors.New("无法获取 Smart Admin Center 配置")
	}
	token, err := client.OAuth2Config.Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return nil, errors.New("Smart Admin Center 授权码兑换失败，请重新登录")
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := client.Verifier.Verify(ctx, raw)
	if err != nil || id.Nonce != flow.Nonce || id.Issuer != flow.Issuer || strings.TrimSpace(id.Subject) == "" || len(id.Subject) > 255 {
		return nil, errors.New("Smart Admin Center 身份令牌校验失败")
	}
	return id, nil
}

type smartAdminProfile struct {
	Username string `json:"preferred_username"`
	Name     string `json:"name"`
	Phone    string `json:"phone_number"`
	Email    string `json:"email"`
}

// 只用本次申请过的字段。联系方式用于新建账号，不作为登录已有账号的凭证。
func (p smartAdminProfile) registrationContact(scopes string) (phone, email *string, err error) {
	requested := strings.Fields(scopes)
	if slices.Contains(requested, "phone") {
		if number, err := common.NormalizePhone(p.Phone); err == nil && number != nil {
			return number, nil, nil
		}
	}
	if slices.Contains(requested, "email") {
		address := strings.ToLower(strings.TrimSpace(p.Email))
		if len(address) <= 50 && common.IsValidEmailStrict(address) {
			if !isEmailDomainAllowed(address) {
				return nil, nil, errors.New("注册邮箱的域名不在本站白名单中，请在 Smart Admin Center 更换邮箱")
			}
			return nil, &address, nil
		}
	}
	return nil, nil, errors.New("自动注册需要有效的手机号或邮箱，请在 Smart Admin Center 补全已授权的联系方式后重试")
}

func registerSmartAdminCenterUser(c *gin.Context, id *gooidc.IDToken, scopes string) (*model.User, error) {
	if !config.RegisterEnabled {
		return nil, errors.New("管理员关闭了新用户注册，已有账号请登录后在个人设置中绑定")
	}
	if config.SmartAdminCenterContactScopes == "none" {
		return nil, errors.New("本站已关闭 Smart Admin Center 自动注册，请登录已有账号后在个人设置中绑定")
	}
	if scopes == "" || scopes != config.SmartAdminCenterContactScopes {
		return nil, errors.New("当前未授权联系方式，请重新登录或使用已有账号绑定 Smart Admin Center")
	}
	var profile smartAdminProfile
	if err := id.Claims(&profile); err != nil {
		return nil, errors.New("无法读取 Smart Admin Center 用户资料")
	}
	phone, email, err := profile.registrationContact(scopes)
	if err != nil {
		return nil, err
	}
	// 登录名不是身份凭据。重名时创建独立账号，不关联同名的本地用户。
	username := strings.TrimSpace(profile.Username)
	usernamePhone, _ := common.NormalizePhone(username)
	if username == "" || usernamePhone != nil || strings.Contains(username, "@") || utf8.RuneCountInString(username) > 12 || model.IsUsernameAlreadyTaken(username) {
		username = "sac_" + utils.GetRandomString(8)
	}
	displayName := strings.TrimSpace(profile.Name)
	if displayName == "" || utf8.RuneCountInString(displayName) > 20 {
		displayName = username
	}
	inviterID, _ := model.GetUserIdByAffCode(c.Query("aff"))
	user := &model.User{
		Username:               username,
		DisplayName:            displayName,
		Phone:                  phone,
		RegistrationEmail:      email,
		SmartAdminCenterIssuer: id.Issuer,
		SmartAdminCenterId:     &id.Subject,
		Role:                   config.RoleCommonUser,
		Status:                 config.UserStatusEnabled,
		InviterId:              inviterID,
	}
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		if err := model.CheckRegistrationContact(tx, phone, email); err != nil {
			return err
		}
		inviteCode, err := validateAndUseInviteCodeForOAuth(c, tx)
		if err != nil {
			return err
		}
		user.UsedInviteCode = inviteCode
		if err := user.InsertWithTx(tx, inviterID); err != nil {
			return errors.New("注册 Smart Admin Center 用户失败，请重新登录")
		}
		return nil
	})
	return user, err
}
