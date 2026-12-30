package service

import (
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

const (
	// Active.by allows 400 messages an hour for all mailboxes together, and
	// customer emails must not be crowded out.
	salesAlertsPerHour = 30
	// More waiting alerts than this are sent as one summary.
	salesAlertsBeforeSummary = 5
	salesAlertBatch          = 100
	salesAlertKeptFor        = 30 * 24 * time.Hour
)

type salesAlertSender struct {
	sent []time.Time
	send func(subject, body string) error
}

// StartSalesAlertSender delivers stored alerts in the background. It does
// nothing until the sales mailbox is set in the environment.
func StartSalesAlertSender() {
	box, enabled := model.GetSalesAlertMailbox()
	if !enabled {
		return
	}
	sender := &salesAlertSender{send: func(subject, body string) error {
		return common.SendEmailFromMailbox(box.Account, box.Password, subject, box.Receiver, body)
	}}
	common.SysLog("sales alerts are on")
	go func() {
		for range time.Tick(30 * time.Second) {
			model.RunSalesReports(time.Now())
			sender.run(time.Now())
		}
	}()
}

func (s *salesAlertSender) run(now time.Time) {
	// Old messages are removed: they hold customer names.
	if err := model.DB.Where("created_at < ?", now.Add(-salesAlertKeptFor).Unix()).Delete(&model.SalesAlert{}).Error; err != nil {
		common.SysError("failed to remove old sales alerts: " + err.Error())
	}
	var alerts []model.SalesAlert
	if err := model.DB.Where("sent_at = ? AND next_attempt_at <= ?", 0, now.Unix()).Order("id").Limit(salesAlertBatch).Find(&alerts).Error; err != nil {
		common.SysError("failed to read sales alerts: " + err.Error())
		return
	}
	for len(s.sent) > 0 && now.Sub(s.sent[0]) >= time.Hour {
		s.sent = s.sent[1:]
	}
	groups := make([][]model.SalesAlert, 0, len(alerts))
	if len(alerts) > salesAlertsBeforeSummary {
		groups = append(groups, alerts)
	} else {
		for _, alert := range alerts {
			groups = append(groups, []model.SalesAlert{alert})
		}
	}
	for _, group := range groups {
		if len(s.sent) >= salesAlertsPerHour {
			return
		}
		subject, body := group[0].Subject, group[0].Body
		if len(group) > 1 {
			subject = fmt.Sprintf("Уведомления отдела продаж: %d", len(group))
			var summary strings.Builder
			for _, alert := range group {
				fmt.Fprintf(&summary, "<p><b>%s</b><br>\n%s</p>\n", html.EscapeString(alert.Subject), alert.Body)
			}
			body = summary.String()
		}
		s.sent = append(s.sent, now)
		if err := s.send(subject, body); err != nil {
			common.SysError("failed to send a sales alert: " + err.Error())
			// Wait longer after each failure, up to an hour.
			attempts := group[0].Attempts + 1
			delay := min(time.Minute<<min(attempts-1, 6), time.Hour)
			updateSalesAlerts(group, map[string]any{"attempts": attempts, "next_attempt_at": now.Add(delay).Unix()})
			return
		}
		updateSalesAlerts(group, map[string]any{"sent_at": now.Unix()})
	}
}

func updateSalesAlerts(alerts []model.SalesAlert, values map[string]any) {
	ids := make([]int, len(alerts))
	for i, alert := range alerts {
		ids[i] = alert.Id
	}
	if err := model.DB.Model(&model.SalesAlert{}).Where("id IN ?", ids).Updates(values).Error; err != nil {
		common.SysError("failed to update sales alerts: " + err.Error())
	}
}
