package controller

import (
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/invoicepdf"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// Rubles with up to two decimals, written with a dot or a comma.
var invoiceAmountPattern = regexp.MustCompile(`^([0-9]{1,7})(?:[.,]([0-9]{1,2}))?$`)

func CreateSelfInvoice(c *gin.Context) {
	var request struct {
		Amount string `json:"amount"`
	}
	if err := common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<10), &request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	parts := invoiceAmountPattern.FindStringSubmatch(strings.TrimSpace(request.Amount))
	var kopecks int64
	if parts != nil {
		// The pattern bounds both numbers, so parsing cannot fail.
		rubles, _ := strconv.ParseInt(parts[1], 10, 64)
		fraction, _ := strconv.ParseInt((parts[2] + "00")[:2], 10, 64)
		kopecks = rubles*100 + fraction
	}
	if kopecks < model.InvoiceMinKopecks || kopecks > model.InvoiceMaxKopecks {
		common.ApiErrorT(c, "Enter an amount from 50 to 1,000,000 BYN")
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
	invoices, total, err := model.ListInvoices(c.GetInt("id"), pageInfo)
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
