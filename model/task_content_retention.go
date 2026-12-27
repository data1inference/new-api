package model

import (
	"context"
	"time"

	"gorm.io/gorm"
)

// EraseOldTaskContent clears the customer content of asynchronous tasks that
// finished before the cutoff: upstream snapshots, result addresses, plugin
// state, stored request bodies and Midjourney prompts and results. The rows
// stay for billing and the task log, and retrieval treats the results as
// missing. Accounts on legal hold are skipped. It returns the number of tasks.
func EraseOldTaskContent(ctx context.Context, cutoff time.Time) (int64, error) {
	heldIDs, err := legalHoldUserIDs()
	if err != nil {
		return 0, err
	}
	notHeld := func(tx *gorm.DB) *gorm.DB {
		if len(heldIDs) > 0 {
			return tx.Where("user_id NOT IN ?", heldIDs)
		}
		return tx
	}

	var erased int64
	for {
		var tasks []*Task
		// updated_at also covers rows that a bulk update failed without a
		// finish time.
		err := DB.WithContext(ctx).Scopes(notHeld).
			Where("content_erased_at = 0 AND status IN ? AND updated_at < ?",
				[]TaskStatus{TaskStatusSuccess, TaskStatusFailure}, cutoff.Unix()).
			Order("id").Limit(accountRetentionBatchSize).Find(&tasks).Error
		if err != nil {
			return erased, err
		}
		if len(tasks) == 0 {
			break
		}
		for _, task := range tasks {
			task.PrivateData.ResultDiscarded = true
			task.PrivateData.PluginState = nil
			task.PrivateData.RequestPlugins = nil
			task.Properties.Input = ""
			values := map[string]any{
				"data":              gorm.Expr("NULL"),
				"private_data":      task.PrivateData,
				"properties":        task.Properties,
				"content_erased_at": time.Now().Unix(),
			}
			if task.HasLegacyResultURL() {
				values["fail_reason"] = ""
			}
			result := DB.WithContext(ctx).Model(&Task{}).Where("id = ?", task.ID).Updates(values)
			if result.Error != nil {
				return erased, result.Error
			}
			erased++
		}
	}

	// Midjourney times are in milliseconds.
	result := DB.WithContext(ctx).Model(&Midjourney{}).Scopes(notHeld).
		Where("status IN ? AND submit_time < ?", []string{"SUCCESS", "FAILURE"}, cutoff.UnixMilli()).
		Where("prompt <> '' OR prompt_en <> '' OR description <> '' OR image_url <> '' OR video_url <> '' OR video_urls <> '' OR buttons <> '' OR properties <> ''").
		Updates(map[string]any{
			"prompt": "", "prompt_en": "", "description": "", "image_url": "",
			"video_url": "", "video_urls": "", "buttons": "", "properties": "",
		})
	return erased + result.RowsAffected, result.Error
}
