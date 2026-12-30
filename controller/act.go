package controller

import (
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

func GetSelfActs(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	acts, total, err := model.ListActs(c.GetInt("id"), pageInfo)
	respondActs(c, pageInfo, acts, total, err)
}

// GetAllActs lists the acts of every business customer.
func GetAllActs(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	acts, total, err := model.ListAllActs(strings.TrimSpace(c.Query("keyword")), pageInfo)
	respondActs(c, pageInfo, acts, total, err)
}

func respondActs(c *gin.Context, pageInfo *common.PageInfo, acts []*model.Act, total int64, err error) {
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(acts)
	common.ApiSuccess(c, pageInfo)
}

func GetSelfActPDF(c *gin.Context) {
	userID := c.GetInt("id")
	if userID <= 0 {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	sendActPDF(c, userID)
}

// GetActPDF sends any act to the main administrator.
func GetActPDF(c *gin.Context) {
	sendActPDF(c, 0)
}

func sendActPDF(c *gin.Context, userID int) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiErrorT(c, "Invalid parameters")
		return
	}
	act, err := model.GetActDocument(userID, id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	// Header names stay in Latin letters, without the Cyrillic prefix.
	name := "act-" + strings.TrimPrefix(act.Number, "А-") + ".pdf"
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/pdf", act.PDF)
}
