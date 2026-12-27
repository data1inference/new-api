package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
