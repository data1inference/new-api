package controller

import (
	"context"
	"strconv"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"

	"github.com/gin-gonic/gin"
)

// priceRateHandler sends price notices, applies announced prices and checks the
// National Bank rate once a day.
type priceRateHandler struct{}

type priceRateTaskPayload struct {
	CheckNow bool `json:"check_now,omitempty"`
}

func (priceRateHandler) Type() string { return model.SystemTaskTypePriceRate }

func (priceRateHandler) Enabled() bool {
	if operation_setting.GetPriceRateSetting().Enabled {
		return true
	}
	// A cancelled or announced change is finished even when updates are off.
	pending, err := model.HasPriceChangeWork()
	return err == nil && pending
}

func (priceRateHandler) Interval() time.Duration { return 10 * time.Minute }

func (priceRateHandler) NewPayload() any { return nil }

func (priceRateHandler) Run(ctx context.Context, task *model.SystemTask, runnerID string) {
	payload := priceRateTaskPayload{}
	err := task.DecodePayload(&payload)
	if err == nil {
		err = service.RunPriceRate(ctx, time.Now(), payload.CheckNow)
	}
	status := model.SystemTaskStatusSucceeded
	if err != nil {
		status = model.SystemTaskStatusFailed
	}
	finishSystemTaskHandler(task, runnerID, status, nil, err)
}

type priceRateChangeResponse struct {
	*model.PriceChange
	Models        []model.PriceChangeModel `json:"models"`
	Notices       model.PriceNoticeCounts  `json:"notices"`
	NeedsApproval bool                     `json:"needs_approval"`
}

// GetPriceRate returns the settings, the last check and the latest change.
func GetPriceRate(c *gin.Context) {
	problems, err := service.GetPriceRateProblems()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	change, err := model.GetLatestPriceChange()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	var latest *priceRateChangeResponse
	if change != nil {
		models, modelsErr := change.Models()
		counts, countsErr := model.CountPriceNotices(change)
		if modelsErr != nil || countsErr != nil {
			common.ApiErrorT(c, "Failed to load the price change")
			return
		}
		latest = &priceRateChangeResponse{PriceChange: change, Models: models, Notices: counts,
			NeedsApproval: change.IsOpen() && service.PriceChangeNeedsApproval(change, counts, time.Now())}
	}
	common.ApiSuccess(c, gin.H{
		"setting":  operation_setting.GetPriceRateSetting(),
		"state":    operation_setting.GetPriceRateState(),
		"problems": problems,
		"change":   latest,
	})
}

// UpdatePriceRate saves all settings together.
func UpdatePriceRate(c *gin.Context) {
	var request operation_setting.PriceRateSetting
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	current := *operation_setting.GetPriceRateSetting()
	change, err := model.GetLatestPriceChange()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if change != nil && change.IsOpen() && request.BaseRate != current.BaseRate {
		common.ApiErrorT(c, "The current rate cannot be edited while a price change is announced")
		return
	}
	if err := model.UpdateOptionsBulk(map[string]string{
		"price_rate_setting.base_rate":           strconv.FormatFloat(request.BaseRate, 'f', -1, 64),
		"price_rate_setting.threshold_percent":   strconv.FormatFloat(request.ThresholdPercent, 'f', -1, 64),
		"price_rate_setting.notice_working_days": strconv.Itoa(request.NoticeWorkingDays),
		"price_rate_setting.emails_per_hour":     strconv.Itoa(request.EmailsPerHour),
		"price_rate_setting.extra_days_off":      request.ExtraDaysOff,
	}); err != nil {
		common.ApiError(c, err)
		return
	}
	if request.Enabled && !current.Enabled {
		problems, err := service.GetPriceRateProblems()
		if err != nil {
			common.ApiError(c, err)
			return
		}
		if problems.Any() {
			common.ApiErrorT(c, "Settings are saved, but automatic updates stay off until the problems listed on this page are fixed")
			return
		}
	}
	if err := model.UpdateOption("price_rate_setting.enabled", strconv.FormatBool(request.Enabled)); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "option.update", map[string]any{"key": "price_rate_setting"})
	common.ApiSuccess(c, nil)
}

// CheckPriceRate queues a check of the rate without waiting for the next day.
func CheckPriceRate(c *gin.Context) {
	if !operation_setting.GetPriceRateSetting().Enabled {
		common.ApiErrorT(c, "Turn on automatic updates first")
		return
	}
	_, created, err := service.EnqueueSystemTask(model.SystemTaskTypePriceRate, priceRateTaskPayload{CheckNow: true})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !created {
		common.ApiErrorT(c, "A check is already running")
		return
	}
	common.ApiSuccess(c, nil)
}

func CancelPriceChange(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	cancelled, err := service.CancelPriceChange(id, c.GetInt("id"), time.Now())
	if cancelled {
		recordManageAudit(c, "price_change.cancel", map[string]any{"id": id})
	}
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !cancelled {
		common.ApiErrorT(c, "This price change can no longer be cancelled")
		return
	}
	common.ApiSuccess(c, nil)
}

// ApprovePriceChange lets a change go ahead although some emails failed.
func ApprovePriceChange(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	change, err := model.GetLatestPriceChange()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if change == nil || change.Id != id || !change.IsOpen() {
		common.ApiErrorT(c, "This price change can no longer be approved")
		return
	}
	counts, err := model.CountPriceNotices(change)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !service.PriceChangeNeedsApproval(change, counts, time.Now()) {
		common.ApiErrorT(c, "This price change does not need approval")
		return
	}
	approved, err := model.MovePriceChange(id, []string{model.PriceChangeNotifying, model.PriceChangeScheduled},
		map[string]any{"approved_by": c.GetInt("id"), "approved_at": time.Now().Unix()})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !approved {
		common.ApiErrorT(c, "This price change can no longer be approved")
		return
	}
	recordManageAudit(c, "price_change.approve", map[string]any{"id": id})
	common.ApiSuccess(c, nil)
}

// GetPriceChangeNotice returns the price change banner of the signed-in customer.
func GetPriceChangeNotice(c *gin.Context) {
	view, err := service.GetPriceChangeView(c.GetInt("id"), time.Now())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, view)
}

func DismissPriceChangeNotice(c *gin.Context) {
	userID := c.GetInt("id")
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	view, err := service.GetPriceChangeView(userID, time.Now())
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if view != nil && view.Id == id {
		if err := model.DismissPriceNotice(id, userID, time.Now()); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	common.ApiSuccess(c, nil)
}
