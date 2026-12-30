package model

import (
	"errors"
	"fmt"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"

	"github.com/shopspring/decimal"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	InvoiceStatusUnpaid  = "unpaid"
	InvoiceStatusPaid    = "paid"
	InvoiceStatusDeleted = "deleted"

	InvoiceMinKopecks = 50 * 100
	InvoiceMaxKopecks = 10_000 * 100

	// InvoiceValidDays is how long after issue an invoice can be paid.
	InvoiceValidDays = 10
	// What one account may issue within 24 hours, deleted invoices excluded.
	// Their total is limited by InvoiceMaxKopecks, so no single one exceeds it.
	invoicesPerDay = 5
)

// InvoiceLocation is the time zone of invoice dates and yearly numbering.
var InvoiceLocation = time.FixedZone("Europe/Minsk", 3*60*60)

var (
	ErrInvoiceNotFound   error = common.NewMessage("Invoice not found")
	ErrInvoiceNoDetails  error = common.NewMessage("Save the company details in your profile first")
	ErrInvoiceDailyLimit error = common.NewMessage("You can create up to 5 invoices in 24 hours")
	ErrInvoiceDailyTotal error = common.NewMessage("Invoices created within 24 hours cannot exceed 10,000 BYN")
	ErrInvoicePaid       error = common.NewMessage("This invoice is already marked as paid")
	ErrInvoicePayment    error = common.NewMessage("This payment order is already recorded for another invoice of the customer")
	ErrInvoiceNoAccount  error = common.NewMessage("The customer account is deleted. Return the payment by bank.")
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
	// Set when an administrator confirms that the money arrived.
	PaidAt       int64  `json:"-" gorm:"type:bigint"`
	PaidKopecks  int64  `json:"paid_kopecks" gorm:"type:bigint"`
	PaymentOrder string `json:"-" gorm:"type:varchar(50)"`
	PaymentDate  string `json:"payment_date" gorm:"type:varchar(10)"`
	ConfirmedBy  int    `json:"-"`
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
		var recent []int64
		if err := tx.Model(&Invoice{}).Where("user_id = ? AND status <> ? AND issued_at > ?", userID, InvoiceStatusDeleted, issued.Add(-24*time.Hour).Unix()).Pluck("amount_kopecks", &recent).Error; err != nil {
			return err
		}
		if len(recent) >= invoicesPerDay {
			return ErrInvoiceDailyLimit
		}
		total := amountKopecks
		for _, amount := range recent {
			total += amount
		}
		if total > InvoiceMaxKopecks {
			return ErrInvoiceDailyTotal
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

// invoiceOrders lists the columns behind each way a customer can sort. Only
// these names reach the query.
var invoiceOrders = map[string][]string{
	"issued": {"issued_at", "id"},
	"number": {"year", "sequence"},
	"amount": {"amount_kopecks", "id"},
}

// ListInvoices returns the invoices of an account, deleted ones included. An
// unknown sort means by date of issue.
func ListInvoices(userID int, sort string, ascending bool, pageInfo *common.PageInfo) ([]*Invoice, int64, error) {
	invoices := []*Invoice{}
	var total int64
	if err := DB.Model(&Invoice{}).Where("user_id = ?", userID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	columns, known := invoiceOrders[sort]
	if !known {
		columns = invoiceOrders["issued"]
	}
	query := DB.Omit("pdf", "buyer").Where("user_id = ?", userID)
	for _, column := range columns {
		query = query.Order(clause.OrderByColumn{Column: clause.Column{Name: column}, Desc: !ascending})
	}
	err := query.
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

// AdminInvoice is an invoice as the administrator who confirms payments sees it.
type AdminInvoice struct {
	Id            int    `json:"id"`
	UserId        int    `json:"user_id"`
	Number        string `json:"number"`
	AmountKopecks int64  `json:"amount_kopecks"`
	PaidKopecks   int64  `json:"paid_kopecks"`
	Status        string `json:"status"`
	IssuedAt      int64  `json:"issued_at"`
	PaymentOrder  string `json:"payment_order"`
	PaymentDate   string `json:"payment_date"`
	BuyerName     string `json:"buyer_name"`
	BuyerTaxId    string `json:"buyer_tax_id"`
}

// ListAllInvoices returns the invoices of every account, newest first, or the
// one with the given number.
func ListAllInvoices(number string, pageInfo *common.PageInfo) ([]AdminInvoice, int64, error) {
	query := DB.Model(&Invoice{})
	if number != "" {
		query = query.Where("number = ?", number)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var invoices []Invoice
	if err := query.Omit("pdf").Order("id desc").Limit(pageInfo.GetPageSize()).Offset(pageInfo.GetStartIdx()).Find(&invoices).Error; err != nil {
		return nil, 0, err
	}
	rows := make([]AdminInvoice, 0, len(invoices))
	for _, invoice := range invoices {
		var buyer LegalEntity
		if err := common.UnmarshalJsonStr(invoice.Buyer, &buyer); err != nil {
			return nil, 0, err
		}
		rows = append(rows, AdminInvoice{
			Id: invoice.Id, UserId: invoice.UserId, Number: invoice.Number,
			AmountKopecks: invoice.AmountKopecks, PaidKopecks: invoice.PaidKopecks,
			Status: invoice.Status, IssuedAt: invoice.IssuedAt,
			PaymentOrder: invoice.PaymentOrder, PaymentDate: invoice.PaymentDate,
			BuyerName: buyer.Name, BuyerTaxId: buyer.TaxId,
		})
	}
	return rows, total, nil
}

// InvoicePayment is what the bank statement says about the money received.
type InvoicePayment struct {
	Kopecks int64
	Order   string
	Date    string // YYYY-MM-DD
}

// ConfirmInvoicePayment marks an invoice paid and credits the received amount
// to the balance, once. A deleted or expired invoice can still be paid.
func ConfirmInvoicePayment(id int, payment InvoicePayment, adminID int, callerIp string) (*Invoice, error) {
	// Balances and prices are in BYN, so one ruble is one unit of quota.
	quota, err := common.WalletQuotaFromDecimalStrict(decimal.New(payment.Kopecks, -2).Mul(decimal.NewFromFloat(common.QuotaPerUnit)))
	if err != nil || quota <= 0 {
		return nil, ErrInvalidTopUpQuota
	}
	var invoice Invoice
	err = DB.Transaction(func(tx *gorm.DB) error {
		// The first read takes a lock, so the later ones see what a concurrent
		// confirmation has committed.
		err := lockForUpdate(tx).Omit("pdf", "buyer").First(&invoice, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvoiceNotFound
		}
		if err != nil {
			return err
		}
		// Locking the user keeps two confirmations from sharing a payment order.
		var user User
		err = lockForUpdate(tx).Select("id").First(&user, invoice.UserId).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrInvoiceNoAccount
		}
		if err != nil {
			return err
		}
		// The status condition lets only one request mark the invoice.
		result := tx.Model(&Invoice{}).Where("id = ? AND status <> ?", id, InvoiceStatusPaid).Updates(map[string]any{
			"status": InvoiceStatusPaid, "paid_at": common.GetTimestamp(), "paid_kopecks": payment.Kopecks,
			"payment_order": payment.Order, "payment_date": payment.Date, "confirmed_by": adminID,
		})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrInvoicePaid
		}
		var same int64
		if err := tx.Model(&Invoice{}).Where("user_id = ? AND payment_order = ? AND payment_date = ? AND id <> ?", invoice.UserId, payment.Order, payment.Date, id).Count(&same).Error; err != nil {
			return err
		}
		if same > 0 {
			return ErrInvoicePayment
		}
		return creditTopUpQuota(tx, invoice.UserId, quota, nil)
	})
	if err != nil {
		return nil, err
	}
	syncCreditUserQuotaCache(invoice.UserId, quota, common.LogText("invoice payment"))
	RecordTopupLog(invoice.UserId, common.NewMessage("Payment for invoice {{number}} received, amount added: {{quota}}", map[string]any{"number": invoice.Number, "quota": logger.FormatQuota(quota)}), callerIp, "bank_transfer", "admin")
	return &invoice, nil
}
