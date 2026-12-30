package controller

import (
	"context"
	"errors"
	"fmt"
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
	registryIDPattern = regexp.MustCompile(`^[0-9]{9}$`)
)

const (
	taxRegistryActiveState = "1"
	// A slow register must not hold up saving.
	taxRegistrySaveTimeout = 4 * time.Second
)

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
	previous, err := model.SaveLegalEntity(&entity)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	// The details are already saved: the register only adds a warning.
	ctx, cancel := context.WithTimeout(c.Request.Context(), taxRegistrySaveTimeout)
	defer cancel()
	// The record says who changed the details and when, not what they are.
	recordUserSecurityAudit(c, entity.UserId, "user.legal_entity_save", nil)
	warning := registryWarning(ctx, &entity)
	model.AlertLegalEntitySaved(previous, &entity, warning)
	common.ApiSuccess(c, struct {
		model.LegalEntity
		RegistryWarning string `json:"registry_warning,omitempty"`
	}{entity, warning})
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

type registeredTaxpayer struct {
	FullName string `json:"vnaimp"`
	Address  string `json:"vpadres"`
	State    string `json:"ckodsost"`
}

var errTaxpayerNotFound = errors.New("taxpayer not found")

// queryTaxRegistry reads one taxpayer. Any error other than
// errTaxpayerNotFound means the register could not be asked.
func queryTaxRegistry(ctx context.Context, unp string) (*registeredTaxpayer, error) {
	query := url.Values{"unp": {unp}, "charset": {"UTF-8"}, "type": {"json"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, taxRegistryURL+"?"+query.Encode(), nil)
	if err != nil {
		return nil, err
	}
	response, err := taxRegistryClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	// The register answers 400 for a number it does not hold.
	if response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusNotFound {
		return nil, errTaxpayerNotFound
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tax register answered %d", response.StatusCode)
	}
	var reply struct {
		Row registeredTaxpayer `json:"row"`
	}
	if err := common.DecodeJson(io.LimitReader(response.Body, 64<<10), &reply); err != nil {
		return nil, err
	}
	if reply.Row.FullName == "" {
		return nil, errors.New("tax register reply has no name")
	}
	return &reply.Row, nil
}

// registryWarning says why saved details deserve a second look: "not_found",
// "inactive" or nothing. An unreachable register gives no warning.
func registryWarning(ctx context.Context, entity *model.LegalEntity) string {
	if entity.LegalAddress.Country != "BY" {
		return ""
	}
	taxpayer, err := queryTaxRegistry(ctx, entity.TaxId)
	switch {
	case errors.Is(err, errTaxpayerNotFound):
		return "not_found"
	case err != nil:
		common.SysError(common.LogText("tax register request failed: %v", err))
		return ""
	case taxpayer.State != taxRegistryActiveState:
		return "inactive"
	}
	return ""
}

// LookupTaxpayer returns the name and address the state register holds for a
// Belarusian taxpayer number, to prefill the form.
func LookupTaxpayer(c *gin.Context) {
	unp := strings.ToUpper(strings.TrimSpace(c.Query("unp")))
	if !registryIDPattern.MatchString(unp) {
		common.ApiErrorT(c, "Check the taxpayer number (UNP / INN)")
		return
	}
	taxpayer, err := queryTaxRegistry(c.Request.Context(), unp)
	if errors.Is(err, errTaxpayerNotFound) {
		common.ApiErrorT(c, "Nothing was found for this number")
		return
	}
	if err != nil {
		common.SysError(common.LogText("tax register request failed: %v", err))
		common.ApiErrorT(c, "The tax register is unavailable. Fill in the fields by hand.")
		return
	}
	common.ApiSuccess(c, gin.H{
		"name":    taxpayer.FullName,
		"address": taxpayer.Address,
		"active":  taxpayer.State == taxRegistryActiveState,
	})
}
