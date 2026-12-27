package model

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func createRetentionUser(t *testing.T, name string, deletedAt time.Time, heldAt int64) User {
	t.Helper()
	user := User{
		Username: name, Password: "password", Email: name + "@example.com", AffCode: name, AuthVersion: 1,
		GitHubId: "github-" + name, LegalHoldAt: heldAt,
	}
	if !deletedAt.IsZero() {
		user.DeletedAt = gorm.DeletedAt{Time: deletedAt, Valid: true}
	}
	require.NoError(t, DB.Create(&user).Error)
	require.NoError(t, DB.Create(&UserOAuthBinding{UserId: user.Id, ProviderId: 1, ProviderUserId: "google-" + name}).Error)
	return user
}

func linkedIdentities(t *testing.T, userID int) (string, int64) {
	t.Helper()
	var user User
	require.NoError(t, DB.Unscoped().First(&user, userID).Error)
	var bindings int64
	require.NoError(t, DB.Model(&UserOAuthBinding{}).Where("user_id = ?", userID).Count(&bindings).Error)
	return user.GitHubId, bindings
}

func TestDeletingAccountRemovesThirdPartyIdentities(t *testing.T) {
	truncateTables(t)
	leaving := createRetentionUser(t, "leaving", time.Time{}, 0)
	staying := createRetentionUser(t, "staying", time.Time{}, 0)
	held := createRetentionUser(t, "held", time.Time{}, 1)

	for _, id := range []int{leaving.Id, held.Id} {
		_, err := DeleteUserById(id)
		require.NoError(t, err)
	}

	githubID, bindings := linkedIdentities(t, leaving.Id)
	assert.Empty(t, githubID)
	assert.Zero(t, bindings)
	// The basic record stays for the retention period and still blocks reuse.
	var kept User
	require.NoError(t, DB.Unscoped().First(&kept, leaving.Id).Error)
	assert.Equal(t, "leaving@example.com", kept.Email)
	assert.True(t, kept.DeletedAt.Valid)
	assert.False(t, IsGitHubIdAlreadyTaken("github-leaving"))

	for _, user := range []User{staying, held} {
		githubID, bindings = linkedIdentities(t, user.Id)
		assert.Equal(t, user.GitHubId, githubID, user.Username)
		assert.EqualValues(t, 1, bindings, user.Username)
	}

	// Once the hold is released, the next cleanup removes them.
	require.NoError(t, SetUserLegalHold(held.Id, false))
	require.NoError(t, ReleaseDeletedUserIdentities())
	githubID, bindings = linkedIdentities(t, held.Id)
	assert.Empty(t, githubID)
	assert.Zero(t, bindings)
	githubID, bindings = linkedIdentities(t, staying.Id)
	assert.Equal(t, "github-staying", githubID)
	assert.EqualValues(t, 1, bindings)
}

func TestEraseDeletedUsersHonoursTermAndLegalHold(t *testing.T) {
	truncateTables(t)
	now := time.Now()
	cutoff := now.AddDate(0, -12, 0)
	expired := createRetentionUser(t, "expired", cutoff.Add(-time.Hour), 0)
	recent := createRetentionUser(t, "recent", cutoff.Add(time.Hour), 0)
	held := createRetentionUser(t, "held", cutoff.Add(-time.Hour), now.Unix())
	active := createRetentionUser(t, "active", time.Time{}, 0)
	require.NoError(t, DB.Create(&TopUp{UserId: expired.Id, TradeNo: "retention-payment", Money: 10}).Error)

	erased, err := EraseDeletedUsers(cutoff)
	require.NoError(t, err)
	assert.Equal(t, 1, erased)

	var remaining []int
	require.NoError(t, DB.Unscoped().Model(&User{}).Order("id").Pluck("id", &remaining).Error)
	assert.Equal(t, []int{recent.Id, held.Id, active.Id}, remaining)
	var payments int64
	require.NoError(t, DB.Model(&TopUp{}).Where("user_id = ?", expired.Id).Count(&payments).Error)
	assert.EqualValues(t, 1, payments, "payment records must survive erasure")

	_, err = HardDeleteUserById(held.Id)
	require.ErrorIs(t, err, ErrUserOnLegalHold)
	require.NoError(t, SetUserLegalHold(held.Id, false))
	erased, err = EraseDeletedUsers(cutoff)
	require.NoError(t, err)
	assert.Equal(t, 1, erased)
}

