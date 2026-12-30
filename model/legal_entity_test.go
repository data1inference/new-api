package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validBelarusEntity() LegalEntity {
	return LegalEntity{
		Name: ` ООО "КОМПАНИЯ А" `, TaxId: "100 582 333",
		LegalAddress:  LegalEntityAddress{Street: "ул. Советская, 9", PostalCode: "220030", City: "Минск", Country: "BY"},
		PostalAsLegal: true,
		PostalAddress: LegalEntityAddress{Street: "stale"},
		BankAccount:   "by13 nbrb 3600 9000 0000 2z00 ab00", BankName: "Национальный банк", BankBic: "nbrbby2x",
	}
}

func TestLegalEntityNormalize(t *testing.T) {
	entity := validBelarusEntity()
	require.NoError(t, entity.Normalize())
	assert.Equal(t, `ООО "КОМПАНИЯ А"`, entity.Name)
	assert.Equal(t, "100582333", entity.TaxId)
	assert.Equal(t, "BY13NBRB3600900000002Z00AB00", entity.BankAccount)
	assert.Equal(t, "NBRBBY2X", entity.BankBic)
	assert.Empty(t, entity.PostalAddress, "a postal address equal to the legal one is not stored")

	for name, spoil := range map[string]func(*LegalEntity){
		"no name":                   func(e *LegalEntity) { e.Name = "  " },
		"control character":         func(e *LegalEntity) { e.Name = "A\nB" },
		"short taxpayer number":     func(e *LegalEntity) { e.TaxId = "12345" },
		"wrong UNP control digit":   func(e *LegalEntity) { e.TaxId = "100582334" },
		"letters in Belarusian UNP": func(e *LegalEntity) { e.TaxId = "MA1234567" },
		"phone with few digits":     func(e *LegalEntity) { e.Phone = "+375 (1)" },
		"email without a domain":    func(e *LegalEntity) { e.Email = "info@company" },
		"unknown country":           func(e *LegalEntity) { e.LegalAddress.Country = "ZZ" },
		"Belarusian postal code":    func(e *LegalEntity) { e.LegalAddress.PostalCode = "22003" },
		"wrong IBAN control digit":  func(e *LegalEntity) { e.BankAccount = "BY14NBRB3600900000002Z00AB00" },
		"foreign BIC for Belarus":   func(e *LegalEntity) { e.BankBic = "DEUTDEFF" },
		"separate postal address":   func(e *LegalEntity) { e.PostalAsLegal = false },
		"bad phone":                 func(e *LegalEntity) { e.Phone = "call me" },
		"bad email":                 func(e *LegalEntity) { e.Email = "Name <a@b.by>" },
	} {
		entity := validBelarusEntity()
		spoil(&entity)
		assert.Error(t, entity.Normalize(), name)
	}

	foreign := validBelarusEntity()
	foreign.LegalAddress = LegalEntityAddress{Street: "Тверская, 1", PostalCode: "125009", City: "Москва", Country: "RU"}
	foreign.TaxId, foreign.BankAccount, foreign.BankBic = "7707083893", "40702810400000000001", "044525225"
	assert.NoError(t, foreign.Normalize())
}

func TestLegalEntityStorageAndErasure(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.Exec("DELETE FROM legal_entities").Error)
	user := createRetentionUser(t, "company", time.Time{}, 0)

	entity := validBelarusEntity()
	require.NoError(t, entity.Normalize())
	entity.UserId = user.Id
	previous, err := SaveLegalEntity(&entity)
	require.NoError(t, err)
	assert.Nil(t, previous)

	changed := validBelarusEntity()
	require.NoError(t, changed.Normalize())
	changed.UserId, changed.Name, changed.PostalAsLegal = user.Id, "ИП Иванов", false
	changed.PostalAddress = changed.LegalAddress
	previous, err = SaveLegalEntity(&changed)
	require.NoError(t, err)
	require.NotNil(t, previous)
	assert.Equal(t, entity.Name, previous.Name)

	stored, err := GetLegalEntity(user.Id)
	require.NoError(t, err)
	require.NotNil(t, stored)
	assert.Equal(t, entity.Id, stored.Id, "one record per account")
	assert.Equal(t, "ИП Иванов", stored.Name)
	assert.Equal(t, "Минск", stored.PostalAddress.City)
	assert.Equal(t, LegalEntityConsentVersion, stored.ConsentVersion)
	assert.Equal(t, entity.ConsentedAt, stored.ConsentedAt)

	// Erasing the account erases the company details with it.
	_, err = HardDeleteUserById(user.Id)
	require.NoError(t, err)
	stored, err = GetLegalEntity(user.Id)
	require.NoError(t, err)
	assert.Nil(t, stored)
	orphan := validBelarusEntity()
	orphan.UserId = user.Id
	_, err = SaveLegalEntity(&orphan)
	assert.Error(t, err, "an erased account accepts no details")
}
