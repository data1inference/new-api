package model

import (
	"errors"
	"fmt"
	"html"
	"math"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	archiveSummaryHour = 9  // Minsk time, daily
	weeklyReportHour   = 21 // Minsk time, on Fridays
	// Longer lists are cut; the customers page shows everything.
	archiveSummaryLines = 200
)

// SalesReportState remembers the last period a report was made for, so that a
// restart neither repeats a report nor loses one.
type SalesReportState struct {
	Name  string `gorm:"primaryKey;type:varchar(32)"`
	Value string `gorm:"type:varchar(16)"`
}

// SalesArchivedCustomer marks an archived account that needs no further notice.
type SalesArchivedCustomer struct {
	UserId int `gorm:"primaryKey;autoIncrement:false"`
}

// isSalesTestUser reports whether the name is listed in SALES_ALERT_TEST_USERS,
// the comma separated accounts to leave out of archive notices and reports.
func isSalesTestUser(username string) bool {
	for name := range strings.SplitSeq(os.Getenv("SALES_ALERT_TEST_USERS"), ",") {
		if strings.EqualFold(strings.TrimSpace(name), username) {
			return true
		}
	}
	return false
}

// businessCustomers returns the company name and UNP of every account that
// holds company details or has had an invoice. All other accounts are private.
// Without ids it covers every account.
func businessCustomers(ids ...int) (map[int][2]string, error) {
	of := func() *gorm.DB {
		if len(ids) == 0 {
			return DB
		}
		return DB.Where("user_id IN ?", ids)
	}
	var invoices []Invoice
	if err := of().Select("user_id", "customer_name", "customer_tax_id").Order("id").Find(&invoices).Error; err != nil {
		return nil, err
	}
	var entities []LegalEntity
	if err := of().Select("user_id", "name", "tax_id").Find(&entities).Error; err != nil {
		return nil, err
	}
	business := make(map[int][2]string, len(invoices)+len(entities))
	for _, invoice := range invoices {
		business[invoice.UserId] = [2]string{invoice.CustomerName, invoice.CustomerTaxId}
	}
	for _, entity := range entities {
		business[entity.UserId] = [2]string{entity.Name, entity.TaxId}
	}
	return business, nil
}

// alertCustomerDeleted tells sales at once that a deleted account went to the
// archive.
func alertCustomerDeleted(userID int) {
	if _, enabled := GetSalesAlertMailbox(); !enabled {
		return
	}
	var user User
	if err := DB.Unscoped().Select("id", "username", "role").First(&user, userID).Error; err != nil {
		common.SysError("failed to read the user of a sales alert: " + err.Error())
		return
	}
	if user.Role != common.RoleCommonUser || isSalesTestUser(user.Username) {
		return
	}
	business, err := businessCustomers()
	if err != nil {
		common.SysError("failed to read the company of a sales alert: " + err.Error())
		return
	}
	kind, name := "Частный клиент", user.Username
	_, lines := alertUser(userID)
	if company, ok := business[userID]; ok {
		kind, name = "Бизнес-клиент", company[0]
		lines = append(lines, [2]string{"Компания", company[0]}, [2]string{"УНП", company[1]})
	}
	queueSalesAlert(fmt.Sprintf("%s перемещён в архив: %s", kind, name),
		append(lines, [2]string{"Причина", "учётная запись удалена"})...)
}

// RunSalesReports queues the archive summary and the weekly report when due.
func RunSalesReports(now time.Time) {
	if _, enabled := GetSalesAlertMailbox(); !enabled {
		return
	}
	if err := runArchiveSummary(now); err != nil {
		common.SysError("failed to make the archive summary: " + err.Error())
	}
	if err := runWeeklyReport(now); err != nil {
		common.SysError("failed to make the weekly report: " + err.Error())
	}
}

// lastReport returns the period last reported, empty before the first run.
func lastReport(name string) (string, error) {
	var state SalesReportState
	err := DB.Where("name = ?", name).First(&state).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return state.Value, err
}

