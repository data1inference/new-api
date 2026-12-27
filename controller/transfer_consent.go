package controller

import (
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

type transferConsentRequest struct {
	Purpose     string `json:"purpose"`
	Granted     *bool  `json:"granted"`
	TextVersion string `json:"text_version"`
	Language    string `json:"language"`
}

// GetTransferConsent returns which transfers this browser has agreed to.
func GetTransferConsent(c *gin.Context) {
	writeTransferConsentState(c, service.GetTransferConsentID(c))
}

// UpdateTransferConsent records consent given or withdrawn for one purpose.
func UpdateTransferConsent(c *gin.Context) {
	var request transferConsentRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil ||
		request.Granted == nil ||
		!model.IsTransferConsentPurpose(request.Purpose) ||
		request.Language == "" || len(request.Language) > 16 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	// The record must name the text that was actually on screen. A withdrawal is
	// accepted from any version, so an outdated page can never block it.
	if *request.Granted && request.TextVersion != model.TransferConsentTextVersion {
		common.ApiErrorT(c, "The consent text has changed. Please refresh the page")
		return
	}
	consentID, err := service.EnsureTransferConsentID(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.RecordTransferConsent(&model.TransferConsent{
		ConsentId:   consentID,
		Purpose:     request.Purpose,
		Granted:     *request.Granted,
		TextVersion: model.TransferConsentTextVersion,
		Language:    request.Language,
		UserId:      c.GetInt("id"),
		CreatedAt:   common.GetTimestamp(),
	}); err != nil {
		common.SysError(common.LogText("failed to save transfer consent: %s", err.Error()))
		common.ApiErrorT(c, "Database error, please contact the administrator")
		return
	}
	writeTransferConsentState(c, consentID)
}

func writeTransferConsentState(c *gin.Context, consentID string) {
	state := gin.H{}
	for _, purpose := range []string{model.TransferConsentPurposeCloudflare, model.TransferConsentPurposeSignIn} {
		granted, err := model.HasTransferConsent(consentID, purpose, time.Now())
		if err != nil {
			common.SysError(common.LogText("failed to read transfer consent: %s", err.Error()))
			common.ApiErrorT(c, "Database error, please contact the administrator")
			return
		}
		state[purpose] = granted
	}
	common.ApiSuccess(c, state)
}
