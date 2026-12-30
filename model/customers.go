package model

import (
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// CustomerActiveFor is how long after their last sign of life an account stays
// among the active customers of the administrator's lists.
const CustomerActiveFor = 30 * 24 * time.Hour

// activeUserIDs selects the accounts that are not deleted and, since the
// cutoff, registered, signed in, used the API, issued or paid an invoice, or
// paid online. Signing in alone would miss customers who only call the API.
func activeUserIDs(now time.Time) *gorm.DB {
	since := now.Add(-CustomerActiveFor).Unix()
	ids := func(table any, condition string) *gorm.DB {
		return DB.Unscoped().Model(table).Select("user_id").Where(condition, since)
	}
	return DB.Model(&User{}).Select("id").Where(
		"created_at > ? OR last_login_at > ? OR id IN (?) OR id IN (?) OR id IN (?) OR id IN (?) OR id IN (?)",
		since, since,
		ids(&Token{}, "accessed_time > ?"),
		ids(&UserSession{}, "last_active_at > ?"),
		ids(&Invoice{}, "issued_at > ?"),
		ids(&Invoice{}, "paid_at > ?"),
		ids(&TopUp{}, "complete_time > ?"),
	)
}

func inTab(query *gorm.DB, archive bool, now time.Time) *gorm.DB {
	if archive {
		return query.Where("user_id NOT IN (?)", activeUserIDs(now))
	}
	return query.Where("user_id IN (?)", activeUserIDs(now))
}

// existingUserIDs returns which of the accounts are not deleted.
func existingUserIDs(ids []int) (map[int]bool, error) {
	var found []int
	if len(ids) > 0 {
		if err := DB.Model(&User{}).Where("id IN ?", ids).Pluck("id", &found).Error; err != nil {
			return nil, err
		}
	}
	existing := make(map[int]bool, len(found))
	for _, id := range found {
		existing[id] = true
	}
	return existing, nil
}

const legalForms = `(?:общество с (?:ограниченной|дополнительной) ответственностью|` +
	`(?:частное )?(?:(?:производственное|торговое|транспортное|строительное|научно-производственное) )*(?:частное )?унитарное предприятие|` +
	`(?:открытое |закрытое )?акционерное общество|индивидуальный предприниматель|совместное общество с ограниченной ответственностью|` +
	`иностранное общество с ограниченной ответственностью|сооо|иооо|ооо|одо|оао|зао|пао|чтуп|чпуп|чуп|руп|куп|уп|ип|ао|таа|llc|ltd\.?)`

var (
	legalFormBefore = regexp.MustCompile(`(?i)^\s*(?:сп )?` + legalForms + `[\s"«“]+`)
	legalFormAfter  = regexp.MustCompile(`(?i)[\s"»”,]+` + legalForms + `\s*$`)
)

// quotesPair reports whether every closing quote inside follows its opening
// one, so that the outer pair belongs together. In «А» и «Б» it does not.
func quotesPair(inner, opening, closing string) bool {
	if opening == closing {
		return !strings.Contains(inner, closing)
	}
	depth := 0
	for _, r := range inner {
		switch string(r) {
		case opening:
			depth++
		case closing:
			depth--
		}
		if depth < 0 {
			return false
		}
	}
	return depth == 0
}

// shortLegalName drops the type of the entity: ООО «Ромашка» is Ромашка. For a
// sole proprietor the person's name remains.
func shortLegalName(name string) string {
	short := legalFormBefore.ReplaceAllStringFunc(name, func(match string) string {
		// Keep the opening quote for the trim below.
		return match[len(strings.TrimRight(match, `"«“`)):]
	})
	if short == name {
		short = legalFormAfter.ReplaceAllStringFunc(name, func(match string) string {
			return match[:len(match)-len(strings.TrimLeft(match, `"»”`))]
		})
	}
	short = strings.TrimSpace(short)
	for _, quotes := range [][2]string{{"«", "»"}, {`"`, `"`}, {"“", "”"}} {
		inner, opened := strings.CutPrefix(short, quotes[0])
		inner, closed := strings.CutSuffix(inner, quotes[1])
		if opened && closed && quotesPair(inner, quotes[0], quotes[1]) {
			short = strings.TrimSpace(inner)
			break
		}
	}
	if short == "" {
		return name
	}
	return short
}

// setCustomer copies what the administrator sorts and searches by from the
// buyer. The key is lower-cased here because SQLite cannot do it for Cyrillic.
func (invoice *Invoice) setCustomer(buyer *LegalEntity) {
	invoice.CustomerName = shortLegalName(buyer.Name)
	invoice.CustomerKey = strings.ToLower(invoice.CustomerName)
	invoice.CustomerTaxId = buyer.TaxId
}

// fillInvoiceCustomers completes invoices issued before those columns existed.
func fillInvoiceCustomers() error {
	var invoices []Invoice
	if err := DB.Select("id", "buyer").Where("(customer_key IS NULL OR customer_key = ?) AND buyer <> ?", "", "").Find(&invoices).Error; err != nil {
		return err
	}
	for _, invoice := range invoices {
		var buyer LegalEntity
		if err := common.UnmarshalJsonStr(invoice.Buyer, &buyer); err != nil {
			return err
		}
		invoice.setCustomer(&buyer)
		if err := DB.Model(&Invoice{}).Where("id = ?", invoice.Id).Updates(map[string]any{
			"customer_name": invoice.CustomerName, "customer_key": invoice.CustomerKey, "customer_tax_id": invoice.CustomerTaxId,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

const (
	CustomerTypePrivate  = "private"
	CustomerTypeBusiness = "business"
)

// FillUserCustomers sets the customer type and company of ordinary accounts for
// the administrator's user list.
func FillUserCustomers(users []*User) error {
	ids := make([]int, 0, len(users))
	for _, user := range users {
		if user.Role == common.RoleCommonUser {
			ids = append(ids, user.Id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if err := fillInvoiceCustomers(); err != nil {
		return err
	}
	business, err := businessCustomers(ids...)
	if err != nil {
		return err
	}
	for _, user := range users {
		if user.Role != common.RoleCommonUser {
			continue
		}
		user.CustomerType = CustomerTypePrivate
		if company, ok := business[user.Id]; ok {
			user.CustomerType = CustomerTypeBusiness
			user.Company, user.CompanyTaxId = shortLegalName(company[0]), company[1]
		}
	}
	return nil
}

// userIDsByCompany finds the accounts whose company name or UNP contains the
// keyword. Matching happens here because SQLite cannot lower-case Cyrillic.
func userIDsByCompany(keyword string) ([]int, error) {
	keyword = strings.ToLower(strings.TrimSpace(keyword))
	if keyword == "" {
		return nil, nil
	}
	if err := fillInvoiceCustomers(); err != nil {
		return nil, err
	}
	business, err := businessCustomers()
	if err != nil {
		return nil, err
	}
	var ids []int
	for id, company := range business {
		if strings.Contains(strings.ToLower(company[0]), keyword) || strings.Contains(strings.ToLower(company[1]), keyword) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// AdminInvoice is an invoice as the administrator who confirms payments sees it.
type AdminInvoice struct {
	Id             int    `json:"id"`
	Number         string `json:"number"`
	AmountKopecks  int64  `json:"amount_kopecks"`
	PaidKopecks    int64  `json:"paid_kopecks"`
	Status         string `json:"status"`
	IssuedAt       int64  `json:"issued_at"`
	ValidUntil     int64  `json:"valid_until"`
	PaymentOrder   string `json:"payment_order"`
	PaymentDate    string `json:"payment_date"`
	CustomerName   string `json:"customer_name"`
	CustomerTaxId  string `json:"customer_tax_id"`
	AccountDeleted bool   `json:"account_deleted"`
}

// InvoiceTotals sums a whole tab. Deleted invoices were never billed, so they
// do not count towards the number or amount of invoices.
type InvoiceTotals struct {
	Customers     int64 `json:"customers"`
	Invoices      int64 `json:"invoices"`
	AmountKopecks int64 `json:"amount_kopecks"`
	PaidKopecks   int64 `json:"paid_kopecks"`
}

type InvoiceFilter struct {
	Archive   bool
	Keyword   string // part of the customer name, tax ID or invoice number
	Sort      string // customer, number, amount or issued
	Ascending bool
}

var adminInvoiceOrders = map[string][]string{
	"customer": {"customer_key", "id"},
	"issued":   invoiceOrders["issued"],
	"number":   invoiceOrders["number"],
	"amount":   invoiceOrders["amount"],
}

// ListAllInvoices returns one tab of the invoices of every account.
func ListAllInvoices(filter InvoiceFilter, now time.Time, pageInfo *common.PageInfo) ([]AdminInvoice, int64, InvoiceTotals, error) {
	var totals InvoiceTotals
	if err := fillInvoiceCustomers(); err != nil {
		return nil, 0, totals, err
	}
	matching := func() *gorm.DB {
		query := inTab(DB.Model(&Invoice{}), filter.Archive, now)
		if filter.Keyword != "" {
			like := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(filter.Keyword)) + "%"
			query = query.Where("(customer_key LIKE ? ESCAPE '!' OR customer_tax_id LIKE ? ESCAPE '!' OR number LIKE ? ESCAPE '!')", like, like, like)
		}
		return query
	}
	var total int64
	if err := matching().Count(&total).Error; err != nil {
		return nil, 0, totals, err
	}
	if err := matching().Select("COUNT(DISTINCT customer_tax_id) AS customers, "+
		"COALESCE(SUM(CASE WHEN status <> ? THEN 1 ELSE 0 END), 0) AS invoices, "+
		"COALESCE(SUM(CASE WHEN status <> ? THEN amount_kopecks ELSE 0 END), 0) AS amount_kopecks, "+
		"COALESCE(SUM(paid_kopecks), 0) AS paid_kopecks", InvoiceStatusDeleted, InvoiceStatusDeleted).Scan(&totals).Error; err != nil {
		return nil, 0, totals, err
	}
	columns, known := adminInvoiceOrders[filter.Sort]
	if !known {
		columns = adminInvoiceOrders["issued"]
	}
	query := matching().Omit("pdf", "buyer")
	for _, column := range columns {
		query = query.Order(clause.OrderByColumn{Column: clause.Column{Name: column}, Desc: !filter.Ascending})
	}
	var invoices []Invoice
	if err := query.Limit(pageInfo.GetPageSize()).Offset(pageInfo.GetStartIdx()).Find(&invoices).Error; err != nil {
		return nil, 0, totals, err
	}
	ids := make([]int, len(invoices))
	for i, invoice := range invoices {
		ids[i] = invoice.UserId
	}
	existing, err := existingUserIDs(ids)
	if err != nil {
		return nil, 0, totals, err
	}
	rows := make([]AdminInvoice, 0, len(invoices))
	for _, invoice := range invoices {
		rows = append(rows, AdminInvoice{
			Id: invoice.Id, Number: invoice.Number,
			AmountKopecks: invoice.AmountKopecks, PaidKopecks: invoice.PaidKopecks,
			Status: invoice.Status, IssuedAt: invoice.IssuedAt, ValidUntil: invoice.ValidUntil,
			PaymentOrder: invoice.PaymentOrder, PaymentDate: invoice.PaymentDate,
			CustomerName: invoice.CustomerName, CustomerTaxId: invoice.CustomerTaxId,
			AccountDeleted: !existing[invoice.UserId],
		})
	}
	return rows, total, totals, nil
}

// PrivatePayment is a successful online payment of a private customer.
type PrivatePayment struct {
	Id             int    `json:"id"`
	UserId         int    `json:"user_id"`
	Username       string `json:"username"` // empty once the account is erased
	AccountDeleted bool   `json:"account_deleted"`
	Kopecks        int64  `json:"amount_kopecks"`
	PaidAt         int64  `json:"paid_at"`
	Method         string `json:"method"`
	TradeNo        string `json:"trade_no"`
}

type PrivateTotals struct {
	Customers   int64 `json:"customers"`
	PaidKopecks int64 `json:"paid_kopecks"`
}

// privatePayments selects the successful payments of accounts that have never
// had an invoice and hold no company details.
func privatePayments() *gorm.DB {
	return DB.Model(&TopUp{}).Where("status = ?", common.TopUpStatusSuccess).
		Where("user_id NOT IN (?)", DB.Model(&Invoice{}).Select("user_id")).
		Where("user_id NOT IN (?)", DB.Model(&LegalEntity{}).Select("user_id"))
}

func privatePaymentRows(topUps []TopUp) ([]PrivatePayment, error) {
	ids := make([]int, len(topUps))
	for i, topUp := range topUps {
		ids[i] = topUp.UserId
	}
	var users []User
	if len(ids) > 0 {
		if err := DB.Unscoped().Select("id", "username", "deleted_at").Where("id IN ?", ids).Find(&users).Error; err != nil {
			return nil, err
		}
	}
	byID := make(map[int]User, len(users))
	for _, user := range users {
		byID[user.Id] = user
	}
	rows := make([]PrivatePayment, 0, len(topUps))
	for _, topUp := range topUps {
		user, found := byID[topUp.UserId]
		rows = append(rows, PrivatePayment{
			Id: topUp.Id, UserId: topUp.UserId, Username: user.Username,
			AccountDeleted: !found || user.DeletedAt.Valid,
			Kopecks:        int64(math.Round(topUp.Money * 100)), PaidAt: topUp.CompleteTime,
			Method: topUp.PaymentMethod, TradeNo: topUp.TradeNo,
		})
	}
	return rows, nil
}

// ListPrivatePayments returns one tab of them, newest first.
func ListPrivatePayments(archive bool, now time.Time, pageInfo *common.PageInfo) ([]PrivatePayment, int64, PrivateTotals, error) {
	var totals PrivateTotals
	matching := func() *gorm.DB { return inTab(privatePayments(), archive, now) }
	var total int64
	if err := matching().Count(&total).Error; err != nil {
		return nil, 0, totals, err
	}
	var sums struct {
		Customers int64
		Money     float64
	}
	if err := matching().Select("COUNT(DISTINCT user_id) AS customers, COALESCE(SUM(money), 0) AS money").Scan(&sums).Error; err != nil {
		return nil, 0, totals, err
	}
	totals = PrivateTotals{Customers: sums.Customers, PaidKopecks: int64(math.Round(sums.Money * 100))}
	var topUps []TopUp
	if err := matching().Order("complete_time desc").Order("id desc").
		Limit(pageInfo.GetPageSize()).Offset(pageInfo.GetStartIdx()).Find(&topUps).Error; err != nil {
		return nil, 0, totals, err
	}
	rows, err := privatePaymentRows(topUps)
	return rows, total, totals, err
}

// InvoiceRecord is one invoice with the full details for the accountant.
type InvoiceRecord struct {
	Invoice
	Company        string
	Active         bool
	AccountDeleted bool
}

// ExportCustomerRecords returns every invoice and private payment, both tabs.
func ExportCustomerRecords(now time.Time) ([]InvoiceRecord, []PrivatePayment, error) {
	if err := fillInvoiceCustomers(); err != nil {
		return nil, nil, err
	}
	var invoices []Invoice
	if err := DB.Omit("pdf").Order("issued_at").Order("id").Find(&invoices).Error; err != nil {
		return nil, nil, err
	}
	var active []int
	if err := activeUserIDs(now).Find(&active).Error; err != nil {
		return nil, nil, err
	}
	isActive := make(map[int]bool, len(active))
	for _, id := range active {
		isActive[id] = true
	}
	var all []int
	if err := DB.Model(&User{}).Pluck("id", &all).Error; err != nil {
		return nil, nil, err
	}
	exists := make(map[int]bool, len(all))
	for _, id := range all {
		exists[id] = true
	}
	records := make([]InvoiceRecord, 0, len(invoices))
	for _, invoice := range invoices {
		var buyer LegalEntity
		if err := common.UnmarshalJsonStr(invoice.Buyer, &buyer); err != nil {
			return nil, nil, err
		}
		records = append(records, InvoiceRecord{
			Invoice: invoice, Company: buyer.Name,
			Active: isActive[invoice.UserId], AccountDeleted: !exists[invoice.UserId],
		})
	}
	var topUps []TopUp
	if err := privatePayments().Order("complete_time").Order("id").Find(&topUps).Error; err != nil {
		return nil, nil, err
	}
	payments, err := privatePaymentRows(topUps)
	return records, payments, err
}
