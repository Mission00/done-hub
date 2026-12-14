package controller

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"done-hub/common"
	"done-hub/common/config"
	"done-hub/model"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

const smartCallback = "https://hub.example/oauth/smart-admin-center"

// 模拟中心的发现文档、表单换码和公钥服务。测试授权码携带 sub、nonce 和 PKCE challenge。
func testSmartAdminCenter(t *testing.T) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer := "http://" + r.Host
		w.Header().Set("Content-Type", "application/json")
		out := json.NewEncoder(w)
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			out.Encode(gin.H{
				"issuer": issuer, "authorization_endpoint": issuer + "/authorize",
				"token_endpoint": issuer + "/token", "jwks_uri": issuer + "/jwks",
			})
		case "/jwks":
			out.Encode(gin.H{"keys": []gin.H{{
				"kty": "RSA", "alg": "RS256", "kid": "test", "e": "AQAB",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			}}})
		case "/token":
			form := r.PostFormValue
			code := strings.Split(form("code"), ".")
			challenge := sha256.Sum256([]byte(form("code_verifier")))
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" ||
				form("client_id") != "hub" || form("client_secret") != "secret" || form("redirect_uri") != smartCallback ||
				form("grant_type") != "authorization_code" || len(form("code_verifier")) < 43 ||
				len(code) != 3 || code[2] != base64.RawURLEncoding.EncodeToString(challenge[:]) {
				t.Error("unexpected token request or PKCE verifier")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			claims := jwt.MapClaims{
				"iss": issuer, "sub": code[0], "aud": "hub", "nonce": code[1],
				"exp": time.Now().Add(time.Minute).Unix(), "preferred_username": "alice", "name": "Alice",
			}
			switch code[0] {
			case "9007199254740993", "duplicate-phone":
				claims["phone_number"], claims["email"] = "+8613800000001", "other@example.com"
			case "email-only", "duplicate-email":
				claims["email"] = "Mail@Example.com"
			case "known-email":
				claims["email"] = "local@example.com"
			}
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
			token.Header["kid"] = "test"
			raw, err := token.SignedString(key)
			if err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			out.Encode(gin.H{"access_token": "access", "token_type": "Bearer", "id_token": raw})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func setupUserDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	oldDB := model.DB
	model.DB = db
	t.Cleanup(func() {
		model.DB = oldDB
		sqlDB.Close()
	})
	if err := db.AutoMigrate(&model.User{}, &model.WebAuthnCredential{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSmartAdminCenter(t *testing.T) {
	db := setupUserDB(t)
	address, issuer := config.ServerAddress, config.SmartAdminCenterIssuer
	clientID, secret := config.SmartAdminCenterClientId, config.SmartAdminCenterClientSecret
	enabled, register, invite := config.SmartAdminCenterAuthEnabled, config.RegisterEnabled, config.InviteCodeRegisterEnabled
	contactScopes := config.SmartAdminCenterContactScopes
	restrictDomains, allowedDomains := config.EmailDomainRestrictionEnabled, config.EmailDomainWhitelist
	t.Cleanup(func() {
		config.EmailDomainRestrictionEnabled, config.EmailDomainWhitelist = restrictDomains, allowedDomains
		config.SmartAdminCenterContactScopes = contactScopes
		config.ServerAddress, config.SmartAdminCenterIssuer = address, issuer
		config.SmartAdminCenterClientId, config.SmartAdminCenterClientSecret = clientID, secret
		config.SmartAdminCenterAuthEnabled, config.RegisterEnabled, config.InviteCodeRegisterEnabled = enabled, register, invite
	})
	config.ServerAddress, config.SmartAdminCenterIssuer = "https://hub.example/", testSmartAdminCenter(t)
	config.SmartAdminCenterClientId, config.SmartAdminCenterClientSecret = "hub", "secret"
	config.SmartAdminCenterAuthEnabled, config.RegisterEnabled = true, true
	config.SmartAdminCenterContactScopes = "phone email"

	const subject = "9007199254740993"
	local := model.User{Username: "alice", Password: "test-hash", OidcId: subject, Role: config.RoleAdminUser, Email: "Local@example.com"}
	if err := db.Create(&local).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(sessions.Sessions("session", cookie.NewStore([]byte("test-session-key"))))
	router.GET("/start", SmartAdminCenterEndpoint)
	router.GET("/callback", SmartAdminCenterAuth)
	router.POST("/local", func(c *gin.Context) { setupLogin(&local, c) })
	router.Use(func(c *gin.Context) {
		c.Set("id", sessions.Default(c).Get("id"))
	})
	router.POST("/bind", SmartAdminCenterBind)
	router.POST("/unbind", Unbind)
	router.GET("/verify", EmailBind)

	var session *http.Cookie
	type response struct {
		Success bool
		Message string
		Data    json.RawMessage
	}
	request := func(method, path string, wantOK bool) response {
		t.Helper()
		var body string
		if path == "/unbind" {
			body = `{"type":"smart-admin-center"}`
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if session != nil {
			req.AddCookie(session)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		for _, c := range w.Result().Cookies() {
			session = c
		}
		var res response
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || res.Success != wantOK {
			t.Fatalf("%s: unexpected response: %s", req.URL.Path, w.Body)
		}
		return res
	}
	start := func(method, path, sub string) url.Values {
		t.Helper()
		var target string
		if err := json.Unmarshal(request(method, path, true).Data, &target); err != nil {
			t.Fatal(err)
		}
		u, err := url.Parse(target)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		wantScopes := "openid profile"
		if path == "/start" && config.RegisterEnabled && config.SmartAdminCenterContactScopes != "none" {
			wantScopes += " " + config.SmartAdminCenterContactScopes
		}
		if u.Path != "/authorize" || q.Get("response_type") != "code" || q.Get("scope") != wantScopes ||
			q.Get("client_id") != "hub" || q.Get("redirect_uri") != smartCallback || q.Has("client_secret") ||
			q.Get("state") == "" || q.Get("nonce") == "" || q.Get("code_challenge_method") != "S256" {
			t.Fatalf("unexpected authorization URL: %s", target)
		}
		code := sub + "." + q.Get("nonce") + "." + q.Get("code_challenge")
		return url.Values{"state": {q.Get("state")}, "code": {code}}
	}
	callback := func(q url.Values, wantOK bool) response {
		t.Helper()
		return request("GET", "/callback?"+q.Encode(), wantOK)
	}
	login := func(sub string, wantOK bool) int {
		t.Helper()
		session = nil
		res := callback(start("GET", "/start", sub), wantOK)
		var user model.User
		if wantOK {
			if err := json.Unmarshal(res.Data, &user); err != nil || user.Id == 0 {
				t.Fatalf("invalid login data: %s", res.Data)
			}
		}
		return user.Id
	}

	config.InviteCodeRegisterEnabled = false
	request("POST", "/bind", false)
	q := start("GET", "/start", subject)
	q.Set("state", "wrong")
	callback(q, false)
	q = start("GET", "/start", subject)
	q.Set("code", strings.Replace(q.Get("code"), ".", ".wrong", 1))
	callback(q, false)
	config.InviteCodeRegisterEnabled = true
	q = start("GET", "/start", subject)
	if !strings.HasPrefix(callback(q, false).Message, "NEED_INVITE_CODE:") {
		t.Fatal("first login must respect invitation policy")
	}
	config.InviteCodeRegisterEnabled = false
	callback(q, false) // 失败也必须消费本次授权会话。

	id := login(subject, true)
	var user model.User
	if err := db.First(&user, id).Error; err != nil || id == local.Id || user.Role != config.RoleCommonUser ||
		user.Phone == nil || *user.Phone != "13800000001" || user.RegistrationEmail != nil ||
		user.SmartAdminCenterId == nil || *user.SmartAdminCenterId != subject || user.SmartAdminCenterIssuer != config.SmartAdminCenterIssuer {
		t.Fatalf("new identity must be independent of an existing OIDC ID and username, got id=%d err=%v", id, err)
	}
	login("duplicate-phone", false)
	login("known-email", false)
	login("no-contact", false)
	config.SmartAdminCenterContactScopes = "phone"
	login("email-only", false)
	config.SmartAdminCenterContactScopes = "email"
	config.EmailDomainRestrictionEnabled = true
	config.EmailDomainWhitelist = []string{"company.example"}
	login("email-only", false)
	config.EmailDomainWhitelist = []string{"example.com"}
	emailID := login("email-only", true)
	verifyUser := func(verified bool) {
		t.Helper()
		u, err := model.GetSelfById(emailID)
		if err != nil {
			t.Fatal(err)
		}
		if verified {
			if u.Email != "mail@example.com" || u.RegistrationEmail != nil {
				t.Fatal("verification should promote the pending email")
			}
		} else if u.Email != "" || u.Phone != nil || u.RegistrationEmail == nil || *u.RegistrationEmail != "mail@example.com" {
			t.Fatal("unverified email must remain separate from the password reset address")
		}
	}
	verifyUser(false)
	login("duplicate-email", false)
	if login("email-only", true) != emailID {
		t.Fatal("email registration did not retain its identity")
	}
	common.RegisterVerificationCodeWithKey("mail@example.com", "123456", common.EmailVerificationPurpose)
	request("GET", "/verify?email=mail@example.com&code=123456", true)
	verifyUser(true)
	login("duplicate-email", false)
	config.SmartAdminCenterContactScopes = "none"
	login("new", false)
	if login(subject, true) != id {
		t.Fatal("existing bindings must not require contact claims")
	}
	config.SmartAdminCenterContactScopes = "phone email"
	config.RegisterEnabled = false
	if login(subject, true) != id {
		t.Fatal("repeat login changed account")
	}
	request("POST", "/unbind", false) // 新账号尚无其他登录方式。
	if login(subject, true) != id {
		t.Fatal("only login method must remain bound")
	}
	login("42", false)
	request("POST", "/local", true)
	callback(start("POST", "/bind", subject), false)
	if callback(start("POST", "/bind", "42"), true).Message != "bind" || login("42", true) != local.Id {
		t.Fatal("explicit binding should allow login with registration disabled")
	}
	callback(start("POST", "/bind", "43"), false) // 不得直接覆盖原有绑定。
	request("POST", "/unbind", true)
	login("42", false)
	unbound, err := model.GetUserById(local.Id, false)
	if err != nil || unbound.SmartAdminCenterId != nil || unbound.SmartAdminCenterIssuer != "" || unbound.OidcId != subject {
		t.Fatal("unbind must remove only the Smart Admin Center identity")
	}
	if err := db.Model(&user).Update("status", config.UserStatusDisabled).Error; err != nil {
		t.Fatal(err)
	}
	login(subject, false)
	config.SmartAdminCenterAuthEnabled = false
	request("GET", "/start", false)
}

func TestUserPhoneSettings(t *testing.T) {
	db := setupUserDB(t)
	router := gin.New()
	var userID int
	router.Use(func(c *gin.Context) {
		c.Set("role", config.RoleRootUser)
		c.Set("id", userID)
	})
	router.POST("/create", CreateUser)
	router.POST("/edit", UpdateUser)
	router.POST("/self", UpdateSelf)
	save := func(path string, fields gin.H, wantOK bool) {
		t.Helper()
		data, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", path, strings.NewReader(string(data)))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var result struct{ Success bool }
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Success != wantOK {
			t.Fatalf("%s: unexpected response: %s", path, w.Body)
		}
	}
	save("/create", gin.H{"username": "anna", "password": "test-pass", "phone": "+8613800000002"}, true)
	save("/create", gin.H{"username": "bob", "password": "test-pass", "phone": "13800000002"}, false)
	save("/create", gin.H{"username": "bob", "password": "test-pass", "phone": "13800000003"}, true)
	var user model.User
	if err := db.First(&user, "username = ?", "anna").Error; err != nil {
		t.Fatal(err)
	}
	userID = user.Id
	check := func(phone string) {
		t.Helper()
		saved, err := model.GetSelfById(userID)
		if err != nil || (phone == "" && saved.Phone != nil) || (phone != "" && (saved.Phone == nil || *saved.Phone != phone)) {
			t.Fatalf("incorrect phone, expected %q, err=%v", phone, err)
		}
	}
	check("13800000002")
	save("/self", gin.H{"username": "anna", "phone": "123"}, false)
	save("/self", gin.H{"username": "anna", "phone": "13800000003"}, false)
	check("13800000002")
	save("/self", gin.H{"username": "anna", "phone": "13800000004", "registration_email": "fake@example.com"}, true)
	save("/self", gin.H{"username": "anna", "display_name": "Anna"}, true)
	if err := user.Update(false); err != nil {
		t.Fatal(err)
	}
	check("13800000004")
	found, err := model.GetUsersList(&model.GenericParams{Keyword: "13800000004"})
	if err != nil || found.TotalCount != 1 || (*found.Data)[0].RegistrationEmail != nil {
		t.Fatal("phone lookup failed or self update wrote an unverified registration email")
	}
	save("/self", gin.H{"username": "anna", "phone": ""}, true)
	check("")
	save("/edit", gin.H{"id": userID, "username": "anna", "phone": "13800000005"}, true)
	check("13800000005")
	save("/edit", gin.H{"id": userID, "username": "anna", "phone": ""}, true)
	check("")
}
