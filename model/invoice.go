package model

import (
	"errors"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	InvoiceStatusUnpaid  = "unpaid"
	InvoiceStatusDeleted = "deleted"

	InvoiceMinKopecks = 50 * 100
	InvoiceMaxKopecks = 1_000_000 * 100

	// InvoiceValidDays is how long after issue an invoice can be paid.
	InvoiceValidDays = 10
	// Numbers are never reused, so one account may not take them without bound.
	invoicesPerDay = 10
)

// InvoiceLocation is the time zone of invoice dates and yearly numbering.
var InvoiceLocation = time.FixedZone("Europe/Minsk", 3*60*60)

var (
	ErrInvoiceNotFound   error = common.NewMessage("Invoice not found")
	ErrInvoiceNoDetails  error = common.NewMessage("Save the company details in your profile first")
	ErrInvoiceDailyLimit error = common.NewMessage("Too many invoices today. Try again tomorrow.")
)

// Invoice is an accounting document kept for ten years. It is never removed
// from the database, not even when its account is deleted: "deleting" only
// changes the status, and the number stays taken.
type Invoice struct {
	Id            int    `json:"id"`
	UserId        int    `json:"-" gorm:"index"`
	Year          int    `json:"-" gorm:"uniqueIndex:idx_invoice_year_sequence,priority:1"`
	Sequence      int    `json:"-" gorm:"uniqueIndex:idx_invoice_year_sequence,priority:2"`
	Number        string `json:"number" gorm:"type:varchar(20)"`
	AmountKopecks int64  `json:"amount_kopecks" gorm:"type:bigint"`
	Status        string `json:"status" gorm:"type:varchar(16)"`
	IssuedAt      int64  `json:"issued_at" gorm:"type:bigint"`
	ValidUntil    int64  `json:"valid_until" gorm:"type:bigint"`
	DeletedTime   int64  `json:"-" gorm:"type:bigint"`
	// Buyer is the copy of the company details taken at issue, as JSON. Later
	// edits of the profile must not change an issued document.
	Buyer string `json:"-" gorm:"type:text"`
	// PDF is the document exactly as issued.
	PDF []byte `json:"-"`
}

// InvoiceCounter holds the last number used in a year.
type InvoiceCounter struct {
	Year         int `gorm:"primaryKey;autoIncrement:false"`
	LastSequence int
}

// CreateInvoice takes the next number of the year and stores the document that
// render draws. A failure leaves no gap in the numbering.
func CreateInvoice(userID int, amountKopecks int64, now time.Time, render func(*Invoice, *LegalEntity) ([]byte, error)) (*Invoice, error) {
	issued := now.In(InvoiceLocation)
	year, month, day := issued.Date()
	invoice := &Invoice{
		UserId:        userID,
		Year:          year,
		AmountKopecks: amountKopecks,
		Status:        InvoiceStatusUnpaid,
		IssuedAt:      issued.Unix(),
		// The end of the last valid day.
		ValidUntil: time.Date(year, month, day+InvoiceValidDays, 23, 59, 59, 0, InvoiceLocation).Unix(),
	}
	err := DB.Transaction(func(tx *gorm.DB) error {
		// Locking the user serialises the daily limit and refuses deleted accounts.
		var user User
		if err := lockForUpdate(tx).Select("id").First(&user, userID).Error; err != nil {
			return err
		}
		var entity LegalEntity
		err := tx.Where("user_id = ?", userID).First(&entity).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvoiceNoDetails
		}
		if err != nil {
			return err
		}
		var today int64
		if err := tx.Model(&Invoice{}).Where("user_id = ? AND issued_at > ?", userID, issued.Add(-24*time.Hour).Unix()).Count(&today).Error; err != nil {
			return err
		}
		if today >= invoicesPerDay {
			return ErrInvoiceDailyLimit
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&InvoiceCounter{Year: year}).Error; err != nil {
			return err
		}
		// The update locks the row until commit, so numbers cannot repeat.
		if err := tx.Model(&InvoiceCounter{}).Where("year = ?", year).Update("last_sequence", gorm.Expr("last_sequence + 1")).Error; err != nil {
			return err
		}
		var counter InvoiceCounter
		if err := tx.Where("year = ?", year).First(&counter).Error; err != nil {
			return err
		}
		invoice.Sequence = counter.LastSequence
		invoice.Number = fmt.Sprintf("%d-%04d", year, counter.LastSequence)
		buyer, err := common.Marshal(entity)
		if err != nil {
			return err
		}
		invoice.Buyer = string(buyer)
		if invoice.PDF, err = render(invoice, &entity); err != nil {
			return err
		}
		return tx.Create(invoice).Error
	})
	if err != nil {
		return nil, err
	}
	return invoice, nil
}

// ListInvoices returns the invoices of an account, deleted ones included.
func ListInvoices(userID int, pageInfo *common.PageInfo) ([]*Invoice, int64, error) {
	invoices := []*Invoice{}
	var total int64
	if err := DB.Model(&Invoice{}).Where("user_id = ?", userID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := DB.Omit("pdf", "buyer").Where("user_id = ?", userID).Order("id desc").
		Limit(pageInfo.GetPageSize()).Offset(pageInfo.GetStartIdx()).Find(&invoices).Error
	return invoices, total, err
}

// GetInvoiceDocument returns an invoice of this account that was not deleted.
func GetInvoiceDocument(userID, id int) (*Invoice, error) {
	var invoice Invoice
	err := DB.Where("id = ? AND user_id = ? AND status <> ?", id, userID, InvoiceStatusDeleted).First(&invoice).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrInvoiceNotFound
	}
	if err != nil {
		return nil, err
	}
	return &invoice, nil
}

// DeleteInvoice marks an unpaid invoice of this account as deleted and returns
// its number.
func DeleteInvoice(userID, id int) (string, error) {
	var invoice Invoice
	err := DB.Transaction(func(tx *gorm.DB) error {
		err := lockForUpdate(tx).Select("id", "number").Where("id = ? AND user_id = ? AND status = ?", id, userID, InvoiceStatusUnpaid).First(&invoice).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvoiceNotFound
		}
		if err != nil {
			return err
		}
		return tx.Model(&invoice).Updates(map[string]any{"status": InvoiceStatusDeleted, "deleted_time": common.GetTimestamp()}).Error
	})
	return invoice.Number, err
}
