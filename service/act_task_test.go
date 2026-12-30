package service

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestActsDueAt(t *testing.T) {
	for month, want := range map[string]string{
		"2026-12": "2027-01-06", // 1 January is a holiday, 2 and 3 a weekend
		"2027-01": "2027-02-03",
		"2027-04": "2027-05-05",
		"2027-10": "2027-11-03",
		"2027-12": "2028-01-05",
	} {
		start, err := time.ParseInLocation("2006-01", month, model.InvoiceLocation)
		require.NoError(t, err)
		assert.Equal(t, want+" 09:00", model.ActsDueAt(start).Format("2006-01-02 15:04"), month)
	}
}

func TestMonthlyActs(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := os.Getenv("TEST_" + map[string]string{"sqlite": "SQLITE", "mysql": "MYSQL", "postgres": "POSTGRES"}[dialect] + "_DSN")
			var driver gorm.Dialector
			switch {
			case dialect == "sqlite":
				driver = sqlite.Open("file:acts?mode=memory&cache=shared")
			case dsn == "":
				t.Skip("no test database configured")
			case dialect == "mysql":
				driver = mysql.Open(dsn)
			default:
				driver = postgres.Open(dsn)
			}
			testMonthlyActs(t, dialect, driver)
		})
	}
}

func testMonthlyActs(t *testing.T, dialect string, driver gorm.Dialector) {
	t.Setenv("SALES_ALERT_TEST_USERS", "tester")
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
	tables := []any{&model.User{}, &model.Log{}, &model.Invoice{}, &model.LegalEntity{}, &model.Act{}, &model.ActCounter{}, &model.ActRun{}}
	t.Cleanup(func() {
		require.NoError(t, db.Migrator().DropTable(tables...))
		require.NoError(t, sqlDB.Close())
		model.DB, model.LOG_DB = previousDB, previousLogDB
		common.SetMainDatabaseType(previousType)
	})
	require.NoError(t, db.Migrator().DropTable(tables...))
	require.NoError(t, db.AutoMigrate(tables...))

	day := func(month time.Month, date int) int64 {
		return time.Date(2027, month, date, 12, 0, 0, 0, model.InvoiceLocation).Unix()
	}
	buyer := `{"name":"Общество с ограниченной ответственностью «Ромашка»","tax_id":"190000001","legal_address":{"country":"BY","postal_code":"220000","city":"г. Минск","street":"ул. Первая, 1"}}`
	// 1 pays and spends, 2 is a test account, 3 has spending but no payment.
	for id, name := range map[int]string{1: "romashka", 2: "tester", 3: "private"} {
		require.NoError(t, db.Create(&model.User{Id: id, Username: name, Password: "x", AffCode: name, Email: name + "@example.test"}).Error)
	}
	pay := func(userID int, sequence int, kopecks int64, at int64) {
		require.NoError(t, db.Create(&model.Invoice{UserId: userID, Year: 2027, Sequence: sequence, Status: model.InvoiceStatusPaid, PaidKopecks: kopecks, PaidAt: at, Buyer: buyer}).Error)
	}
	spend := func(userID, logType int, rubles float64, at int64) {
		require.NoError(t, db.Create(&model.Log{UserId: userID, Type: logType, Quota: int(rubles * common.QuotaPerUnit), CreatedAt: at}).Error)
	}
	pay(1, 1, 10000, day(time.January, 5))
	pay(2, 2, 10000, day(time.January, 5))
	spend(1, model.LogTypeConsume, 40.50, day(time.January, 10))
	spend(1, model.LogTypeRefund, 0.50, day(time.January, 11))
	spend(2, model.LogTypeConsume, 10, day(time.January, 10))
	spend(3, model.LogTypeConsume, 10, day(time.January, 10))
	// February spends more than the 60 BYN still unbilled: the rest is bonus.
	spend(1, model.LogTypeConsume, 75, day(time.February, 10))

	create := func(at int64) []model.Act {
		require.NoError(t, model.CreateDueActs(time.Unix(at, 0), RenderAct))
		var acts []model.Act
		require.NoError(t, db.Order("sequence").Find(&acts).Error)
		return acts
	}
	assert.Empty(t, create(day(time.February, 2)), "not due yet")
	acts := create(day(time.February, 3))
	require.Len(t, acts, 1)
	assert.Equal(t, "А-2027-0001", acts[0].Number)
	assert.Equal(t, "2027-01", acts[0].Period)
	assert.EqualValues(t, 4000, acts[0].AmountKopecks)
	assert.Equal(t, "190000001", acts[0].CustomerTaxId)
	assert.NotEmpty(t, acts[0].PDF)

	acts = create(day(time.March, 20))
	require.Len(t, acts, 2)
	assert.Equal(t, "А-2027-0002", acts[1].Number)
	assert.EqualValues(t, 6000, acts[1].AmountKopecks)

	// A month run again after a failure creates nothing twice and skips no number.
	require.NoError(t, db.Where("1 = 1").Delete(&model.ActRun{}).Error)
	require.Len(t, create(day(time.March, 20)), 2)
	var counter model.ActCounter
	require.NoError(t, db.First(&counter).Error)
	assert.Equal(t, 2, counter.LastSequence)

	_, err = model.GetActDocument(3, acts[0].Id)
	assert.ErrorIs(t, err, model.ErrActNotFound)
	found, total, err := model.ListAllActs("а-2027-0002", &common.PageInfo{Page: 1, PageSize: 10})
	require.NoError(t, err)
	assert.EqualValues(t, 1, total)
	assert.Len(t, found, 1)

	SendActEmails(time.Unix(day(time.March, 20), 0), func(string, string, string) error { return errors.New("down") })
	var sent []string
	send := func(subject, receiver, content string) error {
		sent = append(sent, receiver+" "+subject)
		return nil
	}
	SendActEmails(time.Unix(day(time.March, 20), 0), send)
	SendActEmails(time.Unix(day(time.March, 20), 0), send)
	assert.Len(t, sent, 2)
}