func TestDeleteOldPersonalAuditLogsHonoursCategoryAndLegalHold(t *testing.T) {
	truncateTables(t)
	require.NoError(t, LOG_DB.AutoMigrate(&AuditLog{}))
	require.NoError(t, LOG_DB.Where("1 = 1").Delete(&AuditLog{}).Error)
	t.Cleanup(func() { _ = LOG_DB.Where("1 = 1").Delete(&AuditLog{}).Error })
	user := createRetentionUser(t, "customer", time.Time{}, 0)
	held := createRetentionUser(t, "held", time.Time{}, common.GetTimestamp())
	cutoff := time.Now().AddDate(0, -12, 0)
	before, after := cutoff.Add(-time.Hour).Unix(), cutoff.Add(time.Hour).Unix()
	for _, entry := range []AuditLog{
		{EventId: "old-login", UserId: user.Id, Category: AuditCategoryLogin, CreatedAt: before},
		{EventId: "old-security", UserId: user.Id, Category: AuditCategorySecurity, CreatedAt: before},
		{EventId: "old-token", UserId: user.Id, Category: AuditCategoryAccessToken, CreatedAt: before},
		{EventId: "old-operation", UserId: user.Id, Category: AuditCategoryOperation, CreatedAt: before},
		{EventId: "new-login", UserId: user.Id, Category: AuditCategoryLogin, CreatedAt: after},
		{EventId: "held-login", UserId: held.Id, Category: AuditCategoryLogin, CreatedAt: before},
	} {
		require.NoError(t, LOG_DB.Create(&entry).Error)
	}

	deleted, err := DeleteOldPersonalAuditLogs(cutoff)
	require.NoError(t, err)
	assert.EqualValues(t, 3, deleted)
	var remaining []string
	require.NoError(t, LOG_DB.Model(&AuditLog{}).Order("id").Pluck("event_id", &remaining).Error)
	assert.Equal(t, []string{"old-operation", "new-login", "held-login"}, remaining)
}

func TestEraseOldUsageRecordsKeepsMonthlyTotalsPaymentsAndLegalHold(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector = sqlite.Open(":memory:")
			if dialect != "sqlite" {
				variable := "TEST_" + strings.ToUpper(dialect) + "_DSN"
				dsn := os.Getenv(variable)
				if dsn == "" {
					t.Skip(variable + " is not configured")
				}
				driver = mysql.Open(dsn)
				if dialect == "postgres" {
					driver = postgres.Open(dsn)
				}
			}
			db, err := gorm.Open(driver, &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			tables := []any{&User{}, &UserOAuthBinding{}, &Log{}, &QuotaData{}, &UsageMonthlyTotal{}}
			previousDB, previousLogDB := DB, LOG_DB
			DB, LOG_DB = db, db
			t.Cleanup(func() {
				DB, LOG_DB = previousDB, previousLogDB
				assert.NoError(t, db.Migrator().DropTable(tables...))
				assert.NoError(t, sqlDB.Close())
			})
			require.NoError(t, db.AutoMigrate(tables...))

			customer := createRetentionUser(t, "usage-customer", time.Time{}, 0)
			held := createRetentionUser(t, "usage-held", time.Time{}, 1)
			ctx, now := context.Background(), time.Now()
			// The cutoff falls inside a month, so that month is only partly erased.
			start := time.Date(now.Year()-1, now.Month(), 1, 0, 0, 0, 0, time.Local)
			cutoff := start.AddDate(0, 0, 10)
			month := start.Format("2006-01")
			before, after := cutoff.Add(-time.Hour).Unix(), cutoff.Add(time.Hour).Unix()
			add := func(name string, userID, logType, quota int, createdAt int64) {
				require.NoError(t, db.Create(&Log{RequestId: name, UserId: userID, Type: logType, Quota: quota, PromptTokens: 10, CompletionTokens: 2, CreatedAt: createdAt}).Error)
			}
			// Large sums must not overflow 32-bit integers.
			add("old-usage", customer.Id, LogTypeConsume, 2_000_000_000, start.Unix())
			add("old-usage-2", customer.Id, LogTypeConsume, 2_000_000_000, before)
			add("old-refund", customer.Id, LogTypeRefund, 40, before)
			add("old-error", customer.Id, LogTypeError, 0, before)
			add("old-topup", customer.Id, LogTypeTopup, 500, before)
			add("old-bonus", customer.Id, LogTypeSystem, 0, before)
			add("previous-month", customer.Id, LogTypeConsume, 7, start.Unix()-1)
			add("same-month", customer.Id, LogTypeConsume, 5, after)
			add("current", customer.Id, LogTypeConsume, 3, now.Unix())
			add("held-usage", held.Id, LogTypeConsume, 100, before)
			for _, row := range []QuotaData{
				{UserID: customer.Id, CreatedAt: before}, {UserID: customer.Id, CreatedAt: after}, {UserID: held.Id, CreatedAt: before},
			} {
				require.NoError(t, db.Create(&row).Error)
			}
			remaining := func() (names []string) {
				require.NoError(t, db.Model(&Log{}).Order("id").Pluck("request_id", &names).Error)
				return names
			}
			total := func(month string, userID int) UsageMonthlyTotal {
				var row UsageMonthlyTotal
				require.NoError(t, db.Where("month = ? AND user_id = ?", month, userID).First(&row).Error)
				row.Id, row.CreatedAt = 0, 0
				return row
			}

			logs, statistics, err := EraseOldUsageRecords(ctx, cutoff)
			require.NoError(t, err)
			assert.EqualValues(t, 5, logs)
			assert.EqualValues(t, 1, statistics)
			assert.Equal(t, []string{"old-topup", "old-bonus", "same-month", "current", "held-usage"}, remaining())

			// The total covers the whole month, including records not erased yet.
			want := UsageMonthlyTotal{Month: month, UserId: customer.Id, Charges: 3, Quota: 4_000_000_005, RefundedQuota: 40, PromptTokens: 30, CompletionTokens: 6}
			assert.Equal(t, want, total(month, customer.Id))
			assert.EqualValues(t, 100, total(month, held.Id).Quota)
			assert.EqualValues(t, 4_000_000_105, total(month, 0).Quota)
			assert.EqualValues(t, 7, total(start.AddDate(0, -1, 0).Format("2006-01"), customer.Id).Quota)

			// Manual cleanup up to now keeps the unfinished month and never
			// recalculates a saved month from what is left of it.
			for {
				deleted, err := DeleteOldLogBatch(ctx, now.Unix()+1, 1)
				require.NoError(t, err)
				if deleted == 0 {
					break
				}
				assert.EqualValues(t, 1, deleted)
			}
			assert.Equal(t, []string{"old-topup", "old-bonus", "current", "held-usage"}, remaining())
			left, err := CountOldLog(ctx, now.Unix()+1)
			require.NoError(t, err)
			assert.Zero(t, left)
			assert.Equal(t, want, total(month, customer.Id))
			var unfinished int64
			require.NoError(t, db.Model(&UsageMonthlyTotal{}).Where("month = ?", now.Format("2006-01")).Count(&unfinished).Error)
			assert.Zero(t, unfinished)

			require.NoError(t, SetUserLegalHold(held.Id, false))
			logs, statistics, err = EraseOldUsageRecords(ctx, cutoff)
			require.NoError(t, err)
			assert.EqualValues(t, 1, logs)
			assert.EqualValues(t, 1, statistics)

			// Nothing may be erased when the totals cannot be saved.
			require.NoError(t, db.Migrator().DropTable(&UsageMonthlyTotal{}))
			add("unsaved", customer.Id, LogTypeConsume, 1, before)
			_, _, err = EraseOldUsageRecords(ctx, cutoff)
			require.Error(t, err)
			assert.Contains(t, remaining(), "unsaved")
		})
	}
}

