package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/controller"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type authEmailTransport func(*http.Request) (*http.Response, error)

func (f authEmailTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestPublicEmailDeliveryRequiresEnabledFlowAndTurnstile(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousDB, previousLogDB := model.DB, model.LOG_DB
	t.Cleanup(func() { model.DB, model.LOG_DB = previousDB, previousLogDB })
	setupRelayRouterTestDB(t)
	const newEmail, existingEmail = "new@example.org", "existing@example.org"
	require.NoError(t, model.DB.Create(&model.User{
		Username: "existing", Email: existingEmail, Status: common.UserStatusEnabled,
	}).Error)

	previousRegister, previousPasswordRegister := common.RegisterEnabled, common.PasswordRegisterEnabled
	previousEmail, previousLogin := common.EmailVerificationEnabled, common.PasswordLoginEnabled
	previousTurnstile, previousSecret := common.TurnstileCheckEnabled, common.TurnstileSecretKey
	previousOptions, previousTransport := common.OptionMap, http.DefaultTransport
	previousRedis, previousRDB := common.RedisEnabled, common.RDB
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		common.RegisterEnabled, common.PasswordRegisterEnabled = previousRegister, previousPasswordRegister
		common.EmailVerificationEnabled, common.PasswordLoginEnabled = previousEmail, previousLogin
		common.TurnstileCheckEnabled, common.TurnstileSecretKey = previousTurnstile, previousSecret
		common.OptionMap, http.DefaultTransport = previousOptions, previousTransport
		common.RedisEnabled, common.RDB = previousRedis, previousRDB
		_ = client.Close()
	})
	common.RedisEnabled, common.RDB = true, client
	common.OptionMap = map[string]string{"EmailProvider": "resend", "ResendApiKey": "test-key", "ResendFrom": "sender@example.org"}
	require.NoError(t, model.DB.AutoMigrate(&model.TransferConsent{}))
	const consentID = "0b6f0c0e-5d0f-4c56-9d35-0d6b6a3f7a11"
	require.NoError(t, model.RecordTransferConsent(&model.TransferConsent{
		ConsentId: consentID, Purpose: model.TransferConsentPurposeCloudflare, Granted: true,
		TextVersion: model.TransferConsentTextVersion, CreatedAt: common.GetTimestamp(),
	}))
	engine := gin.New()
	SetApiRouter(engine)

	for _, tc := range []struct {
		name, path string
		disable    *bool
		turnstile  bool
		token      string
		send       bool
	}{
		{name: "registration disabled", path: "/api/verification", disable: &common.RegisterEnabled},
		{name: "password registration disabled", path: "/api/verification", disable: &common.PasswordRegisterEnabled},
		{name: "email verification disabled", path: "/api/verification", disable: &common.EmailVerificationEnabled},
		{name: "password login disabled", path: "/api/reset_password", disable: &common.PasswordLoginEnabled},
		{name: "registration without challenge", path: "/api/verification", turnstile: true},
		{name: "reset without challenge", path: "/api/reset_password", turnstile: true},
		{name: "expired challenge", path: "/api/verification", turnstile: true, token: "expired"},
		{name: "replayed challenge", path: "/api/reset_password", turnstile: true, token: "duplicate"},
		{name: "malformed verification", path: "/api/reset_password", turnstile: true, token: "malformed"},
		{name: "missing secret", path: "/api/verification", turnstile: true, token: "unconfigured"},
		{name: "verification service unavailable", path: "/api/verification", turnstile: true, token: "unavailable"},
		{name: "verified registration", path: "/api/verification", turnstile: true, token: "valid", send: true},
		{name: "verified reset", path: "/api/reset_password", turnstile: true, token: "valid", send: true},
		{name: "registration without password login", path: "/api/verification", disable: &common.PasswordLoginEnabled, send: true},
		{name: "reset with registration closed", path: "/api/reset_password", disable: &common.RegisterEnabled, send: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server.FlushAll()
			common.RegisterEnabled, common.PasswordRegisterEnabled = true, true
			common.EmailVerificationEnabled, common.PasswordLoginEnabled = true, true
			if tc.disable != nil {
				*tc.disable = false
			}
			common.TurnstileCheckEnabled = tc.turnstile
			common.TurnstileSecretKey = "test-secret"
			if tc.token == "unconfigured" {
				common.TurnstileSecretKey = ""
			}
			email, purpose := newEmail, common.EmailVerificationPurpose
			if tc.path == "/api/reset_password" {
				email, purpose = existingEmail, common.PasswordResetPurpose
			}
			common.RegisterVerificationCodeWithKey(email, "previous", purpose)
			t.Cleanup(func() { common.DeleteKey(email, purpose) })
			var recipients []string
			http.DefaultTransport = authEmailTransport(func(req *http.Request) (*http.Response, error) {
				status, body := http.StatusOK, `{"success":true}`
				switch req.URL.Host {
				case "challenges.cloudflare.com":
					require.True(t, tc.turnstile)
					require.NotEmpty(t, tc.token)
					require.NoError(t, req.ParseForm())
					assert.Equal(t, tc.token, req.PostForm.Get("response"))
					assert.Equal(t, "test-secret", req.PostForm.Get("secret"))
					switch tc.token {
					case "expired", "duplicate":
						body = `{"success":false,"error-codes":["timeout-or-duplicate"]}`
					case "unavailable":
						status = http.StatusServiceUnavailable
					case "malformed":
						body = `{"success":true}invalid`
					}
				case "api.resend.com":
					var mail struct{ To []string }
					if err := common.DecodeJson(req.Body, &mail); err != nil {
						return nil, err
					}
					recipients = append(recipients, mail.To...)
					body = `{"id":"test-email"}`
				default:
					t.Fatalf("unexpected request to %s", req.URL.Host)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
			})

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.path+"?email="+email+"&turnstile="+tc.token, nil)
			req.AddCookie(&http.Cookie{Name: service.TransferConsentCookieName, Value: consentID})
			engine.ServeHTTP(rec, req)
			require.NoError(t, controller.WaitForAccountEmails(t.Context()))
			require.Equal(t, http.StatusOK, rec.Code)
			assert.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
			var result struct{ Success bool }
			require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &result))
			assert.Equal(t, tc.send, result.Success, rec.Body.String())
			if tc.send {
				assert.Equal(t, []string{email}, recipients)
			} else {
				assert.Empty(t, recipients)
				assert.True(t, common.VerifyCodeWithKey(email, "previous", purpose), "a rejected request must not replace an existing code")
			}
		})
	}

	t.Run("reset requests share the email cooldown even for unknown addresses", func(t *testing.T) {
		server.FlushAll()
		common.PasswordLoginEnabled, common.TurnstileCheckEnabled = true, false
		http.DefaultTransport = authEmailTransport(func(req *http.Request) (*http.Response, error) {
			t.Errorf("unexpected request to %s for unknown address", req.URL.Host)
			return nil, assert.AnError
		})
		for _, want := range []int{http.StatusOK, http.StatusOK, http.StatusTooManyRequests} {
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/reset_password?email="+newEmail, nil))
			require.NoError(t, controller.WaitForAccountEmails(t.Context()))
			require.Equal(t, want, rec.Code)
			if want == http.StatusOK {
				assert.JSONEq(t, `{"success":true,"message":""}`, rec.Body.String())
			}
		}
	})
}

