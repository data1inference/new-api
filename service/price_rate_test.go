package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/config"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestPlanPriceNoticeGivesFullWorkingDays(t *testing.T) {
	setting := *operation_setting.GetPriceRateSetting()
	setting.NoticeWorkingDays, setting.EmailsPerHour, setting.ExtraDaysOff = 5, 200, "2027-05-10"
	for _, tc := range []struct {
		name, now           string
		recipients          int64
		deadline, effective string
	}{
		{"plain week", "2027-02-01 10:00", 10, "2027-02-01", "2027-02-09"},
		{"Christmas on 7 January", "2027-01-04 10:00", 10, "2027-01-04", "2027-01-13"},
		{"New Year", "2026-12-30 10:00", 10, "2026-12-30", "2027-01-09"},
		{"Radunitsa and the transferred 10 May", "2027-05-06 10:00", 10, "2027-05-06", "2027-05-18"},
		{"sent on a Saturday", "2027-02-06 10:00", 10, "2027-02-06", "2027-02-13"},
		{"sending passes midnight", "2027-02-01 21:55", 10, "2027-02-02", "2027-02-10"},
		{"4000 emails at 200 an hour", "2027-02-01 10:00", 4000, "2027-02-02", "2027-02-10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.ParseInLocation("2006-01-02 15:04", tc.now, minskTime)
			require.NoError(t, err)
			deadline, effective, err := PlanPriceNotice(now, tc.recipients, setting)
			require.NoError(t, err)
			assert.Equal(t, tc.deadline+" 23:59:59", deadline.Format(time.DateTime))
			assert.Equal(t, tc.effective+" 00:00:00", effective.Format(time.DateTime))
		})
	}
	for year, want := range map[int]string{2025: "04-29", 2026: "04-21", 2027: "05-11", 2028: "04-25"} {
		assert.Equal(t, want, radunitsa(year).Format("01-02"), year)
	}
}

type sentPriceEmail struct{ subject, receiver, content string }

// TestPriceRateLifecycle runs on the tables of a real start-up migration.
func TestPriceRateLifecycle(t *testing.T) {
	for _, dialect := range []string{"postgres", "mysql", "sqlite"} {
		t.Run(dialect, func(t *testing.T) {
			dsn := ""
			if dialect != "sqlite" {
				variable := "TEST_" + strings.ToUpper(dialect) + "_DSN"
				if dsn = os.Getenv(variable); dsn == "" {
					t.Skip(variable + " is not configured")
				}
			}
			if dsn != "" {
				// The start-up migration needs an empty database of its own.
				var driver gorm.Dialector = postgres.Open(dsn)
				if dialect == "mysql" {
					driver = mysql.Open(dsn)
				}
				server, err := gorm.Open(driver, &gorm.Config{})
				require.NoError(t, err)
				name := fmt.Sprintf("price_rate_test_%d", time.Now().UnixNano())
				require.NoError(t, server.Exec("CREATE DATABASE "+name).Error)
				t.Cleanup(func() {
					assert.NoError(t, server.Exec("DROP DATABASE "+name).Error)
					sqlServer, err := server.DB()
					require.NoError(t, err)
					assert.NoError(t, sqlServer.Close())
				})
				address, options, _ := strings.Cut(dsn, "?")
				dsn = address[:strings.LastIndex(address, "/")+1] + name + "?" + options
			}
			previousDB, previousLogDB, previousPath := model.DB, model.LOG_DB, common.SQLitePath
			previousMaster, previousURL, previousSend, previousLanguage := common.IsMasterNode, nationalBankRateURL, sendPriceEmail, common.DefaultLanguage
			previousOptions := common.OptionMap
			previousConfig := config.GlobalConfig.ExportAllConfigs()
			t.Setenv("SQL_DSN", dsn)
			t.Setenv("LOG_SQL_DSN", "")
			common.SQLitePath = filepath.Join(t.TempDir(), "price.db") + "?_busy_timeout=30000"
			common.IsMasterNode, common.DefaultLanguage = true, "ru"
			// Twice: a second start must not change anything.
			require.NoError(t, model.InitDB())
			firstSQLDB, err := model.DB.DB()
			require.NoError(t, err)
			require.NoError(t, firstSQLDB.Close())
			require.NoError(t, model.InitDB())
			require.NoError(t, model.InitLogDB())
			db := model.DB
			t.Cleanup(func() {
				sqlDB, err := db.DB()
				require.NoError(t, err)
				assert.NoError(t, sqlDB.Close())
				model.DB, model.LOG_DB, common.SQLitePath = previousDB, previousLogDB, previousPath
				common.IsMasterNode, nationalBankRateURL, sendPriceEmail, common.DefaultLanguage = previousMaster, previousURL, previousSend, previousLanguage
				common.OptionMap = previousOptions
				common.SetDatabaseTypes(common.DatabaseTypeSQLite, common.DatabaseTypeSQLite)
				require.NoError(t, config.GlobalConfig.LoadFromDB(previousConfig))
			})
			require.NoError(t, db.Where("1 = 1").Delete(&model.User{}).Error)
			common.OptionMap = map[string]string{}
			testPriceRateLifecycle(t)
		})
	}
}