func runArchiveSummary(now time.Time) error {
	due := now.In(InvoiceLocation).Add(-archiveSummaryHour * time.Hour).Format(time.DateOnly)
	last, err := lastReport("archive")
	if err != nil || last == due {
		return err
	}
	var users []User
	if err := DB.Select("id", "username").Where("role = ?", common.RoleCommonUser).Order("id").Find(&users).Error; err != nil {
		return err
	}
	var activeIDs, markedIDs []int
	if err := activeUserIDs(now).Find(&activeIDs).Error; err != nil {
		return err
	}
	if err := DB.Model(&SalesArchivedCustomer{}).Pluck("user_id", &markedIDs).Error; err != nil {
		return err
	}
	active := make(map[int]bool, len(activeIDs))
	for _, id := range activeIDs {
		active[id] = true
	}
	marked := make(map[int]bool, len(markedIDs))
	for _, id := range markedIDs {
		marked[id] = true
	}
	// Accounts that came back are reported again the next time they leave.
	var returned []int
	for _, id := range markedIDs {
		if active[id] {
			returned = append(returned, id)
		}
	}
	var moved []User
	var marks []SalesArchivedCustomer
	for _, user := range users {
		if !active[user.Id] && !marked[user.Id] {
			marks = append(marks, SalesArchivedCustomer{UserId: user.Id})
			if !isSalesTestUser(user.Username) {
				moved = append(moved, user)
			}
		}
	}
	// Accounts already archived at launch are only marked.
	if last == "" {
		moved = nil
	}
	var body strings.Builder
	if len(moved) > 0 {
		business, err := businessCustomers()
		if err != nil {
			return err
		}
		date := salesAlertDate(now)
		fmt.Fprintf(&body, "%s: %s<br>\n<p>Нет активности более 30 дней:</p>\n<ul>\n", date[0], date[1])
		for i, user := range moved {
			if i == archiveSummaryLines {
				fmt.Fprintf(&body, "<li>и ещё %d</li>\n", len(moved)-i)
				break
			}
			line := fmt.Sprintf("Частный клиент: %s (ID %d)", user.Username, user.Id)
			if company, ok := business[user.Id]; ok {
				line = fmt.Sprintf("Бизнес-клиент: %s (ID %d), %s, УНП %s", user.Username, user.Id, company[0], company[1])
			}
			fmt.Fprintf(&body, "<li>%s</li>\n", html.EscapeString(line))
		}
		body.WriteString("</ul>\n")
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		for chunk := range slices.Chunk(returned, 500) {
			if err := tx.Where("user_id IN ?", chunk).Delete(&SalesArchivedCustomer{}).Error; err != nil {
				return err
			}
		}
		if len(marks) > 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(marks, 500).Error; err != nil {
				return err
			}
		}
		if len(moved) > 0 {
			if err := storeSalesAlert(tx, now, fmt.Sprintf("Клиенты перемещены в архив: %d", len(moved)), body.String()); err != nil {
				return err
			}
		}
		return tx.Save(&SalesReportState{Name: "archive", Value: due}).Error
	})
}

// latestFriday returns the last Friday report time that is not after now.
func latestFriday(now time.Time) time.Time {
	local := now.In(InvoiceLocation)
	year, month, day := local.Date()
	back := (int(local.Weekday()) - int(time.Friday) + 7) % 7
	due := time.Date(year, month, day-back, weeklyReportHour, 0, 0, 0, InvoiceLocation)
	if due.After(local) {
		due = due.AddDate(0, 0, -7)
	}
	return due
}

func runWeeklyReport(now time.Time) error {
	due := latestFriday(now)
	period := due.Format(time.DateOnly)
	last, err := lastReport("weekly")
	if err != nil || last == period {
		return err
	}
	var body string
	// The first run only notes the date: the first report is the next Friday.
	if last != "" {
		if body, err = weeklyReport(due); err != nil {
			return err
		}
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		if body != "" {
			if err := storeSalesAlert(tx, now, "Еженедельный отчёт: "+due.Format("02.01.2006, 15:04"), body); err != nil {
				return err
			}
		}
		return tx.Save(&SalesReportState{Name: "weekly", Value: period}).Error
	})
}

type salesFigures struct {
	newPrivate, newBusiness, invoices          int64
	paidPrivate, paidBusiness, invoicedKopecks int64
}

