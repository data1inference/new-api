package controller

import (
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/invoicepdf"
	"github.com/QuantumNous/new-api/pkg/xlsx"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// Rubles with up to two decimals, written with a dot or a comma.
var invoiceAmountPattern = regexp.MustCompile(`^([0-9]{1,7})(?:[.,]([0-9]{1,2}))?$`)

// parseKopecks reads an amount in rubles and returns 0 when it is not one.
func parseKopecks(amount string) int64 {
	parts := invoiceAmountPattern.FindStringSubmatch(strings.TrimSpace(amount))
	if parts == nil {
		return 0
	}
	// The pattern bounds both numbers, so parsing cannot fail.
	rubles, _ := strconv.ParseInt(parts[1], 10, 64)
	fraction, _ := strconv.ParseInt((parts[2] + "00")[:2], 10, 64)
	return rubles*100 + fraction
}

func CreateSelfInvoice(c *gin.Context) {
	var request struct {
		Amount string `json:"amount"`
	}
	if err := common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<10), &request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	kopecks := parseKopecks(request.Amount)
	if kopecks < model.InvoiceMinKopecks || kopecks > model.InvoiceMaxKopecks {
		common.ApiErrorT(c, "Enter an amount from 50 to 10,000 BYN")
		return
	}
	userID := c.GetInt("id")
	invoice, err := model.CreateInvoice(userID, kopecks, time.Now(), renderInvoice)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordUserSecurityAudit(c, userID, "user.invoice_create", map[string]any{"number": invoice.Number})
	common.ApiSuccess(c, invoice)
}

// renderInvoice writes the customer's saved details into the document.
func renderInvoice(invoice *model.Invoice, entity *model.LegalEntity) ([]byte, error) {
	address := func(a model.LegalEntityAddress) string {
		country := "Республика Беларусь"
		if a.Country != "BY" {
			country = a.Country
			if region, err := language.ParseRegion(a.Country); err == nil {
				country = display.Regions(language.Russian).Name(region)
			}
		}
		return strings.Join([]string{country, a.PostalCode, a.City, a.Street}, ", ")
	}
	details := []string{"УНП " + entity.TaxId, address(entity.LegalAddress)}
	if !entity.PostalAsLegal {
		details = append(details, "Почтовый адрес: "+address(entity.PostalAddress))
	}
	// Contacts follow the address, apart from the bank details.
	contacts := slices.DeleteFunc([]string{entity.Email, entity.Phone}, func(value string) bool { return value == "" })
	if len(contacts) > 0 {
		details = append(details, strings.Join(contacts, ", "))
	}
	details = append(details, "", "Р/с "+entity.BankAccount+" в "+entity.BankName+", БИК "+entity.BankBic)
	return invoicepdf.Render(invoicepdf.Invoice{
		Number:        invoice.Number,
		IssuedOn:      time.Unix(invoice.IssuedAt, 0).In(model.InvoiceLocation),
		ValidUntil:    time.Unix(invoice.ValidUntil, 0).In(model.InvoiceLocation),
		AmountKopecks: invoice.AmountKopecks,
		Buyer:         invoicepdf.Party{Name: entity.Name, Details: details},
	})
}

