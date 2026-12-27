package model

import (
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

const accountRetentionBatchSize = 500

// ErrUserOnLegalHold means the account is named in an official request and its
// data must not be erased until the hold is released.
var ErrUserOnLegalHold = errors.New("account is on legal hold")

// personalAuditCategories are the audit records about a customer's own activity.
// Administrator operations are kept as evidence of who changed what.
var personalAuditCategories = []string{AuditCategoryLogin, AuditCategorySecurity, AuditCategoryAccessToken}

// SetUserLegalHold places or releases a legal hold. It also covers accounts that
// are already deleted but not yet erased.
func SetUserLegalHold(userID int, hold bool) error {
	var heldAt int64
	if hold {
		heldAt = common.GetTimestamp()
	}
	return DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx.Unscoped()).Select("id", "legal_hold_at").First(&user, userID).Error; err != nil {
			return err
		}
		if (user.LegalHoldAt > 0) == hold {
			return nil
		}
		return tx.Unscoped().Model(&User{}).Where("id = ?", userID).Update("legal_hold_at", heldAt).Error
	})
}

// releaseDeletedUserIdentitiesWithTx removes the third-party account IDs of
// deleted accounts, except those on legal hold. userID 0 means all of them.
func releaseDeletedUserIdentitiesWithTx(tx *gorm.DB, userID int) error {
	deleted := func() *gorm.DB {
		query := tx.Unscoped().Model(&User{}).Where("deleted_at IS NOT NULL AND legal_hold_at = 0")
		if userID > 0 {
			query = query.Where("id = ?", userID)
		}
		return query
	}
	for _, identity := range []any{&UserOAuthBinding{}, &ExternalIdentityClaim{}} {
		if err := tx.Where("user_id IN (?)", deleted().Select("id")).Delete(identity).Error; err != nil {
			return err
		}
	}
	return deleted().
		Where("github_id <> '' OR discord_id <> '' OR oidc_id <> '' OR wechat_id <> '' OR telegram_id <> '' OR linux_do_id <> ''").
		Updates(map[string]any{
			"github_id": "", "discord_id": "", "oidc_id": "",
			"wechat_id": "", "telegram_id": "", "linux_do_id": "",
		}).Error
}

// ReleaseDeletedUserIdentities covers accounts deleted before this rule existed
// and accounts whose legal hold was released after deletion.
func ReleaseDeletedUserIdentities() error {
	return DB.Transaction(func(tx *gorm.DB) error {
		return releaseDeletedUserIdentitiesWithTx(tx, 0)
	})
}

// EraseDeletedUsers permanently erases accounts deleted before the cutoff,
// except those on legal hold, and returns how many were erased.
func EraseDeletedUsers(cutoff time.Time) (int, error) {
	erased, lastID := 0, 0
	var firstErr error
	for {
		var ids []int
		if err := DB.Unscoped().Model(&User{}).
			Where("deleted_at < ? AND legal_hold_at = 0 AND id > ?", cutoff, lastID).
			Order("id").Limit(accountRetentionBatchSize).Pluck("id", &ids).Error; err != nil {
			return erased, err
		}
		if len(ids) == 0 {
			return erased, firstErr
		}
		for _, id := range ids {
			lastID = id
			_, err := HardDeleteUserById(id)
			if errors.Is(err, ErrUserOnLegalHold) {
				continue
			}
			if err != nil {
				// One failing account must not keep the others past their term.
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			erased++
		}
	}
}

// DeleteOldPersonalAuditLogs erases sign-in, security and access token records
// older than the cutoff, except those of accounts on legal hold.
func DeleteOldPersonalAuditLogs(cutoff time.Time) (int64, error) {
	// The log database may be separate, so held accounts are read first.
	var heldIDs []int
	if err := DB.Unscoped().Model(&User{}).Where("legal_hold_at > 0").Pluck("id", &heldIDs).Error; err != nil {
		return 0, err
	}
	expired := func() *gorm.DB {
		query := LOG_DB.Model(&AuditLog{}).Where("created_at < ? AND category IN ?", cutoff.Unix(), personalAuditCategories)
		if len(heldIDs) > 0 {
			query = query.Where("user_id NOT IN ?", heldIDs)
		}
		return query
	}

	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		var total int64
		if err := expired().Count(&total).Error; err != nil || total == 0 {
			return 0, err
		}
		statement := "ALTER TABLE audit_logs DELETE WHERE created_at < ? AND category IN ?"
		args := []any{cutoff.Unix(), personalAuditCategories}
		if len(heldIDs) > 0 {
			statement += " AND user_id NOT IN ?"
			args = append(args, heldIDs)
		}
		return total, LOG_DB.Exec(statement+" SETTINGS mutations_sync = 1", args...).Error
	}

	var deleted int64
	for {
		var ids []int
		if err := expired().Order("id").Limit(accountRetentionBatchSize).Pluck("id", &ids).Error; err != nil {
			return deleted, err
		}
		if len(ids) == 0 {
			return deleted, nil
		}
		result := LOG_DB.Where("id IN ?", ids).Delete(&AuditLog{})
		if result.Error != nil {
			return deleted, result.Error
		}
		deleted += result.RowsAffected
	}
}
