package controller

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

// taxRegistryURL is the public state register of payers kept by the Ministry of
// Taxes and Duties of Belarus. The host is fixed: only the number varies.
var (
	taxRegistryURL    = "https://grp.nalog.gov.by/api/grp-public/data"
	taxRegistryClient = &http.Client{Timeout: 7 * time.Second}
	registryIDPattern = regexp.MustCompile(`^[0-9A-Z]{2}[0-9]{7}$`)
)

const taxRegistryActiveState = "1"

func GetSelfLegalEntity(c *gin.Context) {
	entity, err := model.GetLegalEntity(c.GetInt("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, entity)
}

func UpdateSelfLegalEntity(c *gin.Context) {
	var request struct {
		model.LegalEntity
		Consent bool `json:"consent"`
	}
	if err := common.DecodeJson(http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10), &request); err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	if !request.Consent {
		common.ApiErrorT(c, "Consent to data processing is required")
		return
	}
	entity := request.LegalEntity
	if err := entity.Normalize(); err != nil {
		common.ApiError(c, err)
		return
	}
	entity.UserId = c.GetInt("id")
	if err := model.SaveLegalEntity(&entity); err != nil {
		common.ApiError(c, err)
		return
	}
	// The record says who changed the details and when, not what they are.
	recordUserSecurityAudit(c, entity.UserId, "user.legal_entity_save", nil)
	common.ApiSuccess(c, entity)
}

func DeleteSelfLegalEntity(c *gin.Context) {
	userID := c.GetInt("id")
	deleted, err := model.DeleteLegalEntity(userID)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if deleted {
		recordUserSecurityAudit(c, userID, "user.legal_entity_delete", nil)
	}
	common.ApiSuccess(c, nil)
}

// GetUserLegalEntity shows an administrator the details of a customer.
func GetUserLegalEntity(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	user, err := model.GetUserById(id, false)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !canManageTargetRole(c.GetInt("role"), user.Role) {
		common.ApiErrorT(c, "No permission to access users of same or higher level")
		return
	}
	entity, err := model.GetLegalEntity(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, entity)
}

// LookupTaxpayer returns the name and address the state register holds for a
// Belarusian taxpayer number, to prefill the form.
func LookupTaxpayer(c *gin.Context) {
	unp := strings.ToUpper(strings.TrimSpace(c.Query("unp")))
	if !registryIDPattern.MatchString(unp) {
		common.ApiErrorT(c, "Check the taxpayer number (UNP / INN)")
		return
	}
	unavailable := "The tax register is unavailable. Fill in the fields by hand."
	query := url.Values{"unp": {unp}, "charset": {"UTF-8"}, "type": {"json"}}
	request, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, taxRegistryURL+"?"+query.Encode(), nil)
	if err != nil {
		common.ApiErrorT(c, unavailable)
		return
	}
	response, err := taxRegistryClient.Do(request)
	if err != nil {
		common.SysError(common.LogText("tax register request failed: %v", err))
		common.ApiErrorT(c, unavailable)
		return
	}
	defer response.Body.Close()
	// The register answers 400 for a number it does not hold.
	if response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusNotFound {
		common.ApiErrorT(c, "Nothing was found for this number")
		return
	}
	var reply struct {
		Row struct {
			FullName string `json:"vnaimp"`
			Address  string `json:"vpadres"`
			State    string `json:"ckodsost"`
		} `json:"row"`
	}
	if response.StatusCode != http.StatusOK ||
		common.DecodeJson(io.LimitReader(response.Body, 64<<10), &reply) != nil || reply.Row.FullName == "" {
		common.ApiErrorT(c, unavailable)
		return
	}
	common.ApiSuccess(c, gin.H{
		"name":    reply.Row.FullName,
		"address": reply.Row.Address,
		"active":  reply.Row.State == taxRegistryActiveState,
	})
}
