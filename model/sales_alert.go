package model

import (
	"fmt"
	"html"
	"os"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// SalesAlert is an email to the sales mailbox that waits to be sent. It is
// stored so that a mail outage delays the message instead of losing it.
type SalesAlert struct {
	Id            int    `gorm:"primaryKey"`
	Subject       string `gorm:"type:varchar(512)"`
	Body          string `gorm:"type:text"`
	CreatedAt     int64  `gorm:"bigint"`
	SentAt        int64  `gorm:"bigint;index"`
	Attempts      int
	NextAttemptAt int64 `gorm:"bigint"`
}

// SalesAlertMailbox is where alerts are sent from and to. It comes from the
// environment, so the password is kept out of the database and admin pages.
type SalesAlertMailbox struct {
	Account, Password, Receiver string
}

func GetSalesAlertMailbox() (SalesAlertMailbox, bool) {
	box := SalesAlertMailbox{
		Account:  strings.TrimSpace(os.Getenv("SALES_ALERT_SMTP_USER")),
		Password: os.Getenv("SALES_ALERT_SMTP_PASSWORD"),
		Receiver: strings.TrimSpace(os.Getenv("SALES_ALERT_TO")),
	}
	return box, box.Account != "" && box.Password != "" && box.Receiver != ""
}

// queueSalesAlert stores an alert made of "label, value" lines. It runs after
// the change was committed and never fails the request that caused it.
func queueSalesAlert(subject string, lines ...[2]string) {
	if _, enabled := GetSalesAlertMailbox(); !enabled {
		return
	}
	now := time.Now()
	var body strings.Builder
	for _, line := range append([][2]string{{"Date", now.In(InvoiceLocation).Format("02.01.2006 15:04") + " (Minsk)"}}, lines...) {
		fmt.Fprintf(&body, "%s: %s<br>\n", line[0], html.EscapeString(line[1]))
	}
	alert := SalesAlert{Subject: subject, Body: body.String(), CreatedAt: now.Unix()}
	if err := DB.Create(&alert).Error; err != nil {
		common.SysError("failed to store a sales alert: " + err.Error())
	}
}

// alertUser returns the lines that identify the account of an alert.
func alertUser(userID int) (name string, lines [][2]string) {
	var user User
	if err := DB.Unscoped().Select("id", "username").First(&user, userID).Error; err != nil {
		common.SysError("failed to read the user of a sales alert: " + err.Error())
	}
	return user.Username, [][2]string{{"User name", user.Username}, {"User ID", fmt.Sprint(userID)}}
}

func bynAmount(kopecks int64) string {
	return fmt.Sprintf("%d.%02d BYN", kopecks/100, kopecks%100)
}

func alertNewCustomer(user *User) {
	if user.Role != common.RoleCommonUser {
		return
	}
	queueSalesAlert("New customer registered: "+user.Username,
		[2]string{"User name", user.Username}, [2]string{"User ID", fmt.Sprint(user.Id)})
}

// registryNotes puts a warning of the tax register into words for sales.
var registryNotes = map[string]string{
	"inactive":  "this UNP is not active",
	"not_found": "this UNP was not found",
}

// AlertLegalEntitySaved reports a new business customer, or a change of the
// company name or UNP. previous is nil for the first details of an account and
// registryWarning is "inactive", "not_found" or empty.
func AlertLegalEntitySaved(previous, entity *LegalEntity, registryWarning string) {
	if previous != nil && previous.Name == entity.Name && previous.TaxId == entity.TaxId {
		return
	}
	event := "New business customer registered"
	_, lines := alertUser(entity.UserId)
	lines = append(lines, [2]string{"Company", entity.Name}, [2]string{"UNP", entity.TaxId})
	if previous != nil {
		event = "Business customer details changed"
		lines = append(lines, [2]string{"Previous company", previous.Name}, [2]string{"Previous UNP", previous.TaxId})
	}
	if note := registryNotes[registryWarning]; note != "" {
		lines = append(lines, [2]string{"Tax register", note})
	}
	queueSalesAlert(fmt.Sprintf("%s: %s, %s", event, entity.Name, entity.TaxId), lines...)
}

func alertNewInvoice(invoice *Invoice) {
	_, lines := alertUser(invoice.UserId)
	amount := bynAmount(invoice.AmountKopecks)
	queueSalesAlert(fmt.Sprintf("New invoice created: %s, %s, %s", invoice.CustomerName, invoice.CustomerTaxId, amount),
		append(lines, [2]string{"Company", invoice.CustomerName}, [2]string{"UNP", invoice.CustomerTaxId},
			[2]string{"Invoice", invoice.Number}, [2]string{"Amount", amount})...)
}

func alertInvoicePaid(invoice *Invoice, payment InvoicePayment) {
	// The confirmation reads the invoice without the columns needed here.
	var stored Invoice
	if err := DB.Omit("pdf", "buyer").First(&stored, invoice.Id).Error; err != nil {
		common.SysError("failed to read the invoice of a sales alert: " + err.Error())
		return
	}
	_, lines := alertUser(stored.UserId)
	amount := bynAmount(payment.Kopecks)
	queueSalesAlert(fmt.Sprintf("Payment confirmed: %s, %s", stored.CustomerName, amount),
		append(lines, [2]string{"Company", stored.CustomerName}, [2]string{"UNP", stored.CustomerTaxId},
			[2]string{"Invoice", stored.Number}, [2]string{"Amount received", amount},
			[2]string{"Payment order", payment.Order}, [2]string{"Payment date", payment.Date})...)
}

func alertOrderCompleted(userID, quota int) {
	name, lines := alertUser(userID)
	amount := fmt.Sprintf("%.2f BYN", float64(quota)/common.QuotaPerUnit)
	queueSalesAlert(fmt.Sprintf("Order completed: %s, %s", name, amount),
		append(lines, [2]string{"Amount added", amount})...)
}
