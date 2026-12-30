package model

import (
	"fmt"
	"html"
	"math"
	"os"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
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
	for _, line := range append([][2]string{salesAlertDate(now)}, lines...) {
		fmt.Fprintf(&body, "%s: %s<br>\n", line[0], html.EscapeString(line[1]))
	}
	if err := storeSalesAlert(DB, now, subject, body.String()); err != nil {
		common.SysError("failed to store a sales alert: " + err.Error())
	}
}

func salesAlertDate(now time.Time) [2]string {
	return [2]string{"Дата", now.In(InvoiceLocation).Format("02.01.2006 15:04") + " (Минск)"}
}

// storeSalesAlert puts an HTML message in the queue.
func storeSalesAlert(tx *gorm.DB, now time.Time, subject, body string) error {
	return tx.Create(&SalesAlert{Subject: subject, Body: body, CreatedAt: now.Unix()}).Error
}

// alertUser returns the lines that identify the account of an alert.
func alertUser(userID int) (name string, lines [][2]string) {
	var user User
	if err := DB.Unscoped().Select("id", "username").First(&user, userID).Error; err != nil {
		common.SysError("failed to read the user of a sales alert: " + err.Error())
	}
	return user.Username, [][2]string{{"Имя пользователя", user.Username}, {"ID пользователя", fmt.Sprint(userID)}}
}

func bynAmount(kopecks int64) string {
	return fmt.Sprintf("%d,%02d BYN", kopecks/100, kopecks%100)
}

func alertNewCustomer(user *User) {
	if user.Role != common.RoleCommonUser {
		return
	}
	queueSalesAlert("Новый клиент: "+user.Username,
		[2]string{"Имя пользователя", user.Username}, [2]string{"ID пользователя", fmt.Sprint(user.Id)})
}

// registryNotes puts a warning of the tax register into words for sales.
var registryNotes = map[string]string{
	"inactive":  "этот УНП не является действующим",
	"not_found": "этот УНП не найден",
}

// AlertLegalEntitySaved reports a new business customer, or a change of the
// company name or UNP. previous is nil for the first details of an account and
// registryWarning is "inactive", "not_found" or empty.
func AlertLegalEntitySaved(previous, entity *LegalEntity, registryWarning string) {
	if previous != nil && previous.Name == entity.Name && previous.TaxId == entity.TaxId {
		return
	}
	event := "Новый бизнес-клиент"
	_, lines := alertUser(entity.UserId)
	lines = append(lines, [2]string{"Компания", entity.Name}, [2]string{"УНП", entity.TaxId})
	if previous != nil {
		event = "Изменены реквизиты бизнес-клиента"
		lines = append(lines, [2]string{"Прежнее название", previous.Name}, [2]string{"Прежний УНП", previous.TaxId})
	}
	if note := registryNotes[registryWarning]; note != "" {
		lines = append(lines, [2]string{"Реестр плательщиков", note})
	}
	queueSalesAlert(fmt.Sprintf("%s: %s, УНП %s", event, entity.Name, entity.TaxId), lines...)
}

func alertNewInvoice(invoice *Invoice) {
	_, lines := alertUser(invoice.UserId)
	amount := bynAmount(invoice.AmountKopecks)
	queueSalesAlert(fmt.Sprintf("Выставлен счёт: %s, УНП %s, %s", invoice.CustomerName, invoice.CustomerTaxId, amount),
		append(lines, [2]string{"Компания", invoice.CustomerName}, [2]string{"УНП", invoice.CustomerTaxId},
			[2]string{"Номер счёта", invoice.Number}, [2]string{"Сумма", amount})...)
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
	paidOn := payment.Date
	if date, err := time.Parse(time.DateOnly, payment.Date); err == nil {
		paidOn = date.Format("02.01.2006")
	}
	queueSalesAlert(fmt.Sprintf("Оплата по счёту подтверждена: %s, %s", stored.CustomerName, amount),
		append(lines, [2]string{"Компания", stored.CustomerName}, [2]string{"УНП", stored.CustomerTaxId},
			[2]string{"Номер счёта", stored.Number}, [2]string{"Поступило", amount},
			[2]string{"Платёжное поручение", payment.Order}, [2]string{"Дата платежа", paidOn})...)
}

func alertOrderCompleted(userID, quota int) {
	name, lines := alertUser(userID)
	amount := bynAmount(int64(math.Round(float64(quota) / common.QuotaPerUnit * 100)))
	queueSalesAlert(fmt.Sprintf("Заказ завершён вручную: %s, %s", name, amount),
		append(lines, [2]string{"Зачислено", amount})...)
}
