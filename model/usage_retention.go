package model

import (
	"context"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// usageMonthSettleTime lets requests logged at the very end of a month arrive
// before its totals are saved.
const usageMonthSettleTime = 24 * time.Hour

// erasableLogTypes are records of API usage. Top-ups, bonuses and administrator
// operations share the logs table but are kept as payment evidence.
var erasableLogTypes = []int{LogTypeConsume, LogTypeError, LogTypeRefund, LogTypeLogin}

// UsageMonthlyTotal is what remains of a customer's usage after the detailed
// records are erased. A month is saved once, from complete records, before any
// of them can be erased. UserId 0 is the total of all customers and marks the
// month as saved.
type UsageMonthlyTotal struct {
	Id               int    `json:"id"`
	Month            string `json:"month" gorm:"type:varchar(7);not null;uniqueIndex:idx_usage_month_user,priority:1"`
	UserId           int    `json:"user_id" gorm:"not null;uniqueIndex:idx_usage_month_user,priority:2;index"`
	Charges          int64  `json:"charges" gorm:"type:bigint;not null;default:0"`
	Quota            int64  `json:"quota" gorm:"type:bigint;not null;default:0"`
	RefundedQuota    int64  `json:"refunded_quota" gorm:"type:bigint;not null;default:0"`
	PromptTokens     int64  `json:"prompt_tokens" gorm:"type:bigint;not null;default:0"`
	CompletionTokens int64  `json:"completion_tokens" gorm:"type:bigint;not null;default:0"`
	CreatedAt        int64  `json:"created_at" gorm:"type:bigint;not null;default:0"`
}

// saveUsageMonths saves the totals of every finished month that still has usage
// records. It returns the start of the first unfinished month: records created
// before it may be erased. Months follow the server time zone.
func saveUsageMonths(ctx context.Context, now time.Time) (int64, error) {
	settled := now.Add(-usageMonthSettleTime)
	boundary := time.Date(settled.Year(), settled.Month(), 1, 0, 0, 0, 0, settled.Location())

	var oldest []int64
	if err := LOG_DB.WithContext(ctx).Model(&Log{}).
		Where("created_at < ? AND type IN ?", boundary.Unix(), []int{LogTypeConsume, LogTypeRefund}).
		Order("created_at").Limit(1).Pluck("created_at", &oldest).Error; err != nil {
		return 0, err
	}
	if len(oldest) == 0 {
		return boundary.Unix(), nil
	}
	var savedMonths []string
	if err := DB.WithContext(ctx).Model(&UsageMonthlyTotal{}).Where("user_id = 0").Pluck("month", &savedMonths).Error; err != nil {
		return 0, err
	}
	saved := make(map[string]bool, len(savedMonths))
	for _, month := range savedMonths {
		saved[month] = true
	}

	first := time.Unix(oldest[0], 0).In(settled.Location())
	month := time.Date(first.Year(), first.Month(), 1, 0, 0, 0, 0, settled.Location())
	for ; month.Before(boundary); month = month.AddDate(0, 1, 0) {
		if saved[month.Format("2006-01")] {
			continue
		}
		if err := saveUsageMonth(ctx, month); err != nil {
			return 0, err
		}
	}
	return boundary.Unix(), nil
}

func saveUsageMonth(ctx context.Context, start time.Time) error {
	var sums []struct {
		UserId           int
		Type             int
		Entries          int64
		Quota            int64
		PromptTokens     int64
		CompletionTokens int64
	}
	if err := LOG_DB.WithContext(ctx).Model(&Log{}).
		Select("user_id, type, COUNT(*) AS entries, SUM(quota) AS quota, SUM(prompt_tokens) AS prompt_tokens, SUM(completion_tokens) AS completion_tokens").
		Where("created_at >= ? AND created_at < ? AND type IN ?", start.Unix(), start.AddDate(0, 1, 0).Unix(), []int{LogTypeConsume, LogTypeRefund}).
		Group("user_id, type").Scan(&sums).Error; err != nil {
		return err
	}

	month, now := start.Format("2006-01"), common.GetTimestamp()
	totals := map[int]*UsageMonthlyTotal{0: {Month: month, CreatedAt: now}}
	for _, sum := range sums {
		if totals[sum.UserId] == nil {
			totals[sum.UserId] = &UsageMonthlyTotal{Month: month, UserId: sum.UserId, CreatedAt: now}
		}
		targets := []*UsageMonthlyTotal{totals[0]}
		if sum.UserId != 0 {
			targets = append(targets, totals[sum.UserId])
		}
		for _, total := range targets {
			if sum.Type == LogTypeRefund {
				total.RefundedQuota += sum.Quota
				continue
			}
			total.Charges += sum.Entries
			total.Quota += sum.Quota
			total.PromptTokens += sum.PromptTokens
			total.CompletionTokens += sum.CompletionTokens
		}
	}
	rows := make([]*UsageMonthlyTotal, 0, len(totals))
	for _, total := range totals {
		rows = append(rows, total)
	}
	// All rows of a month are saved together. If another cleanup saved it first,
	// its totals win: records may already have been erased since.
	return DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(rows, accountRetentionBatchSize).Error
	})
}

