package model

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

const (
	// TransferConsentPurposeCloudflare covers the Cloudflare Turnstile check.
	TransferConsentPurposeCloudflare = "cloudflare"
	// TransferConsentPurposeSignIn covers sign-in through Google and GitHub.
	TransferConsentPurposeSignIn = "google_github"

	// TransferConsentTextVersion identifies the text the visitor agreed to. Change
	// it here and in web/src/features/auth/lib/transfer-consent.ts whenever the
	// meaning of the text changes: everyone is then asked again.
	TransferConsentTextVersion = "2026-12-27"

	// TransferConsentTTL is the term of consent stated in the text.
	TransferConsentTTL = 365 * 24 * time.Hour
	// transferConsentEvidenceRetention is how long a record is kept as evidence
	// after the term of consent ends.
	transferConsentEvidenceRetention = 3 * 365 * 24 * time.Hour
)

// TransferConsent is one append-only record of consent given or withdrawn for
// sending personal data to a country without an adequate level of protection.
// Belarusian Law No. 99-Z puts the burden of proving consent on the operator.
type TransferConsent struct {
	Id          int    `json:"id"`
	ConsentId   string `json:"consent_id" gorm:"type:varchar(64);index:idx_transfer_consent_lookup,priority:1"`
	Purpose     string `json:"purpose" gorm:"type:varchar(32);index:idx_transfer_consent_lookup,priority:2"`
	Granted     bool   `json:"granted"`
	TextVersion string `json:"text_version" gorm:"type:varchar(32)"`
	Language    string `json:"language" gorm:"type:varchar(16)"`
	UserId      int    `json:"user_id" gorm:"index"`
	CreatedAt   int64  `json:"created_at" gorm:"type:bigint;index"`
}

func (TransferConsent) TableName() string {
	return "transfer_consents"
}

func IsTransferConsentPurpose(purpose string) bool {
	return purpose == TransferConsentPurposeCloudflare || purpose == TransferConsentPurposeSignIn
}

func RecordTransferConsent(consent *TransferConsent) error {
	return DB.Create(consent).Error
}

// HasTransferConsent reports whether the latest record for the purpose grants
// consent to the current text and is still within its term.
func HasTransferConsent(consentID string, purpose string, now time.Time) (bool, error) {
	if consentID == "" {
		return false, nil
	}
	var latest TransferConsent
	err := DB.Where("consent_id = ? AND purpose = ?", consentID, purpose).Order("id DESC").First(&latest).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return latest.Granted &&
		latest.TextVersion == TransferConsentTextVersion &&
		latest.CreatedAt > now.Add(-TransferConsentTTL).Unix(), nil
}

// LinkTransferConsents attaches the records a visitor made before signing in to
// the account. Records already attached to an account are left unchanged.
func LinkTransferConsents(consentID string, userID int) error {
	if consentID == "" || userID <= 0 {
		return nil
	}
	return DB.Model(&TransferConsent{}).
		Where("consent_id = ? AND user_id = 0", consentID).
		Update("user_id", userID).Error
}

func DeleteOldTransferConsents(now time.Time) error {
	cutoff := now.Add(-TransferConsentTTL - transferConsentEvidenceRetention).Unix()
	return DB.Where("created_at < ?", cutoff).Delete(&TransferConsent{}).Error
}
