package service

import (
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// TransferConsentCookieName holds a random consent number. It is not a
// credential: it only finds this browser's own consent records.
const TransferConsentCookieName = "transfer_consent"

// GetTransferConsentID returns the consent number of this browser, or "" when
// the cookie is missing or was not issued in the expected format.
func GetTransferConsentID(c *gin.Context) string {
	value, err := c.Cookie(TransferConsentCookieName)
	if err != nil {
		return ""
	}
	parsed, err := uuid.Parse(value)
	if err != nil || parsed.String() != value {
		return ""
	}
	return value
}

// EnsureTransferConsentID returns the browser's consent number, issuing a new
// one when needed, and renews the cookie for the term of consent.
func EnsureTransferConsentID(c *gin.Context) (string, error) {
	consentID := GetTransferConsentID(c)
	if consentID == "" {
		generated, err := uuid.NewRandom()
		if err != nil {
			return "", err
		}
		consentID = generated.String()
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     TransferConsentCookieName,
		Value:    consentID,
		Path:     "/api",
		MaxAge:   int(model.TransferConsentTTL / time.Second),
		HttpOnly: true,
		Secure:   common.SessionCookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
	return consentID, nil
}

// RequireTransferConsent rejects the request unless this browser has valid
// consent for the purpose. A database error also rejects it: without proof of
// consent the data must not leave.
func RequireTransferConsent(c *gin.Context, purpose string) bool {
	granted, err := model.HasTransferConsent(GetTransferConsentID(c), purpose, time.Now())
	if err != nil {
		common.SysError(common.LogText("failed to read transfer consent: %s", err.Error()))
		common.ApiErrorT(c, "Database error, please contact the administrator")
		return false
	}
	if !granted {
		common.ApiErrorT(c, "Please give your consent to the data transfer first")
		return false
	}
	return true
}
