package router

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/oauth"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type transferConsentClient struct {
	engine *gin.Engine
	cookie *http.Cookie
}

func (client *transferConsentClient) do(t *testing.T, method, path, body string) (bool, map[string]any, string) {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if client.cookie != nil {
		request.AddCookie(client.cookie)
	}
	recorder := httptest.NewRecorder()
	client.engine.ServeHTTP(recorder, request)
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == service.TransferConsentCookieName {
			assert.True(t, cookie.HttpOnly)
			assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
			client.cookie = cookie
		}
	}
	var result struct {
		Success bool
		Message string
		Data    any
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &result), recorder.Body.String())
	data, _ := result.Data.(map[string]any)
	return result.Success, data, result.Message
}

func consentBody(purpose string, granted bool, version string) string {
	body, _ := common.Marshal(map[string]any{"purpose": purpose, "granted": granted, "text_version": version, "language": "ru"})
	return string(body)
}

func TestTransferConsentGatesTransfersToTheUSA(t *testing.T) {
	require.NoError(t, i18n.Init())
	previousDB, previousLogDB := model.DB, model.LOG_DB
	t.Cleanup(func() { model.DB, model.LOG_DB = previousDB, previousLogDB })
	setupRelayRouterTestDB(t)
	require.NoError(t, model.DB.AutoMigrate(&model.TransferConsent{}, &model.AuthFlow{}))

	previousTurnstile, previousSecret := common.TurnstileCheckEnabled, common.TurnstileSecretKey
	previousLogin, previousRateLimit := common.PasswordLoginEnabled, common.CriticalRateLimitEnable
	previousTransport := http.DefaultTransport
	t.Cleanup(func() {
		common.TurnstileCheckEnabled, common.TurnstileSecretKey = previousTurnstile, previousSecret
		common.PasswordLoginEnabled, common.CriticalRateLimitEnable = previousLogin, previousRateLimit
		http.DefaultTransport = previousTransport
	})
	common.TurnstileCheckEnabled, common.TurnstileSecretKey = true, "test-secret"
	common.PasswordLoginEnabled, common.CriticalRateLimitEnable = true, false
	cloudflareCalls := 0
	http.DefaultTransport = authEmailTransport(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "challenges.cloudflare.com", req.URL.Host)
		cloudflareCalls++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"success":true}`))}, nil
	})
	github := oauth.GetProvider("github")
	require.NotNil(t, github)
	for _, slug := range []string{"google", "yandex"} {
		oauth.Register(slug, github)
		t.Cleanup(func() { oauth.Unregister(slug) })
	}

	engine := gin.New()
	SetApiRouter(engine)
	visitor := &transferConsentClient{engine: engine}
	const consentRequired = "Please give your consent to the data transfer first"
	login := func(client *transferConsentClient) string {
		_, _, message := client.do(t, "POST", "/api/user/login?turnstile=token", `{"username":"nobody","password":"wrong-password"}`)
		return message
	}
	startOAuth := func(client *transferConsentClient, provider string) string {
		_, _, message := client.do(t, "POST", "/api/oauth/state", `{"provider":"`+provider+`","intent":"login"}`)
		return message
	}

	_, state, _ := visitor.do(t, "GET", "/api/transfer-consent", "")
	assert.Equal(t, map[string]any{"cloudflare": false, "google_github": false}, state)
	assert.Nil(t, visitor.cookie, "reading the state must not set a cookie")
	assert.Equal(t, consentRequired, login(visitor))
	assert.Zero(t, cloudflareCalls, "nothing may reach Cloudflare before consent")
	assert.Equal(t, consentRequired, startOAuth(visitor, "google"))
	assert.Equal(t, consentRequired, startOAuth(visitor, "github"))
	assert.Empty(t, startOAuth(visitor, "yandex"))

	for _, body := range []string{
		consentBody("marketing", true, model.TransferConsentTextVersion),
		consentBody("cloudflare", true, "2020-01-01"),
		`{"purpose":"cloudflare","text_version":"` + model.TransferConsentTextVersion + `","language":"ru"}`,
	} {
		ok, _, _ := visitor.do(t, "POST", "/api/transfer-consent", body)
		assert.False(t, ok, body)
	}

	ok, state, _ := visitor.do(t, "POST", "/api/transfer-consent", consentBody("cloudflare", true, model.TransferConsentTextVersion))
	require.True(t, ok)
	assert.Equal(t, map[string]any{"cloudflare": true, "google_github": false}, state, "each purpose needs its own consent")
	assert.NotEqual(t, consentRequired, login(visitor))
	assert.Equal(t, 1, cloudflareCalls)
	assert.Equal(t, consentRequired, startOAuth(visitor, "google"))

	ok, _, _ = visitor.do(t, "POST", "/api/transfer-consent", consentBody("google_github", true, model.TransferConsentTextVersion))
	require.True(t, ok)
	assert.Empty(t, startOAuth(visitor, "google"))
	assert.Empty(t, startOAuth(visitor, "github"))
	stranger := &transferConsentClient{engine: engine}
	assert.Equal(t, consentRequired, login(stranger), "consent of one browser does not cover another")

	ok, state, _ = visitor.do(t, "POST", "/api/transfer-consent", consentBody("cloudflare", false, "2020-01-01"))
	require.True(t, ok, "an outdated page can still withdraw consent")
	assert.Equal(t, map[string]any{"cloudflare": false, "google_github": true}, state)
	assert.Equal(t, consentRequired, login(visitor))
	assert.Equal(t, 1, cloudflareCalls)

	var records int64
	require.NoError(t, model.DB.Model(&model.TransferConsent{}).Count(&records).Error)
	assert.EqualValues(t, 3, records, "a withdrawal is added and does not overwrite the consent")
}

func TestTransferConsentRecords(t *testing.T) {
	for _, dialect := range []string{"sqlite", "postgres", "mysql"} {
		t.Run(dialect, func(t *testing.T) {
			previousDB, previousLogDB := model.DB, model.LOG_DB
			t.Cleanup(func() { model.DB, model.LOG_DB = previousDB, previousLogDB })
			if dialect == "sqlite" {
				setupRelayRouterTestDB(t)
			} else {
				dsn := os.Getenv("TEST_" + strings.ToUpper(dialect) + "_DSN")
				if dsn == "" {
					t.Skip("test DSN is not configured")
				}
				dialector := mysql.Open(dsn)
				if dialect == "postgres" {
					dialector = postgres.Open(dsn)
				}
				db, err := gorm.Open(dialector, &gorm.Config{})
				require.NoError(t, err)
				model.DB = db
				t.Cleanup(func() { assert.NoError(t, db.Migrator().DropTable(&model.TransferConsent{})) })
			}
			for range 2 {
				require.NoError(t, model.DB.AutoMigrate(&model.TransferConsent{}))
			}

			now := time.Now()
			const id, other = "0b6f0c0e-5d0f-4c56-9d35-0d6b6a3f7a11", "5f0f6a52-5a3c-4d0e-8f43-2f1f6f0d3c22"
			record := func(consentID string, userID int, version string, age time.Duration) {
				require.NoError(t, model.RecordTransferConsent(&model.TransferConsent{
					ConsentId: consentID, Purpose: model.TransferConsentPurposeCloudflare, Granted: true,
					TextVersion: version, Language: "ru", UserId: userID, CreatedAt: now.Add(-age).Unix(),
				}))
			}
			granted := func(consentID string) bool {
				result, err := model.HasTransferConsent(consentID, model.TransferConsentPurposeCloudflare, now)
				require.NoError(t, err)
				return result
			}
			const year = 365 * 24 * time.Hour
			record(id, 0, model.TransferConsentTextVersion, 4*year+time.Hour)
			record(id, 0, model.TransferConsentTextVersion, year+time.Hour)
			assert.False(t, granted(id), "consent expires after its term")
			record(id, 0, "older text", time.Hour)
			assert.False(t, granted(id), "consent to an older text does not count")
			record(id, 0, model.TransferConsentTextVersion, year-time.Hour)
			assert.True(t, granted(id))
			record(id, 9, model.TransferConsentTextVersion, time.Hour)
			record(other, 0, model.TransferConsentTextVersion, time.Hour)

			require.NoError(t, model.LinkTransferConsents(id, 7))
			require.NoError(t, model.DeleteOldTransferConsents(now))
			var users []int
			require.NoError(t, model.DB.Model(&model.TransferConsent{}).Order("id").Pluck("user_id", &users).Error)
			assert.Equal(t, []int{7, 7, 7, 9, 0}, users)
		})
	}
}
