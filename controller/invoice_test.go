package controller

import (
	"bytes"
	"fmt"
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
	tables := []any{&model.User{}, &model.LegalEntity{}, &model.Invoice{}, &model.InvoiceCounter{}, &model.AuditLog{},
		&model.UserAccessToken{}, &model.TwoFABackupCode{}, &model.TwoFA{}, &model.UserSession{}, &model.AuthFlow{},
		&model.PasskeyCredential{}, &model.Token{}, &model.ExternalIdentityClaim{}, &model.UserOAuthBinding{}, &model.PriceChangeNotice{}}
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

	all, count, err := model.ListAllInvoices(strconv.Itoa(year)+"-0001", &common.PageInfo{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	assert.Equal(t, model.InvoiceStatusPaid, all[0].Status)
	assert.Equal(t, "100582333", all[0].BuyerTaxId)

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

	// Accounting documents outlive the account.
	_, err = model.HardDeleteUserById(owner)
	require.NoError(t, err)
	require.ErrorIs(t, confirm(invoices[1].Id, "20"), model.ErrInvoiceNoAccount)
	var kept int64
	require.NoError(t, db.Model(&model.Invoice{}).Where("user_id = ?", owner).Count(&kept).Error)
	assert.EqualValues(t, 6, kept)
}
