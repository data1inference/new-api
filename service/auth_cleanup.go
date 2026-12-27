package service

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const authArtifactCleanupInterval = time.Hour

// StartAuthArtifactCleanup removes expired dashboard Sessions, old one-time
// authentication flows and access tokens that expired beyond the revoked
// session retention. It also erases deleted accounts, sign-in records
// and usage records after their retention period. Only the master instance performs cleanup.
func StartAuthArtifactCleanup() {
	if !common.IsMasterNode {
		return
	}
	go func() {
		cleanupAuthArtifacts()
		ticker := time.NewTicker(authArtifactCleanupInterval)
		defer ticker.Stop()
		for range ticker.C {
			cleanupAuthArtifacts()
		}
	}()
}

func cleanupAuthArtifacts() {
	now := time.Now()
	count, err := model.CountUserSessionsCreatedSince(0, now.Add(-time.Hour).Unix())
	if err != nil {
		common.SysError(common.LogText("failed to count hourly user session issuance: %s", err.Error()))
	} else if count > int64(common.UserSessionHourlyAlertThreshold) {
		common.SysError(common.LogText(
			"hourly user session issuance exceeded alert threshold: count=%d threshold=%d window_seconds=%d",
			count,
			common.UserSessionHourlyAlertThreshold,
			int64(time.Hour/time.Second),
		))
	}
	if err := model.DeleteExpiredUserSessions(now.Unix()); err != nil {
		common.SysError(common.LogText("failed to delete expired user sessions: %s", err.Error()))
	}
	if err := model.DeleteOldRevokedUserSessions(now.Unix()); err != nil {
		common.SysError(common.LogText("failed to delete old revoked user sessions: %s", err.Error()))
	}
	if err := model.DeleteExpiredAuthFlows(now); err != nil {
		common.SysError(common.LogText("failed to delete expired authentication flows: %s", err.Error()))
	}
	if err := model.DeleteOldTransferConsents(now); err != nil {
		common.SysError(common.LogText("failed to delete old transfer consents: %s", err.Error()))
	}
	if err := model.ReleaseDeletedUserIdentities(); err != nil {
		common.SysError(common.LogText("failed to remove third-party IDs of deleted accounts: %s", err.Error()))
	}
	erased, err := model.EraseDeletedUsers(now.AddDate(0, -common.DeletedAccountRetentionMonths, 0))
	if err != nil {
		common.SysError(common.LogText("failed to erase deleted accounts: %s", err.Error()))
	}
	if erased > 0 {
		common.SysLog(common.LogText("erased %d deleted accounts after the retention period", erased))
	}
	auditDeleted, err := model.DeleteOldPersonalAuditLogs(now.AddDate(0, -common.PersonalAuditLogRetentionMonths, 0))
	if err != nil {
		common.SysError(common.LogText("failed to delete old sign-in records: %s", err.Error()))
	}
	if auditDeleted > 0 {
		common.SysLog(common.LogText("deleted %d sign-in and security records after the retention period", auditDeleted))
	}
	usageErased, statisticsErased, err := model.EraseOldUsageRecords(context.Background(), now.AddDate(0, -common.UsageRecordRetentionMonths, 0))
	if err != nil {
		common.SysError(common.LogText("failed to erase old usage records: %s", err.Error()))
	}
	if usageErased > 0 || statisticsErased > 0 {
		common.SysLog(common.LogText("erased %d usage records and %d statistics rows after the retention period", usageErased, statisticsErased))
	}
	tasksErased, err := model.EraseOldTaskContent(context.Background(), now.Add(-time.Duration(common.TaskContentRetentionHours)*time.Hour))
	if err != nil {
		common.SysError(common.LogText("failed to erase the content of finished tasks: %s", err.Error()))
	}
	if tasksErased > 0 {
		common.SysLog(common.LogText("erased the content of %d finished tasks after the retention period", tasksErased))
	}
	accessTokenExpiredBefore := now.Unix() - int64(common.UserSessionRevokedRetentionDays)*24*60*60
	if err := model.DeleteExpiredUserAccessTokens(accessTokenExpiredBefore); err != nil {
		common.SysError(common.LogText("failed to delete expired access tokens: %s", err.Error()))
	}
}
