package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSalesReports(t *testing.T) {
	truncateTables(t)
	tables := []any{&SalesAlert{}, &SalesReportState{}, &SalesArchivedCustomer{}, &Invoice{}, &LegalEntity{}, &UserSession{}}
	require.NoError(t, DB.AutoMigrate(tables...))
	for _, table := range tables {
		require.NoError(t, DB.Where("1 = 1").Delete(table).Error)
	}
	t.Setenv("SALES_ALERT_SMTP_USER", "alerts@example.test")
	t.Setenv("SALES_ALERT_SMTP_PASSWORD", "secret")
	t.Setenv("SALES_ALERT_TO", "sales@example.test")
	t.Setenv("SALES_ALERT_TEST_USERS", " Tester ")

	// Thursday before the launch.
	launch := time.Date(2027, 1, 7, 12, 0, 0, 0, InvoiceLocation)
	create := func(name string, created time.Time, role int) User {
		user := User{Username: name, AffCode: name, Role: role, Status: common.UserStatusEnabled}
		require.NoError(t, DB.Create(&user).Error)
		require.NoError(t, DB.Model(&user).Update("created_at", created.Unix()).Error)
		return user
	}
	old := launch.AddDate(0, -3, 0)
	create("already-archived", old, common.RoleCommonUser)
	company := create("company", launch.AddDate(0, 0, -25), common.RoleCommonUser)
	create("person", launch.AddDate(0, 0, -2), common.RoleCommonUser)
	tester := create("tester", launch.AddDate(0, 0, -2), common.RoleCommonUser)
	create("boss", launch.AddDate(0, 0, -2), common.RoleAdminUser)
	require.NoError(t, DB.Create(&LegalEntity{UserId: company.Id, Name: "ООО «А»", TaxId: "100582333"}).Error)
	require.NoError(t, DB.Create(&[]Invoice{
		{UserId: company.Id, Number: "1", Sequence: 1, Year: 2027, Status: InvoiceStatusPaid, AmountKopecks: 10000, PaidKopecks: 9000,
			PaymentDate: "2027-01-05", IssuedAt: launch.AddDate(0, 0, -20).Unix(), CustomerName: "А", CustomerTaxId: "100582333"},
		{UserId: company.Id, Number: "2", Sequence: 2, Year: 2027, Status: InvoiceStatusUnpaid, AmountKopecks: 5050,
			IssuedAt: launch.AddDate(0, 0, -1).Unix(), ValidUntil: launch.AddDate(0, 0, 5).Unix(), CustomerName: "А", CustomerTaxId: "100582333"},
		{UserId: tester.Id, Number: "3", Sequence: 3, Year: 2027, Status: InvoiceStatusUnpaid, AmountKopecks: 7777, IssuedAt: launch.Unix()},
	}).Error)
	require.NoError(t, DB.Create(&TopUp{UserId: 0, Money: 1, TradeNo: "gone", Status: common.TopUpStatusPending}).Error)

	alerts := func() (found []SalesAlert) {
		require.NoError(t, DB.Order("id").Find(&found).Error)
		require.NoError(t, DB.Where("1 = 1").Delete(&SalesAlert{}).Error)
		return found
	}

	// At launch nothing is sent.
	RunSalesReports(launch)
	assert.Empty(t, alerts())

	// Friday: nothing before 21:00, then one report, once.
	friday := time.Date(2027, 1, 8, 20, 59, 0, 0, InvoiceLocation)
	RunSalesReports(friday)
	assert.Empty(t, alerts())
	RunSalesReports(friday.Add(time.Minute))
	RunSalesReports(friday.Add(time.Hour))
	report := alerts()
	require.Len(t, report, 1)
	assert.Equal(t, "Еженедельный отчёт: 08.01.2027, 21:00", report[0].Subject)
	for _, cells := range [][3]string{
		{"Новые частные клиенты", "1", "1"}, {"Новые бизнес-клиенты", "0", "1"},
		{"Оплачено бизнес-клиентами", "90,00 BYN", "90,00 BYN"},
		{"Выставлено счетов", "1", "2"}, {"Сумма выставленных счетов", "50,50 BYN", "150,50 BYN"},
	} {
		assert.Contains(t, report[0].Body, "<td>"+cells[0]+`</td><td align="right">`+cells[1]+`</td><td align="right">`+cells[2]+"</td>")
	}
	assert.Contains(t, report[0].Body, "отчёта: 1 на сумму 50,50 BYN, из них с истёкшим сроком: 0")

	// Over 30 days later the others move to the archive: one summary, once.
	later := time.Date(2027, 3, 1, 10, 0, 0, 0, InvoiceLocation)
	require.NoError(t, runArchiveSummary(later))
	require.NoError(t, runArchiveSummary(later.Add(time.Hour)))
	summary := alerts()
	require.Len(t, summary, 1)
	assert.Equal(t, "Клиенты перемещены в архив: 2", summary[0].Subject)
	assert.Contains(t, summary[0].Body, "Бизнес-клиент: company")
	assert.Contains(t, summary[0].Body, "УНП 100582333")
	assert.Contains(t, summary[0].Body, "Частный клиент: person")
	assert.NotContains(t, summary[0].Body, "already-archived")
	assert.NotContains(t, summary[0].Body, "tester")
	require.NoError(t, runArchiveSummary(later.AddDate(0, 0, 1)))
	assert.Empty(t, alerts(), "an archived account is reported once")

	// Deleting reports at once; test accounts stay silent.
	_, err := DeleteUserById(company.Id)
	require.NoError(t, err)
	_, err = DeleteUserById(tester.Id)
	require.NoError(t, err)
	deleted := alerts()
	require.Len(t, deleted, 1)
	assert.Equal(t, "Бизнес-клиент перемещён в архив: ООО «А»", deleted[0].Subject)
}