// weeklyReport sums the 7 and 30 calendar days that end at due, leaving out
// administrators and test accounts.
func weeklyReport(due time.Time) (string, error) {
	var users []User
	if err := DB.Unscoped().Select("id", "username", "role", "created_at", "deleted_at").Find(&users).Error; err != nil {
		return "", err
	}
	business, err := businessCustomers()
	if err != nil {
		return "", err
	}
	excluded, deleted := map[int]bool{}, map[int]bool{}
	present := make(map[int]bool, len(users))
	for _, user := range users {
		present[user.Id] = true
		excluded[user.Id] = user.Role != common.RoleCommonUser || isSalesTestUser(user.Username)
		deleted[user.Id] = user.DeletedAt.Valid
	}
	var invoices []Invoice
	if err := DB.Select("user_id", "status", "amount_kopecks", "paid_kopecks", "payment_date", "issued_at", "valid_until").
		Where("status <> ?", InvoiceStatusDeleted).Find(&invoices).Error; err != nil {
		return "", err
	}
	year, month, day := due.Date()
	starts := [2]time.Time{
		time.Date(year, month, day-6, 0, 0, 0, 0, InvoiceLocation),
		time.Date(year, month, day-29, 0, 0, 0, 0, InvoiceLocation),
	}
	var topUps []TopUp
	if err := DB.Select("user_id", "money", "complete_time").
		Where("status = ? AND payment_method <> ? AND complete_time >= ? AND complete_time <= ?", common.TopUpStatusSuccess, PaymentMethodBalance, starts[1].Unix(), due.Unix()).
		Find(&topUps).Error; err != nil {
		return "", err
	}

	var figures [2]salesFigures
	var unpaid, unpaidKopecks, overdue int64
	for i, start := range starts {
		total := &figures[i]
		within := func(at int64) bool { return at >= start.Unix() && at <= due.Unix() }
		for _, user := range users {
			if excluded[user.Id] || !within(user.CreatedAt) {
				continue
			}
			if _, ok := business[user.Id]; ok {
				total.newBusiness++
			} else {
				total.newPrivate++
			}
		}
		for _, topUp := range topUps {
			if excluded[topUp.UserId] || !within(topUp.CompleteTime) {
				continue
			}
			kopecks := int64(math.Round(topUp.Money * 100))
			if _, ok := business[topUp.UserId]; ok {
				total.paidBusiness += kopecks
			} else {
				total.paidPrivate += kopecks
			}
		}
		for _, invoice := range invoices {
			if excluded[invoice.UserId] {
				continue
			}
			if within(invoice.IssuedAt) {
				total.invoices++
				total.invoicedKopecks += invoice.AmountKopecks
			}
			if invoice.Status == InvoiceStatusPaid && invoice.PaymentDate >= start.Format(time.DateOnly) && invoice.PaymentDate <= due.Format(time.DateOnly) {
				total.paidBusiness += invoice.PaidKopecks
			}
		}
	}
	for _, invoice := range invoices {
		// The invoice of a deleted account can no longer be confirmed.
		if invoice.Status != InvoiceStatusUnpaid || excluded[invoice.UserId] || deleted[invoice.UserId] || !present[invoice.UserId] {
			continue
		}
		unpaid++
		unpaidKopecks += invoice.AmountKopecks
		if invoice.ValidUntil < due.Unix() {
			overdue++
		}
	}

	var body strings.Builder
	body.WriteString("<table border=\"1\" cellpadding=\"6\" cellspacing=\"0\">\n")
	row := func(label, week, month string) {
		fmt.Fprintf(&body, "<tr><td>%s</td><td align=\"right\">%s</td><td align=\"right\">%s</td></tr>\n", label, week, month)
	}
	row("<b>Показатель</b>", "<b>7 дней</b>", "<b>30 дней</b>")
	week, monthly := figures[0], figures[1]
	row("Новые частные клиенты", fmt.Sprint(week.newPrivate), fmt.Sprint(monthly.newPrivate))
	row("Новые бизнес-клиенты", fmt.Sprint(week.newBusiness), fmt.Sprint(monthly.newBusiness))
	row("Оплачено частными клиентами", bynAmount(week.paidPrivate), bynAmount(monthly.paidPrivate))
	row("Оплачено бизнес-клиентами", bynAmount(week.paidBusiness), bynAmount(monthly.paidBusiness))
	row("Выставлено счетов", fmt.Sprint(week.invoices), fmt.Sprint(monthly.invoices))
	row("Сумма выставленных счетов", bynAmount(week.invoicedKopecks), bynAmount(monthly.invoicedKopecks))
	fmt.Fprintf(&body, "</table>\n<p>Неоплаченные счета на дату отчёта: %d на сумму %s, из них с истёкшим сроком: %d.</p>\n",
		unpaid, bynAmount(unpaidKopecks), overdue)
	body.WriteString("<p>Без администраторов и тестовых учётных записей.</p>\n")
	return body.String(), nil
}