func testPriceRateLifecycle(t *testing.T) {
	InitHttpClient()
	ctx := context.Background()
	rate, date := 3.07, "2027-01-04"
	bank := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if rate == 0 {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		fmt.Fprintf(w, `{"Date":"%sT00:00:00","Cur_Abbreviation":"USD","Cur_Scale":1,"Cur_OfficialRate":%v}`, date, rate)
	}))
	defer bank.Close()
	nationalBankRateURL = bank.URL
	var sent []sentPriceEmail
	broken := ""
	sendPriceEmail = func(subject, receiver, content string) error {
		if receiver == broken {
			return errors.New("mailbox refused")
		}
		for line := range strings.SplitSeq(content, "\r\n") {
			assert.LessOrEqual(t, len(line), 998, "mail servers reject longer lines")
		}
		sent = append(sent, sentPriceEmail{subject, receiver, content})
		return nil
	}
	receivers := func(subjectPart string) []string {
		var result []string
		for _, email := range sent {
			if strings.Contains(email.subject, subjectPart) {
				result = append(result, email.receiver)
			}
		}
		return result
	}
	addUser := func(name string, role, status int, language string) int {
		user := model.User{Username: name, Password: "x", Role: role, Status: status, AffCode: name, Setting: `{"language":"` + language + `"}`}
		if name != "no-email" {
			user.Email = name + "@example.com"
		}
		require.NoError(t, model.DB.Create(&user).Error)
		return user.Id
	}
	owner := addUser("owner", common.RoleRootUser, common.UserStatusEnabled, "ru")
	russian := addUser("russian", common.RoleCommonUser, common.UserStatusEnabled, "ru")
	addUser("english", common.RoleCommonUser, common.UserStatusEnabled, "en")
	addUser("no-email", common.RoleCommonUser, common.UserStatusEnabled, "ru")
	addUser("disabled", common.RoleCommonUser, common.UserStatusDisabled, "ru")

	for _, name := range []string{"m-one", "m-two"} {
		require.NoError(t, model.DB.Create(&model.Ability{Group: "default", Model: name, ChannelId: 1, Enabled: true}).Error)
	}
	require.NoError(t, model.UpdateModelPricingOptions(map[string]string{
		"billing_setting.billing_mode": `{"m-one":"tiered_expr","m-two":"tiered_expr"}`,
		"billing_setting.billing_expr": `{"m-one":"tier(\"base\", p * 1 + c * 10)","m-two":"len <= 272000 ? tier(\"a\", p * 3.5055 + c * 17.5276) : tier(\"b\", p * 7.011 + c * 26.2914)"}`,
	}))
	prices := func() map[string]string {
		snapshot, err := model.GetModelPricingSnapshot([]string{"m-one", "m-two"})
		require.NoError(t, err)
		result := map[string]string{}
		for _, entry := range snapshot.Entries {
			result[entry.ModelName], _ = entry.Configured[billingExprOption].(string)
		}
		return result
	}
	original := prices()
	latest := func() *model.PriceChange {
		change, err := model.GetLatestPriceChange()
		require.NoError(t, err)
		return change
	}
	at := func(value string) time.Time {
		moment, err := time.ParseInLocation("2006-01-02 15:04", value, minskTime)
		require.NoError(t, err)
		return moment
	}

	require.NoError(t, model.UpdateOptionsBulk(map[string]string{
		"price_rate_setting.enabled": "true", "price_rate_setting.base_rate": "3.0155",
		"price_rate_setting.threshold_percent": "3", "price_rate_setting.notice_working_days": "5",
		"price_rate_setting.emails_per_hour": "12", "price_rate_state.checked_at": "0",
		"price_rate_state.last_alert": "", "price_rate_state.last_alerted_at": "0",
	}))
	require.Error(t, model.UpdateOption("price_rate_setting.notice_working_days", "4"))

	// Prices are not BYN amounts yet, so nothing may change.
	rate = 3.1155
	require.NoError(t, model.UpdateOption("general_setting.quota_display_type", "USD"))
	require.Error(t, RunPriceRate(ctx, at("2027-01-04 10:00"), false))
	assert.Nil(t, latest())
	assert.Len(t, receivers("автоматическое обновление"), 1)
	require.NoError(t, model.UpdateOptionsBulk(map[string]string{
		"general_setting.quota_display_type": "CUSTOM", "general_setting.custom_currency_symbol": "BYN",
		"general_setting.custom_currency_exchange_rate": "1", "price_rate_state.checked_at": "0",
	}))

	// Below the threshold, and before the daily check time.
	rate = 3.1055
	require.NoError(t, RunPriceRate(ctx, at("2027-01-04 10:00"), false))
	assert.Nil(t, latest())
	rate = 3.1155
	require.NoError(t, RunPriceRate(ctx, at("2027-01-05 08:59"), false))
	assert.Nil(t, latest())
	require.NoError(t, model.UpdateOption("price_rate_state.checked_at", "0"))

	// Announced: two emails per run, the current prices stay.
	sent = nil
	require.NoError(t, RunPriceRate(ctx, at("2027-01-04 10:00"), false))
	change := latest()
	require.NotNil(t, change)
	assert.Equal(t, model.PriceChangeNotifying, change.Status)
	assert.Equal(t, "2027-01-13 00:00:00", time.Unix(change.EffectiveAt, 0).In(minskTime).Format(time.DateTime))
	assert.Equal(t, []string{"owner@example.com", "russian@example.com"}, receivers("изменение цен с 13.01.2027"))
	require.NoError(t, RunPriceRate(ctx, at("2027-01-04 10:10"), false))
	assert.Equal(t, []string{"english@example.com"}, receivers("prices change on 13.01.2027"))
	assert.Equal(t, model.PriceChangeScheduled, latest().Status)
	content := sent[1].content
	if !strings.Contains(content, "17,5276") {
		content = sent[2].content
	}
	for _, part := range []string{"+3,3 %", "с 3,0155 до 3,1155 BYN", "3,5055 → <strong>3,6217</strong>", "17,5276 → <strong>18,1089</strong>", "m-one"} {
		assert.Contains(t, content, part)
	}
	assert.Equal(t, original, prices())
	require.Len(t, console_setting.GetAnnouncements(), 1)
	assert.Contains(t, console_setting.GetAnnouncements()[0]["content"], "Изменение цен с 13.01.2027")

	// The banner is shown until the customer closes it. New customers see it too.
	newcomer := addUser("newcomer", common.RoleCommonUser, common.UserStatusEnabled, "ru")
	for _, id := range []int{russian, newcomer} {
		view, err := GetPriceChangeView(id, at("2027-01-05 10:00"))
		require.NoError(t, err)
		require.NotNil(t, view)
		assert.Equal(t, "upcoming", view.Phase)
		assert.Len(t, view.Models, 2)
		require.NoError(t, model.DismissPriceNotice(change.Id, id, at("2027-01-05 10:00")))
		view, err = GetPriceChangeView(id, at("2027-01-05 10:01"))
		require.NoError(t, err)
		assert.Nil(t, view)
	}

	// Another move during the notice period does not start a second change.
	rate, date = 3.3, "2027-01-08"
	require.NoError(t, RunPriceRate(ctx, at("2027-01-08 10:00"), false))
	assert.Equal(t, change.Id, latest().Id)

	// Applied exactly on the date, with the announced rate.
	rate, date = 3.1155, "2027-01-13"
	require.NoError(t, RunPriceRate(ctx, at("2027-01-12 23:59"), false))
	assert.Equal(t, original, prices())
	require.NoError(t, RunPriceRate(ctx, at("2027-01-13 00:00"), false))
	assert.Equal(t, model.PriceChangeApplied, latest().Status)
	assert.Equal(t, 3.1155, operation_setting.GetPriceRateSetting().BaseRate)
	applied := prices()
	assert.Equal(t, map[string]string{
		"m-one": `tier("base", p * 1.0332 + c * 10.3316)`,
		"m-two": `len <= 272000 ? tier("a", p * 3.6217 + c * 18.1089) : tier("b", p * 7.2435 + c * 27.1633)`,
	}, applied)
	view, err := GetPriceChangeView(russian, at("2027-01-13 10:00"))
	require.NoError(t, err)
	require.NotNil(t, view)
	assert.Equal(t, "applied", view.Phase)
	view, err = GetPriceChangeView(russian, at("2027-01-16 10:00"))
	require.NoError(t, err)
	assert.Nil(t, view)

	// The rate falls. One mailbox refuses the email: prices wait for approval.
	rate, date, broken, sent = 3.0, "2027-02-01", "english@example.com", nil
	for minute := range 12 {
		require.NoError(t, RunPriceRate(ctx, at("2027-02-01 10:00").Add(time.Duration(minute)*10*time.Minute), false))
	}
	change = latest()
	assert.Equal(t, model.PriceChangeScheduled, change.Status)
	counts, err := model.CountPriceNotices(change)
	require.NoError(t, err)
	assert.Equal(t, model.PriceNoticeCounts{Sent: 3, Failed: 1, NoEmail: 1}, counts)
	assert.Len(t, receivers("автоматическое обновление"), 2, "announced, and one alert")
	require.NoError(t, RunPriceRate(ctx, time.Unix(change.EffectiveAt, 0), false))
	assert.Equal(t, applied, prices())
	_, err = model.MovePriceChange(change.Id, []string{model.PriceChangeScheduled}, map[string]any{"approved_by": owner, "approved_at": 1})
	require.NoError(t, err)
	require.NoError(t, RunPriceRate(ctx, time.Unix(change.EffectiveAt, 0).Add(10*time.Minute), false))
	assert.Equal(t, model.PriceChangeApplied, latest().Status)
	assert.Contains(t, prices()["m-one"], "p * 0.9949")

	// Prices edited after the announcement are never overwritten. Cancelling
	// tells everyone who got the notice and turns the update off.
	rate, date, broken = 3.2, "2027-03-01", ""
	require.NoError(t, RunPriceRate(ctx, at("2027-03-01 10:00"), false))
	require.NoError(t, RunPriceRate(ctx, at("2027-03-01 10:10"), false))
	require.NoError(t, RunPriceRate(ctx, at("2027-03-01 10:20"), false))
	change = latest()
	require.Equal(t, model.PriceChangeScheduled, change.Status)
	edited := prices()
	edited["m-one"] = `tier("base", p * 2 + c * 20)`
	encoded, err := common.Marshal(edited)
	require.NoError(t, err)
	require.NoError(t, model.UpdateModelPricingOptions(map[string]string{billingExprOption: string(encoded)}))
	require.Error(t, RunPriceRate(ctx, time.Unix(change.EffectiveAt, 0), false))
	assert.Equal(t, edited, prices())
	sent = nil
	cancelled, err := CancelPriceChange(change.Id, owner, time.Unix(change.EffectiveAt, 0))
	require.NoError(t, err)
	assert.True(t, cancelled)
	assert.False(t, operation_setting.GetPriceRateSetting().Enabled)
	for range 4 {
		require.NoError(t, RunPriceRate(ctx, time.Unix(change.EffectiveAt, 0).Add(time.Hour), false))
	}
	assert.Len(t, sent, 4)
	pending, err := model.HasPriceChangeWork()
	require.NoError(t, err)
	assert.False(t, pending)
	cancelled, err = CancelPriceChange(change.Id, owner, time.Unix(change.EffectiveAt, 0))
	require.NoError(t, err)
	assert.False(t, cancelled)
	assert.Equal(t, edited, prices())

	// A wrong rate and a silent bank change nothing and alert once a day.
	require.NoError(t, model.UpdateOptionsBulk(map[string]string{"price_rate_setting.enabled": "true", "price_rate_state.last_alert": ""}))
	rate, date, sent = 30.2, "2027-04-01", nil
	require.Error(t, RunPriceRate(ctx, at("2027-04-01 10:00"), true))
	require.Error(t, RunPriceRate(ctx, at("2027-04-01 10:10"), true))
	assert.Len(t, sent, 1)
	rate = 0
	require.Error(t, RunPriceRate(ctx, at("2027-04-02 10:00"), true))
	assert.Len(t, sent, 1)
	require.Error(t, RunPriceRate(ctx, at("2027-04-04 10:00"), true))
	assert.Len(t, sent, 2)
	rate, date = 3.0, "2027-03-01"
	require.ErrorContains(t, RunPriceRate(ctx, at("2027-04-04 10:10"), true), "out of date")
	assert.Equal(t, change.Id, latest().Id)

	_, err = model.HardDeleteUserById(russian)
	require.NoError(t, err)
	var left int64
	require.NoError(t, model.DB.Model(&model.PriceChangeNotice{}).Where("user_id = ?", russian).Count(&left).Error)
	assert.Zero(t, left)
}