// legalHoldUserIDs lists accounts whose records must not be erased.
func legalHoldUserIDs() ([]int, error) {
	var ids []int
	err := DB.Unscoped().Model(&User{}).Where("legal_hold_at > 0").Pluck("id", &ids).Error
	return ids, err
}

// erasableLogs saves the monthly totals and returns the condition that selects
// usage records older than the cutoff, except those on legal hold. Records of
// the unfinished month are never selected.
func erasableLogs(ctx context.Context, cutoff int64) (string, []any, error) {
	boundary, err := saveUsageMonths(ctx, time.Now())
	if err != nil {
		return "", nil, err
	}
	heldIDs, err := legalHoldUserIDs()
	if err != nil {
		return "", nil, err
	}
	condition, args := "created_at < ? AND type IN ?", []any{min(cutoff, boundary), erasableLogTypes}
	if len(heldIDs) > 0 {
		condition += " AND user_id NOT IN ?"
		args = append(args, heldIDs)
	}
	return condition, args, nil
}

// CountOldLog counts the usage records that DeleteOldLogBatch would erase.
func CountOldLog(ctx context.Context, targetTimestamp int64) (int64, error) {
	condition, args, err := erasableLogs(ctx, targetTimestamp)
	if err != nil {
		return 0, err
	}
	var total int64
	err = LOG_DB.WithContext(ctx).Model(&Log{}).Where(condition, args...).Count(&total).Error
	return total, err
}

// DeleteOldLogBatch erases up to limit usage records older than the timestamp.
func DeleteOldLogBatch(ctx context.Context, targetTimestamp int64, limit int) (int64, error) {
	if limit <= 0 {
		limit = 100
	}
	condition, args, err := erasableLogs(ctx, targetTimestamp)
	if err != nil {
		return 0, err
	}

	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		// ClickHouse DELETE is a heavy mutation that rewrites data parts, so
		// per-batch mutations would be pathologically slow. Remove all matching
		// rows in a single synchronous mutation regardless of limit; the reported
		// count lets the caller's progress loop complete in one pass.
		var total int64
		if err := LOG_DB.WithContext(ctx).Model(&Log{}).Where(condition, args...).Count(&total).Error; err != nil || total == 0 {
			return 0, err
		}
		return total, LOG_DB.WithContext(ctx).Exec("ALTER TABLE logs DELETE WHERE "+condition+" SETTINGS mutations_sync = 1", args...).Error
	}

	// PostgreSQL has no DELETE ... LIMIT, so the batch is selected first.
	var ids []int
	if err := LOG_DB.WithContext(ctx).Model(&Log{}).Where(condition, args...).
		Order("created_at, id").Limit(limit).Pluck("id", &ids).Error; err != nil || len(ids) == 0 {
		return 0, err
	}
	result := LOG_DB.WithContext(ctx).Where("id IN ?", ids).Delete(&Log{})
	return result.RowsAffected, result.Error
}

// EraseOldUsageRecords erases detailed usage records and hourly statistics older
// than the cutoff and returns how many of each were erased.
func EraseOldUsageRecords(ctx context.Context, cutoff time.Time) (logs int64, statistics int64, err error) {
	for {
		erased, err := DeleteOldLogBatch(ctx, cutoff.Unix(), accountRetentionBatchSize)
		if err != nil {
			return logs, statistics, err
		}
		if erased == 0 {
			break
		}
		logs += erased
	}

	heldIDs, err := legalHoldUserIDs()
	if err != nil {
		return logs, statistics, err
	}
	for {
		query := DB.WithContext(ctx).Model(&QuotaData{}).Where("created_at < ?", cutoff.Unix())
		if len(heldIDs) > 0 {
			query = query.Where("user_id NOT IN ?", heldIDs)
		}
		var ids []int
		if err := query.Order("created_at, id").Limit(accountRetentionBatchSize).Pluck("id", &ids).Error; err != nil || len(ids) == 0 {
			return logs, statistics, err
		}
		result := DB.WithContext(ctx).Where("id IN ?", ids).Delete(&QuotaData{})
		if result.Error != nil {
			return logs, statistics, result.Error
		}
		statistics += result.RowsAffected
	}
}