func TestLoginSessionAndPaymentLimitsAreIndependent(t *testing.T) {
	require.NoError(t, i18n.Init())
	setupRelayRouterTestDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.UserAccessToken{}, &model.AuditLog{}))

	previousRedis, previousRDB := common.RedisEnabled, common.RDB
	previousEnable, previousNum, previousDuration := common.CriticalRateLimitEnable, common.CriticalRateLimitNum, common.CriticalRateLimitDuration
	previousSession, previousSessionDuration := common.SessionRateLimitNum, common.SessionRateLimitDuration
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		common.RedisEnabled, common.RDB = previousRedis, previousRDB
		common.CriticalRateLimitEnable, common.CriticalRateLimitNum, common.CriticalRateLimitDuration = previousEnable, previousNum, previousDuration
		common.SessionRateLimitNum, common.SessionRateLimitDuration = previousSession, previousSessionDuration
		_ = client.Close()
	})
	common.RedisEnabled, common.RDB = true, client
	common.CriticalRateLimitEnable, common.CriticalRateLimitNum, common.CriticalRateLimitDuration = true, 2, 60
	common.SessionRateLimitNum, common.SessionRateLimitDuration = 4, 60
	engine := gin.New()
	SetApiRouter(engine)

	var tokens []string
	for i := range 2 {
		name := "payer" + strconv.Itoa(i)
		user := model.User{Username: name, AffCode: name, Role: common.RoleCommonUser, Group: "default", Status: common.UserStatusEnabled}
		require.NoError(t, model.DB.Create(&user).Error)
		suffix, err := common.GenerateRandomCharsKey(43)
		require.NoError(t, err)
		raw := model.AccessTokenPrefix + suffix
		token := model.UserAccessToken{Name: name, TokenHash: model.AccessTokenFingerprint(raw), TokenHint: model.AccessTokenHint(raw)}
		require.NoError(t, token.SetScopes([]string{"wallet:write"}))
		require.NoError(t, model.CreateUserAccessToken(user.Id, &token, service.AccessTokenMaxPerUser))
		tokens = append(tokens, raw)
	}
	// post sends every request from the same client address.
	post := func(path, token string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{"))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec.Code
	}

	for range 2 {
		assert.NotEqual(t, http.StatusTooManyRequests, post("/api/user/login", ""))
	}
	require.Equal(t, http.StatusTooManyRequests, post("/api/user/login", ""))

	// An exhausted login limit leaves sessions usable; refresh and logout share a limit.
	for _, path := range []string{"/api/user/auth/refresh", "/api/user/auth/refresh", "/api/user/auth/logout", "/api/user/auth/logout"} {
		assert.NotEqual(t, http.StatusTooManyRequests, post(path, ""), path)
	}
	assert.Equal(t, http.StatusTooManyRequests, post("/api/user/auth/refresh", ""))
	assert.Equal(t, http.StatusTooManyRequests, post("/api/user/auth/logout", ""))

	// Payments count per customer, across payment methods.
	for _, path := range []string{"/api/user/topup", "/api/user/pay"} {
		assert.Equal(t, http.StatusOK, post(path, tokens[0]), path)
	}
	assert.Equal(t, http.StatusTooManyRequests, post("/api/user/stripe/pay", tokens[0]))
	assert.Equal(t, http.StatusOK, post("/api/user/topup", tokens[1]), "one customer must not block another at the same address")
}
