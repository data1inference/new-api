package model

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"

	"golang.org/x/text/language"
	"gorm.io/gorm"
)

// LegalEntityConsentVersion identifies the consent text shown above the save
// button. Change it here and in web/src/features/profile/constants.ts whenever
// the meaning of the text changes.
const LegalEntityConsentVersion = "2026-12-29"

const legalEntityCountryBelarus = "BY"

var (
	// Organisations and sole proprietors have nine digits. Numbers with letters
	// belong to private individuals.
	belarusTaxIDPattern      = regexp.MustCompile(`^[0-9]{9}$`)
	foreignTaxIDPattern      = regexp.MustCompile(`^[0-9A-Z-]{5,20}$`)
	belarusPostalCodePattern = regexp.MustCompile(`^[0-9]{6}$`)
	foreignPostalCodePattern = regexp.MustCompile(`^[0-9A-Z][0-9A-Z -]{1,10}[0-9A-Z]$`)
	belarusIBANPattern       = regexp.MustCompile(`^BY[0-9]{2}[0-9A-Z]{4}[0-9]{4}[0-9A-Z]{16}$`)
	foreignAccountPattern    = regexp.MustCompile(`^[0-9A-Z]{5,34}$`)
	belarusBICPattern        = regexp.MustCompile(`^[A-Z]{4}BY[0-9A-Z]{2}([0-9A-Z]{3})?$`)
	foreignBICPattern        = regexp.MustCompile(`^[0-9A-Z]{8,11}$`)
	phonePattern             = regexp.MustCompile(`^\+?[0-9 ()-]{5,32}$`)
)

type LegalEntityAddress struct {
	Street     string `json:"street" gorm:"type:varchar(255)"`
	PostalCode string `json:"postal_code" gorm:"type:varchar(16)"`
	City       string `json:"city" gorm:"type:varchar(100)"`
	Country    string `json:"country" gorm:"type:varchar(2)"`
}

// LegalEntity holds the company or sole proprietor details of an account. An
// account without a row belongs to an individual. It is kept apart from users
// so that API requests never load it.
type LegalEntity struct {
	Id            int                `json:"-"`
	UserId        int                `json:"-" gorm:"uniqueIndex"`
	Name          string             `json:"name" gorm:"type:varchar(255)"`
	TaxId         string             `json:"tax_id" gorm:"type:varchar(20)"`
	LegalAddress  LegalEntityAddress `json:"legal_address" gorm:"embedded;embeddedPrefix:legal_"`
	PostalAsLegal bool               `json:"postal_same_as_legal"`
	PostalAddress LegalEntityAddress `json:"postal_address" gorm:"embedded;embeddedPrefix:postal_"`
	BankAccount   string             `json:"bank_account" gorm:"type:varchar(34)"`
	BankName      string             `json:"bank_name" gorm:"type:varchar(255)"`
	BankBic       string             `json:"bank_bic" gorm:"type:varchar(11)"`
	Phone         string             `json:"phone" gorm:"type:varchar(32)"`
	Email         string             `json:"email" gorm:"type:varchar(254)"`
	// The consent behind the stored data, kept as evidence.
	ConsentVersion string `json:"consent_version" gorm:"type:varchar(32)"`
	ConsentedAt    int64  `json:"consented_at" gorm:"type:bigint"`
	CreatedAt      int64  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      int64  `json:"updated_at" gorm:"autoUpdateTime"`
}