func GetSelfInvoices(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	invoices, total, err := model.ListInvoices(c.GetInt("id"), c.Query("sort"), c.Query("order") == "asc", pageInfo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(invoices)
	common.ApiSuccess(c, pageInfo)
}

func GetSelfInvoicePDF(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	invoice, err := model.GetInvoiceDocument(c.GetInt("id"), id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": "invoice-" + invoice.Number + ".pdf"}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/pdf", invoice.PDF)
}

func DeleteSelfInvoice(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	userID := c.GetInt("id")
	number, err := model.DeleteInvoice(userID, id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordUserSecurityAudit(c, userID, "user.invoice_delete", map[string]any{"number": number})
	common.ApiSuccess(c, nil)
}

// GetAllInvoices lists one tab of the business customers' invoices.
func GetAllInvoices(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	filter := model.InvoiceFilter{
		Archive: c.Query("tab") == "archive", Keyword: strings.TrimSpace(c.Query("keyword")),
		Sort: c.Query("sort"), Ascending: c.Query("order") == "asc",
	}
	invoices, total, totals, err := model.ListAllInvoices(filter, time.Now(), pageInfo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": invoices, "total": total, "totals": totals})
}

// GetPrivatePayments lists one tab of the private customers' online payments.
func GetPrivatePayments(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	payments, total, totals, err := model.ListPrivatePayments(c.Query("tab") == "archive", time.Now(), pageInfo)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{"items": payments, "total": total, "totals": totals})
}

// ExportCustomerRecords sends every invoice and private payment to the
// accountant as an Excel workbook, in Russian.
func ExportCustomerRecords(c *gin.Context) {
	now := time.Now()
	invoices, payments, err := model.ExportCustomerRecords(now)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	day := func(seconds int64) xlsx.Date {
		if seconds == 0 {
			return xlsx.Date{}
		}
		return xlsx.Date(time.Unix(seconds, 0).In(model.InvoiceLocation))
	}
	invoiceRows := [][]any{{"Заказчик", "УНП", "Номер счета", "Сумма, BYN", "Дата выставления", "Действителен до", "Статус", "Оплачено, BYN", "Дата оплаты", "Платежное поручение", "Аккаунт"}}
	for _, invoice := range invoices {
		status := "Ожидает оплаты"
		switch {
		case invoice.Status == model.InvoiceStatusPaid:
			status = "Оплачен"
		case invoice.Status == model.InvoiceStatusDeleted:
			status = "Удален"
		case invoice.ValidUntil < now.Unix():
			status = "Не оплачен в срок"
		}
		account := "Архив"
		if invoice.AccountDeleted {
			account = "Удален"
		} else if invoice.Active {
			account = "Активный"
		}
		paid := any("")
		var paymentDate xlsx.Date
		if invoice.Status == model.InvoiceStatusPaid {
			paid = xlsx.Money(invoice.PaidKopecks)
			if date, err := time.ParseInLocation(time.DateOnly, invoice.PaymentDate, model.InvoiceLocation); err == nil {
				paymentDate = xlsx.Date(date)
			}
		}
		invoiceRows = append(invoiceRows, []any{invoice.Company, invoice.CustomerTaxId, invoice.Number, xlsx.Money(invoice.AmountKopecks),
			day(invoice.IssuedAt), day(invoice.ValidUntil), status, paid, paymentDate, invoice.PaymentOrder, account})
	}
	paymentRows := [][]any{{"Пользователь", "ID пользователя", "Сумма, BYN", "Дата оплаты", "Способ оплаты", "Номер заказа"}}
	for _, payment := range payments {
		paymentRows = append(paymentRows, []any{payment.Username, payment.UserId, xlsx.Money(payment.Kopecks), day(payment.PaidAt), payment.Method, payment.TradeNo})
	}
	file, err := xlsx.Write([]xlsx.Sheet{{Name: "Счета", Rows: invoiceRows}, {Name: "Частные лица", Rows: paymentRows}})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "customer.export", map[string]any{"invoices": len(invoices), "payments": len(payments)})
	name := "data1-payments-" + now.In(model.InvoiceLocation).Format(time.DateOnly) + ".xlsx"
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", file)
}

// ConfirmInvoicePayment credits a bank payment. It moves money, so it needs a
// fresh two-factor or Passkey proof bound to exactly these details.
func ConfirmInvoicePayment(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	var request struct {
		Amount       string `json:"amount"`
		PaymentOrder string `json:"payment_order"`
		PaymentDate  string `json:"payment_date"`
	}
	if err != nil || common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<10), &request) != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	payment := model.InvoicePayment{Kopecks: parseKopecks(request.Amount), Order: strings.TrimSpace(request.PaymentOrder), Date: request.PaymentDate}
	if payment.Kopecks <= 0 || payment.Kopecks > model.InvoiceMaxKopecks {
		common.ApiErrorT(c, "Enter the amount received, up to 10,000 BYN")
		return
	}
	if payment.Order == "" || utf8.RuneCountInString(payment.Order) > 50 || strings.IndexFunc(payment.Order, unicode.IsControl) >= 0 {
		common.ApiErrorT(c, "Enter the payment order number")
		return
	}
	date, err := time.ParseInLocation(time.DateOnly, payment.Date, model.InvoiceLocation)
	if err != nil || date.After(time.Now()) {
		common.ApiErrorT(c, "Enter the payment date")
		return
	}
	proofContext := service.InvoicePaymentContext{InvoiceID: id, AmountKopecks: payment.Kopecks, PaymentOrder: payment.Order, PaymentDate: payment.Date}
	payload, err := common.Marshal(proofContext)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	authorization := middleware.RequireSecurityProof(c, service.VerificationOperation{Scope: service.VerificationScopeInvoicePaymentConfirm, Context: payload})
	if authorization == nil {
		return
	}
	invoice, err := model.ConfirmInvoicePayment(id, payment, c.GetInt("id"), c.ClientIP())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAuditFor(c, invoice.UserId, "invoice.payment_confirm", map[string]any{
		"number": invoice.Number, "amount": fmt.Sprintf("%.2f", float64(payment.Kopecks)/100), "verification_method": authorization.Method,
	})
	common.ApiSuccess(c, nil)
}
