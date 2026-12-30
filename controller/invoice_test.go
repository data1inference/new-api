package controller

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/invoicepdf"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestInvoiceAmountInWords(t *testing.T) {
	for kopecks, want := range map[int64]string{
		5000:        "пятьдесят белорусских рублей 00 копеек",
		10101:       "сто один белорусский рубль 01 копейка",
		100000:      "одна тысяча белорусских рублей 00 копеек",
		221222:      "две тысячи двести двенадцать белорусских рублей 22 копейки",
		100_000_000: "один миллион белорусских рублей 00 копеек",
	} {
		assert.Equal(t, want, invoicepdf.AmountInWords(kopecks))
	}
}

func TestInvoiceLifecycle(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := os.Getenv("TEST_" + strings.ToUpper(dialect) + "_DSN")
			var driver gorm.Dialector
			switch {
			case dialect == "sqlite":
				driver = sqlite.Open("file:invoices?mode=memory&cache=shared")
			case dsn == "":
				t.Skip("no test database configured")
			case dialect == "mysql":
				driver = mysql.Open(dsn)
			default:
				driver = postgres.Open(dsn)
			}
			testInvoiceLifecycle(t, dialect, driver)
		})
	}
}

func testInvoiceLifecycle(t *testing.T, dialect string, driver gorm.Dialector) {
	t.Setenv("SALES_ALERT_SMTP_USER", "alerts@example.test")
	t.Setenv("SALES_ALERT_SMTP_PASSWORD", "secret")
	t.Setenv("SALES_ALERT_TO", "sales@example.test")
	db, err := gorm.Open(driver, &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	if dialect == "sqlite" {
		sqlDB.SetMaxOpenConns(1)
	}
	previousDB, previousLogDB, previousType := model.DB, model.LOG_DB, common.MainDatabaseType()
	model.DB, model.LOG_DB = db, db
	common.SetMainDatabaseType(common.DatabaseType(dialect))
	common.RedisEnabled = false
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() {
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetMainDatabaseType(previousType)
		require.NoError(t, sqlDB.Close())
	})
	tables := []any{&model.User{}, &model.LegalEntity{}, &model.Invoice{}, &model.InvoiceCounter{}, &model.SalesAlert{}, &model.SalesReportState{}, &model.SalesArchivedCustomer{}, &model.AuditLog{},
		&model.UserAccessToken{}, &model.TwoFABackupCode{}, &model.TwoFA{}, &model.UserSession{}, &model.AuthFlow{},
		&model.PasskeyCredential{}, &model.Token{}, &model.ExternalIdentityClaim{}, &model.UserOAuthBinding{}, &model.PriceChangeNotice{}, &model.TopUp{}, &model.Log{}}
	require.NoError(t, db.Migrator().DropTable(tables...))
	// Twice: a restart must not fail on the existing schema.
	require.NoError(t, db.AutoMigrate(tables...))
	require.NoError(t, db.AutoMigrate(tables...))

	company := func(username string) int {
		user := model.User{Username: username, Password: "password123", AffCode: username}
		require.NoError(t, db.Create(&user).Error)
		require.NoError(t, db.Create(&model.LegalEntity{
			UserId: user.Id, Name: `ООО «` + strings.Repeat("Длинное название ", 12) + `»`, TaxId: "100582333",
			LegalAddress:  model.LegalEntityAddress{Street: "ул. Советская, 9", PostalCode: "220030", City: "Минск", Country: "BY"},
			PostalAddress: model.LegalEntityAddress{Street: "Тверская, 1 漢", PostalCode: "125009", City: "Москва", Country: "RU"},
			BankAccount:   "BY13NBRB3600900000002Z00AB00", BankName: "Национальный банк", BankBic: "NBRBBY2X",
		}).Error)
		return user.Id
	}
	owner, other := company("owner"), company("other")

	call := func(handler gin.HandlerFunc, userID int, id int, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(id)}}
		c.Set("id", userID)
		handler(c)
		return recorder
	}
	succeeded := func(recorder *httptest.ResponseRecorder) bool {
		var reply struct {
			Success bool `json:"success"`
		}
		require.NoError(t, common.DecodeJson(recorder.Body, &reply))
		return reply.Success
	}

	for _, amount := range []string{"49.99", "10000.01", "-50", "50.001", "1e3", ""} {
		assert.False(t, succeeded(call(CreateSelfInvoice, owner, 0, `{"amount":"`+amount+`"}`)), amount)
	}
	assert.False(t, succeeded(call(CreateSelfInvoice, 999, 0, `{"amount":"50"}`)), "no company details")

	require.True(t, succeeded(call(CreateSelfInvoice, owner, 0, `{"amount":"50,5"}`)))
	var first model.Invoice
	require.NoError(t, db.First(&first).Error)
	year := time.Now().In(model.InvoiceLocation).Year()
	assert.Equal(t, strconv.Itoa(year)+"-0001", first.Number)
	assert.EqualValues(t, 5050, first.AmountKopecks)

	download := call(GetSelfInvoicePDF, owner, first.Id, "")
	assert.True(t, bytes.HasPrefix(download.Body.Bytes(), []byte("%PDF")))
	assert.Equal(t, "application/pdf", download.Header().Get("Content-Type"))

	// Another account can neither read nor delete it.
	assert.False(t, succeeded(call(GetSelfInvoicePDF, other, first.Id, "")))
	assert.False(t, succeeded(call(DeleteSelfInvoice, other, first.Id, "")))

	require.True(t, succeeded(call(DeleteSelfInvoice, owner, first.Id, "")))
	assert.False(t, succeeded(call(GetSelfInvoicePDF, owner, first.Id, "")))
	assert.False(t, succeeded(call(DeleteSelfInvoice, owner, first.Id, "")))

	// A failed drawing leaves no gap, and a deleted number is not reused.
	_, err = model.CreateInvoice(owner, 5000, time.Now(), func(*model.Invoice, *model.LegalEntity) ([]byte, error) {
		return nil, assert.AnError
	})
	require.ErrorIs(t, err, assert.AnError)
	require.True(t, succeeded(call(CreateSelfInvoice, owner, 0, `{"amount":"50"}`)))

	invoices, total, err := model.ListInvoices(owner, "", false, &common.PageInfo{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	assert.Equal(t, strconv.Itoa(year)+"-0002", invoices[0].Number)
	assert.Equal(t, model.InvoiceStatusDeleted, invoices[1].Status)

	// Deleted invoices do not count towards the limits of 24 hours: one of 50 BYN
	// is left, so 9950 BYN more fits and a kopeck above it does not.
	_, err = model.CreateInvoice(owner, 995001, time.Now(), renderInvoice)
	require.ErrorIs(t, err, model.ErrInvoiceDailyTotal)

	// Parallel requests get different numbers and respect the limit of 5.
	var wait sync.WaitGroup
	var mutex sync.Mutex
	numbers := map[string]bool{}
	for range 8 {
		wait.Go(func() {
			invoice, err := model.CreateInvoice(owner, 5000, time.Now(), renderInvoice)
			if err != nil {
				assert.ErrorIs(t, err, model.ErrInvoiceDailyLimit)
				return
			}
			mutex.Lock()
			defer mutex.Unlock()
			numbers[invoice.Number] = true
		})
	}
	wait.Wait()
	assert.Len(t, numbers, 4)
	assert.True(t, numbers[strconv.Itoa(year)+"-0006"])

	balance := func() int {
		var user model.User
		require.NoError(t, db.Select("quota").First(&user, owner).Error)
		return user.Quota
	}
	before := balance()
	confirm := func(id int, order string) error {
		_, err := model.ConfirmInvoicePayment(id, model.InvoicePayment{Kopecks: 4950, Order: order, Date: "2026-12-30"}, other, "")
		return err
	}
	// A deleted invoice can still be paid, and only once, however many try.
	paid := 0
	for range 4 {
		wait.Go(func() {
			err := confirm(first.Id, "17")
			if err != nil {
				assert.ErrorIs(t, err, model.ErrInvoicePaid)
				return
			}
			mutex.Lock()
			defer mutex.Unlock()
			paid++
		})
	}
	wait.Wait()
	assert.Equal(t, 1, paid)
	assert.Equal(t, before+int(49.5*common.QuotaPerUnit), balance())
	assert.False(t, succeeded(call(DeleteSelfInvoice, owner, first.Id, "")), "a paid invoice stays")

	// One payment order cannot pay a second invoice, and nothing changes.
	invoices, _, err = model.ListInvoices(owner, "", false, &common.PageInfo{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.ErrorIs(t, confirm(invoices[0].Id, "17"), model.ErrInvoicePayment)
	assert.Equal(t, before+int(49.5*common.QuotaPerUnit), balance())
	require.NoError(t, confirm(invoices[0].Id, "18"))

	list := func(filter model.InvoiceFilter) ([]model.AdminInvoice, int64, model.InvoiceTotals) {
		rows, count, totals, err := model.ListAllInvoices(filter, time.Now(), &common.PageInfo{Page: 1, PageSize: 10})
		require.NoError(t, err)
		return rows, count, totals
	}
	all, count, totals := list(model.InvoiceFilter{Keyword: strconv.Itoa(year) + "-0001"})
	require.EqualValues(t, 1, count)
	assert.Equal(t, model.InvoiceStatusPaid, all[0].Status)
	assert.Equal(t, "100582333", all[0].CustomerTaxId)
	assert.False(t, all[0].AccountDeleted)
	assert.Equal(t, model.InvoiceTotals{Customers: 1, Invoices: 1, AmountKopecks: 5050, PaidKopecks: 4950}, totals)
	_, count, _ = list(model.InvoiceFilter{Keyword: "%"})
	assert.Zero(t, count, "a wildcard is searched for as text")
	_, count, _ = list(model.InvoiceFilter{Archive: true})
	assert.Zero(t, count)

	// Sorting covers every page, and an unknown name falls back to the date.
	first3 := func(sort string, ascending bool) []string {
		rows, _, err := model.ListInvoices(owner, sort, ascending, &common.PageInfo{Page: 1, PageSize: 3})
		require.NoError(t, err)
		return []string{rows[0].Number, rows[1].Number, rows[2].Number}
	}
	numbered := func(sequences ...int) (numbers []string) {
		for _, sequence := range sequences {
			numbers = append(numbers, fmt.Sprintf("%d-%04d", year, sequence))
		}
		return numbers
	}
	assert.Equal(t, numbered(1, 2, 3), first3("number", true))
	assert.Equal(t, numbered(6, 5, 4), first3("number", false))
	assert.Equal(t, numbered(6, 5, 4), first3("pdf; drop table", false))
	// 50 BYN five times and 50.50 BYN once.
	assert.Equal(t, numbered(1, 6, 5), first3("amount", false))

	// The endpoint credits nothing without a verification proof.
	unverified := call(ConfirmInvoicePayment, other, invoices[1].Id, `{"amount":"50","payment_order":"19","payment_date":"2026-12-30"}`)
	assert.False(t, succeeded(unverified))

	// Rows made before the customer columns existed are completed on reading,
	// and the search ignores case in Cyrillic too.
	var saved model.Invoice
	require.NoError(t, db.First(&saved, first.Id).Error)
	require.NoError(t, db.Model(&model.Invoice{}).Where("1 = 1").Updates(map[string]any{"customer_key": nil, "customer_name": nil}).Error)
	rows, count, _ := list(model.InvoiceFilter{Keyword: strings.ToUpper(saved.CustomerName), Sort: "customer", Ascending: true})
	require.EqualValues(t, 6, count)
	assert.Equal(t, saved.CustomerName, rows[0].CustomerName)

	// Without a sign of life for over 30 days the account moves to the archive.
	// Using the API alone keeps it active.
	later := time.Now().Add(model.CustomerActiveFor + 48*time.Hour)
	inArchive := func() int64 {
		_, count, _, err := model.ListAllInvoices(model.InvoiceFilter{Archive: true}, later, &common.PageInfo{Page: 1, PageSize: 10})
		require.NoError(t, err)
		return count
	}
	assert.EqualValues(t, 6, inArchive())
	require.NoError(t, db.Create(&model.Token{UserId: owner, Key: "invoice-activity", AccessedTime: later.Unix()}).Error)
	assert.Zero(t, inArchive())

	// Private payments exclude business customers and unfinished orders.
	private := model.User{Username: "private-person", AffCode: "private-person"}
	require.NoError(t, db.Create(&private).Error)
	require.NoError(t, db.Create(&[]model.TopUp{
		{UserId: private.Id, Money: 10.5, TradeNo: "p-1", Status: common.TopUpStatusSuccess, CompleteTime: time.Now().Unix()},
		{UserId: private.Id, Money: 20, Amount: 20, TradeNo: "p-2", Status: common.TopUpStatusPending},
		{UserId: owner, Money: 30, TradeNo: "p-3", Status: common.TopUpStatusSuccess, CompleteTime: time.Now().Unix()},
	}).Error)
	payments, count, sums, err := model.ListPrivatePayments(false, time.Now(), &common.PageInfo{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	assert.Equal(t, "p-1", payments[0].TradeNo)
	assert.Equal(t, "private-person", payments[0].Username)
	assert.Equal(t, model.PrivateTotals{Customers: 1, PaidKopecks: 1050}, sums)

	// Completing an order by hand needs a verification proof.
	unproven := call(AdminCompleteTopUp, other, 0, `{"trade_no":"p-2"}`)
	assert.False(t, succeeded(unproven))
	var pending model.TopUp
	require.NoError(t, db.Where("trade_no = ?", "p-2").First(&pending).Error)
	assert.Equal(t, common.TopUpStatusPending, pending.Status)

	export := call(ExportCustomerRecords, other, 0, "")
	workbook, err := zip.NewReader(bytes.NewReader(export.Body.Bytes()), int64(export.Body.Len()))
	require.NoError(t, err)
	for _, name := range []string{"xl/workbook.xml", "xl/worksheets/sheet1.xml", "xl/worksheets/sheet2.xml"} {
		part, err := workbook.Open(name)
		require.NoError(t, err)
		content, err := io.ReadAll(part)
		require.NoError(t, err)
		require.NoError(t, xml.Unmarshal(content, new(struct{})), name)
	}

	// Every event left one alert for the sales mailbox; repeating it adds none.
	newcomer := model.User{Username: "newcomer<b>", Password: "password123", Role: common.RoleCommonUser}
	require.NoError(t, newcomer.Insert(0))
	register := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"row":{"vnaimp":"A","ckodsost":"2"}}`))
	}))
	defer register.Close()
	originalRegister := taxRegistryURL
	taxRegistryURL = register.URL
	defer func() { taxRegistryURL = originalRegister }()
	save := func(name, phone string) {
		require.True(t, succeeded(call(UpdateSelfLegalEntity, newcomer.Id, 0, `{"consent":true,"name":"`+name+`","tax_id":"100582333",
			"legal_address":{"street":"ул. Советская, 9","postal_code":"220030","city":"Минск","country":"BY"},"postal_same_as_legal":true,
			"bank_account":"BY13NBRB3600900000002Z00AB00","bank_name":"Банк","bank_bic":"NBRBBY2X","phone":"`+phone+`","email":"a@example.by"}`)))
	}
	save("Старая", "+375 17 200-00-00")
	save("Новая", "+375 17 200-00-00")
	save("Новая", "+375 17 200-00-01") // Neither the name nor the UNP changed.
	require.NoError(t, model.ManualCompleteTopUp("p-2", ""))
	require.NoError(t, model.ManualCompleteTopUp("p-2", ""))
	var alerts []model.SalesAlert
	require.NoError(t, db.Order("id").Find(&alerts).Error)
	events := map[string]int{}
	for _, alert := range alerts {
		event, _, _ := strings.Cut(alert.Subject, ":")
		events[event]++
		assert.Contains(t, alert.Body, "ID пользователя: ")
		assert.NotContains(t, alert.Body, "<b>", "names are escaped")
	}
	assert.Equal(t, map[string]int{"Выставлен счёт": 6, "Оплата по счёту подтверждена": 2, "Новый клиент": 1,
		"Новый бизнес-клиент": 1, "Изменены реквизиты бизнес-клиента": 1, "Заказ завершён вручную": 1}, events)
	for _, alert := range alerts {
		if strings.HasPrefix(alert.Subject, "Изменены реквизиты") {
			assert.Contains(t, alert.Subject, "Новая, УНП 100582333")
			assert.Contains(t, alert.Body, "Прежнее название: Старая")
			assert.Contains(t, alert.Body, "этот УНП не является действующим")
		}
	}
	assert.Contains(t, alerts[0].Subject, "100582333, 50,50 BYN")

	// The reports run on every database: the first run only takes note, the
	// next one makes the archive summary and the weekly report.
	require.NoError(t, db.Where("1 = 1").Delete(&model.SalesAlert{}).Error)
	model.RunSalesReports(time.Now())
	model.RunSalesReports(time.Now().AddDate(0, 0, 60))
	var reports []model.SalesAlert
	require.NoError(t, db.Order("id").Find(&reports).Error)
	require.Len(t, reports, 2)
	assert.Contains(t, reports[0].Subject, "Клиенты перемещены в архив")
	assert.Contains(t, reports[1].Subject, "Еженедельный отчёт")

	// The administrator's user list shows the company and finds it by name or UNP.
	find := func(keyword string) []*model.User {
		users, _, err := model.SearchUsers(keyword, "", nil, nil, 0, 20)
		require.NoError(t, err)
		require.NoError(t, model.FillUserCustomers(users))
		return users
	}
	for _, keyword := range []string{"ДЛИННОЕ назв", "100582333"} {
		var owners []*model.User
		for _, user := range find(keyword) {
			if user.Id == owner {
				owners = append(owners, user)
			}
		}
		require.Len(t, owners, 1, keyword)
		assert.Equal(t, model.CustomerTypeBusiness, owners[0].CustomerType)
		assert.True(t, strings.HasPrefix(owners[0].Company, "Длинное название"), "without the legal form")
		assert.Equal(t, "100582333", owners[0].CompanyTaxId)
	}
	people := find("private-person")
	require.Len(t, people, 1)
	assert.Equal(t, model.CustomerTypePrivate, people[0].CustomerType)
	assert.Empty(t, people[0].Company)

	// Accounting documents outlive the account.
	_, err = model.HardDeleteUserById(owner)
	require.NoError(t, err)
	require.ErrorIs(t, confirm(invoices[1].Id, "20"), model.ErrInvoiceNoAccount)
	rows, count, _ = list(model.InvoiceFilter{Archive: true})
	require.EqualValues(t, 6, count)
	assert.True(t, rows[0].AccountDeleted)
	var kept int64
	require.NoError(t, db.Model(&model.Invoice{}).Where("user_id = ?", owner).Count(&kept).Error)
	assert.EqualValues(t, 6, kept)
}