// Normalize cleans the entered values and reports the first one that cannot be
// accepted. Belarusian details are checked strictly, others only for shape.
func (e *LegalEntity) Normalize() error {
	compact := func(value string) string {
		return strings.ToUpper(strings.Join(strings.Fields(value), ""))
	}
	clean := func(value *string, maxLength int) bool {
		*value = strings.TrimSpace(*value)
		return utf8.RuneCountInString(*value) <= maxLength && strings.IndexFunc(*value, unicode.IsControl) < 0
	}
	address := func(a *LegalEntityAddress) error {
		if !clean(&a.Street, 255) || !clean(&a.City, 100) || a.Street == "" || a.City == "" {
			return common.NewMessage("Enter the street and city of the address")
		}
		a.Country = strings.ToUpper(strings.TrimSpace(a.Country))
		region, err := language.ParseRegion(a.Country)
		if err != nil || !region.IsCountry() || region.String() != a.Country {
			return common.NewMessage("Select a country")
		}
		a.PostalCode = strings.ToUpper(strings.TrimSpace(a.PostalCode))
		pattern := foreignPostalCodePattern
		if a.Country == legalEntityCountryBelarus {
			pattern = belarusPostalCodePattern
		}
		if !pattern.MatchString(a.PostalCode) {
			return common.NewMessage("Check the postal code")
		}
		return nil
	}

	if !clean(&e.Name, 255) || e.Name == "" {
		return common.NewMessage("Enter the organization name")
	}
	if err := address(&e.LegalAddress); err != nil {
		return err
	}
	if e.PostalAsLegal {
		e.PostalAddress = LegalEntityAddress{}
	} else if err := address(&e.PostalAddress); err != nil {
		return err
	}

	belarus := e.LegalAddress.Country == legalEntityCountryBelarus
	taxID, account, bic := foreignTaxIDPattern, foreignAccountPattern, foreignBICPattern
	if belarus {
		taxID, account, bic = belarusTaxIDPattern, belarusIBANPattern, belarusBICPattern
	}
	e.TaxId, e.BankAccount, e.BankBic = compact(e.TaxId), compact(e.BankAccount), compact(e.BankBic)
	if !taxID.MatchString(e.TaxId) {
		return common.NewMessage("Check the taxpayer number (UNP / INN)")
	}
	if belarus && !validUNPChecksum(e.TaxId) {
		return common.NewMessage("Check the UNP: the last digit does not match")
	}
	if !account.MatchString(e.BankAccount) || (belarus && !validIBANChecksum(e.BankAccount)) {
		return common.NewMessage("Check the bank account number")
	}
	if !clean(&e.BankName, 255) || e.BankName == "" {
		return common.NewMessage("Enter the bank name")
	}
	if !bic.MatchString(e.BankBic) {
		return common.NewMessage("Check the bank BIC")
	}

	e.Phone = strings.TrimSpace(e.Phone)
	digits := 0
	for _, char := range e.Phone {
		if unicode.IsDigit(char) {
			digits++
		}
	}
	if e.Phone != "" && (!phonePattern.MatchString(e.Phone) || digits < 7 || digits > 15) {
		return common.NewMessage("Check the phone number")
	}
	e.Email = strings.TrimSpace(e.Email)
	if e.Email != "" {
		parsed, err := mail.ParseAddress(e.Email)
		domain := e.Email[strings.LastIndex(e.Email, "@")+1:]
		if err != nil || parsed.Address != e.Email || len(e.Email) > 254 || !strings.Contains(domain, ".") {
			return common.NewMessage("Check the email address")
		}
	}
	return nil
}

// validUNPChecksum verifies the ninth digit of a nine digit Belarusian UNP:
// the weighted sum of the first eight digits modulo 11. A remainder of 10 is
// never issued.
func validUNPChecksum(unp string) bool {
	sum := 0
	for i, weight := range [8]int{29, 23, 19, 17, 13, 7, 5, 3} {
		sum += int(unp[i]-'0') * weight
	}
	return sum%11 == int(unp[8]-'0')
}

// validIBANChecksum applies the ISO 13616 mod 97 check to an upper case IBAN.
func validIBANChecksum(iban string) bool {
	remainder := 0
	for _, char := range iban[4:] + iban[:4] {
		if char >= 'A' {
			remainder = (remainder*100 + int(char-'A') + 10) % 97
			continue
		}
		remainder = (remainder*10 + int(char-'0')) % 97
	}
	return remainder == 1
}

// GetLegalEntity returns the details of the account, or nil for an individual.
func GetLegalEntity(userID int) (*LegalEntity, error) {
	var entity LegalEntity
	err := DB.Where("user_id = ?", userID).First(&entity).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &entity, nil
}

// SaveLegalEntity creates or replaces the details of an account. It returns
// the details that were replaced, or nil when the account had none.
func SaveLegalEntity(entity *LegalEntity) (*LegalEntity, error) {
	var previous *LegalEntity
	err := DB.Transaction(func(tx *gorm.DB) error {
		// Locking the user serialises saves and refuses deleted accounts.
		var user User
		if err := lockForUpdate(tx).Select("id").First(&user, entity.UserId).Error; err != nil {
			return err
		}
		var current LegalEntity
		err := tx.Where("user_id = ?", entity.UserId).First(&current).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		entity.Id, entity.CreatedAt = current.Id, current.CreatedAt
		entity.ConsentVersion = LegalEntityConsentVersion
		entity.ConsentedAt = common.GetTimestamp()
		if current.ConsentVersion == LegalEntityConsentVersion {
			entity.ConsentedAt = current.ConsentedAt
		}
		if current.Id != 0 {
			previous = &current
		}
		return tx.Save(entity).Error
	})
	if err != nil {
		return nil, err
	}
	return previous, nil
}

// DeleteLegalEntity makes the account an individual one again and reports
// whether there were details to erase.
func DeleteLegalEntity(userID int) (bool, error) {
	result := DB.Where("user_id = ?", userID).Delete(&LegalEntity{})
	return result.RowsAffected > 0, result.Error
}
