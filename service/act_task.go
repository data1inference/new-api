package service

import (
	"errors"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/invoicepdf"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
	"gorm.io/gorm"
)

const (
	actTaskInterval = 10 * time.Minute
	// Few messages per run keep within the hourly limit of the mail provider.
	actEmailsPerRun  = 5
	actEmailAttempts = 24
)

// RussianAddress writes an address the way it appears in documents.
func RussianAddress(a model.LegalEntityAddress) string {
	country := "Республика Беларусь"
	if a.Country != "BY" {
		country = a.Country
		if region, err := language.ParseRegion(a.Country); err == nil {
			country = display.Regions(language.Russian).Name(region)
		}
	}
	return strings.Join([]string{country, a.PostalCode, a.City, a.Street}, ", ")
}

// RenderAct draws the act with the given company details.
func RenderAct(act *model.Act, buyer *model.LegalEntity, from, to time.Time) ([]byte, error) {
	return invoicepdf.RenderAct(invoicepdf.Act{
		Number:        act.Number,
		IssuedOn:      time.Unix(act.IssuedAt, 0).In(model.InvoiceLocation),
		From:          from,
		To:            to,
		AmountKopecks: act.AmountKopecks,
		Buyer:         invoicepdf.Party{Name: buyer.Name, Details: []string{"УНП " + buyer.TaxId, RussianAddress(buyer.LegalAddress)}},
	})
}

// StartActTask creates the monthly acts when they fall due and tells customers
// by email.
func StartActTask() {
	go func() {
		run := func() {
			if err := model.CreateDueActs(time.Now(), RenderAct); err != nil {
				common.SysError("failed to create acts: " + err.Error())
			}
			SendActEmails(time.Now(), common.SendEmail)
		}
		run()
		for range time.Tick(actTaskInterval) {
			run()
		}
	}()
}

// SendActEmails notifies the owners of new acts. A failed message is tried
// again on a later run.
func SendActEmails(now time.Time, send func(subject, receiver, content string) error) {
	var acts []model.Act
	if err := model.DB.Omit("pdf").Where("emailed_at = ? AND email_attempts < ?", 0, actEmailAttempts).
		Order("email_attempts, id").Limit(actEmailsPerRun).Find(&acts).Error; err != nil {
		common.SysError("failed to read acts to announce: " + err.Error())
		return
	}
	for _, act := range acts {
		var user model.User
		err := model.DB.Select("id", "email").First(&user, act.UserId).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			common.SysError("failed to read the account of an act: " + err.Error())
			continue
		}
		values := map[string]any{"emailed_at": -1}
		if user.Email != "" {
			content := fmt.Sprintf("<p>Здравствуйте.</p><p>В личном кабинете доступен акт об оказании услуг № %s для %s на сумму %d,%02d BYN.</p>"+
				`<p><a href="%s">Открыть раздел «Кошелек»</a>, вкладка «Акты».</p>`,
				html.EscapeString(act.Number), html.EscapeString(act.CustomerName), act.AmountKopecks/100, act.AmountKopecks%100,
				html.EscapeString(strings.TrimRight(system_setting.ServerAddress, "/")+"/wallet"))
			if err := send("Акт об оказании услуг № "+act.Number, user.Email, content); err != nil {
				common.SysError("failed to send an act notice: " + err.Error())
				values = map[string]any{"email_attempts": act.EmailAttempts + 1}
			} else {
				values = map[string]any{"emailed_at": now.Unix()}
			}
		}
		if err := model.DB.Model(&model.Act{}).Where("id = ?", act.Id).Updates(values).Error; err != nil {
			common.SysError("failed to update an act: " + err.Error())
		}
	}
}