func TestEraseOldTaskContentClearsResultsAndKeepsBilling(t *testing.T) {
	for _, dialect := range []string{"sqlite", "mysql", "postgres"} {
		t.Run(dialect, func(t *testing.T) {
			var driver gorm.Dialector = sqlite.Open(":memory:")
			if dialect != "sqlite" {
				variable := "TEST_" + strings.ToUpper(dialect) + "_DSN"
				dsn := os.Getenv(variable)
				if dsn == "" {
					t.Skip(variable + " is not configured")
				}
				driver = mysql.Open(dsn)
				if dialect == "postgres" {
					driver = postgres.Open(dsn)
				}
			}
			db, err := gorm.Open(driver, &gorm.Config{})
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			sqlDB.SetMaxOpenConns(1)
			tables := []any{&User{}, &UserOAuthBinding{}, &Task{}, &Midjourney{}}
			previousDB := DB
			DB = db
			t.Cleanup(func() {
				DB = previousDB
				assert.NoError(t, db.Migrator().DropTable(tables...))
				assert.NoError(t, sqlDB.Close())
			})
			// A tasks table from the previous release gains the new column.
			require.NoError(t, db.AutoMigrate(tables...))
			require.NoError(t, db.Migrator().DropColumn(&Task{}, "content_erased_at"))
			require.NoError(t, db.Exec("INSERT INTO tasks (task_id, user_id, status, quota, updated_at, data) VALUES ('legacy', 1, 'SUCCESS', 7, 1, ?)", []byte(`{"prompt":"secret"}`)).Error)
			for range 2 {
				require.NoError(t, db.AutoMigrate(tables...))
			}

			require.Equal(t, 1, createRetentionUser(t, "customer", time.Time{}, 0).Id)
			held := createRetentionUser(t, "held", time.Time{}, 1)
			cutoff := time.Now().Add(-48 * time.Hour)
			newTask := func(id string, userID int, status TaskStatus, updatedAt time.Time) {
				task := &Task{
					TaskID: id, UserId: userID, Status: status, Quota: 7, Data: []byte(`{"prompt":"secret"}`),
					Properties: Properties{Input: "secret", OriginModelName: "video-model"},
					PrivateData: TaskPrivateData{
						UpstreamTaskID: "upstream-" + id, ResultURL: "https://cdn.example/secret.mp4",
						PluginState: []byte(`{"prompt":"secret"}`), RequestPlugins: &TaskRequestPlugins{Request: []byte(`{"prompt":"secret"}`)},
					},
				}
				if status == TaskStatusSuccess {
					task.FailReason = "https://cdn.example/secret.mp4"
				}
				require.NoError(t, task.Insert())
				require.NoError(t, db.Model(task).UpdateColumn("updated_at", updatedAt.Unix()).Error)
			}
			old, recent := cutoff.Add(-time.Hour), cutoff.Add(time.Hour)
			newTask("old", 1, TaskStatusSuccess, old)
			newTask("old-failed", 1, TaskStatusFailure, old)
			newTask("recent", 1, TaskStatusSuccess, recent)
			newTask("running", 1, TaskStatusInProgress, old)
			newTask("held", held.Id, TaskStatusSuccess, old)
			for _, row := range []*Midjourney{
				{MjId: "mj-old", UserId: 1, Status: "SUCCESS", SubmitTime: old.UnixMilli(), Prompt: "secret", ImageUrl: "secret", Quota: 7},
				{MjId: "mj-recent", UserId: 1, Status: "SUCCESS", SubmitTime: recent.UnixMilli(), Prompt: "secret"},
				{MjId: "mj-held", UserId: held.Id, Status: "SUCCESS", SubmitTime: old.UnixMilli(), Prompt: "secret"},
			} {
				require.NoError(t, row.Insert())
			}

			erased, err := EraseOldTaskContent(context.Background(), cutoff)
			require.NoError(t, err)
			assert.EqualValues(t, 4, erased)
			erased, err = EraseOldTaskContent(context.Background(), cutoff)
			require.NoError(t, err)
			assert.Zero(t, erased, "each task is erased once")

			for _, id := range []string{"legacy", "old", "old-failed", "recent", "running", "held"} {
				var row Task
				require.NoError(t, db.Where("task_id = ?", id).First(&row).Error)
				stored, err := common.Marshal(map[string]any{"data": row.Data, "properties": row.Properties, "private": row.PrivateData, "reason": row.FailReason})
				require.NoError(t, err)
				gone := id == "legacy" || strings.HasPrefix(id, "old")
				assert.Equal(t, !gone, strings.Contains(string(stored), "secret"), id)
				assert.Equal(t, !gone, row.ResultRetrievable(), id)
				assert.Equal(t, 7, row.Quota, id)
				if id == "old" {
					assert.Equal(t, "video-model", row.Properties.OriginModelName)
					assert.Equal(t, "upstream-old", row.PrivateData.UpstreamTaskID)
				}
			}
			var prompts []string
			require.NoError(t, db.Model(&Midjourney{}).Order("id").Pluck("prompt", &prompts).Error)
			assert.Equal(t, []string{"", "secret", "secret"}, prompts)
		})
	}
}

// A result that is not stored stays readable in memory, for the request that
// is waiting for it, while every update leaves it out of the database.
func TestDiscardedTaskResultIsNeverWritten(t *testing.T) {
	truncateTables(t)
	task := &Task{TaskID: "inline", Status: TaskStatusSubmitted, PrivateData: TaskPrivateData{ResultDiscarded: true}}
	require.NoError(t, task.Insert())
	task.Status, task.Quota = TaskStatusSuccess, 9
	task.Data = []byte(`{"prompt":"secret"}`)
	task.PrivateData.ResultURL = "https://cdn.example/secret.png"
	won, err := task.UpdateWithStatus(TaskStatusSubmitted)
	require.NoError(t, err)
	require.True(t, won)
	require.NoError(t, task.Update())
	assert.JSONEq(t, `{"prompt":"secret"}`, string(task.Data))

	var stored Task
	require.NoError(t, DB.Where("task_id = ?", "inline").First(&stored).Error)
	assert.Equal(t, TaskStatus(TaskStatusSuccess), stored.Status)
	assert.Equal(t, 9, stored.Quota)
	assert.Empty(t, stored.Data)
	assert.Empty(t, stored.PrivateData.ResultURL)
}
