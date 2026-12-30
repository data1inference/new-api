package service

import (
	"errors"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/model"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSalesAlertSender(t *testing.T) {
	require.NoError(t, model.DB.AutoMigrate(&model.SalesAlert{}))
	t.Cleanup(func() { require.NoError(t, model.DB.Migrator().DropTable(&model.SalesAlert{})) })
	now := time.Now()
	queue := func(count int) {
		for range count {
			require.NoError(t, model.DB.Create(&model.SalesAlert{Subject: "event", Body: "body", CreatedAt: now.Unix()}).Error)
		}
	}
	var subjects []string
	var failure error
	sender := &salesAlertSender{send: func(subject, _ string) error {
		if failure == nil {
			subjects = append(subjects, subject)
		}
		return failure
	}}

	// A failed message stays and is tried again later, not at once.
	queue(1)
	failure = errors.New("mail server is down")
	sender.run(now)
	failure = nil
	sender.run(now.Add(30 * time.Second))
	assert.Empty(t, subjects)
	sender.run(now.Add(2 * time.Minute))
	sender.run(now.Add(3 * time.Minute))
	assert.Equal(t, []string{"event"}, subjects, "sent once")

	// Many waiting alerts become one summary.
	subjects = nil
	queue(12)
	sender.run(now.Add(4 * time.Minute))
	assert.Equal(t, []string{"Уведомления отдела продаж: 12"}, subjects)

	// No more than the hourly number of messages; the rest wait.
	subjects = nil
	later := now.Add(2 * time.Hour)
	for range salesAlertsPerHour + 1 {
		queue(1)
		sender.run(later)
	}
	assert.Len(t, subjects, salesAlertsPerHour)
	sender.run(later.Add(time.Hour))
	assert.Len(t, subjects, salesAlertsPerHour+1)

	// Old messages hold customer names, so they are removed.
	sender.run(now.Add(salesAlertKeptFor + 3*time.Hour))
	var left int64
	require.NoError(t, model.DB.Model(&model.SalesAlert{}).Count(&left).Error)
	assert.Zero(t, left)
}
