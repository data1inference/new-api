package operation_setting

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/config"
)

const (
	// MinPriceNoticeWorkingDays is the notice period promised in the public offer.
	MinPriceNoticeWorkingDays = 5
	// MaxPriceEmailsPerHour stays below the mail host's limit of 400 an hour.
	MaxPriceEmailsPerHour = 350
)

// PriceRateSetting controls price updates that follow the USD rate of the
// National Bank of Belarus. The rest of the price (supplier cost and markup) is
// not stored: existing prices are multiplied by the change of the rate.
type PriceRateSetting struct {
	Enabled bool `json:"enabled"`
	// BaseRate is the BYN per USD rate that current model prices are built on.
	BaseRate float64 `json:"base_rate"`
	// ThresholdPercent is the change of the rate, up or down, that starts a price change.
	ThresholdPercent  float64 `json:"threshold_percent"`
	NoticeWorkingDays int     `json:"notice_working_days"`
	EmailsPerHour     int     `json:"emails_per_hour"`
	// ExtraDaysOff are weekdays off that the Labour Code does not list, such as
	// transferred working days: YYYY-MM-DD, separated by commas.
	ExtraDaysOff string `json:"extra_days_off"`
}

// PriceRateState is what the daily check saw last.
type PriceRateState struct {
	Rate          float64 `json:"rate"`
	RateDate      string  `json:"rate_date"`
	CheckedAt     int64   `json:"checked_at"`
	LastError     string  `json:"last_error"`
	LastAlert     string  `json:"last_alert"`
	LastAlertedAt int64   `json:"last_alerted_at"`
}

var priceRateSetting = PriceRateSetting{
	ThresholdPercent:  3,
	NoticeWorkingDays: MinPriceNoticeWorkingDays,
	EmailsPerHour:     200,
	// Working day moved to Saturday 8 May by Resolution No. 499 of 3 October 2026.
	ExtraDaysOff: "2027-05-10",
}

var priceRateState PriceRateState

func init() {
	config.GlobalConfig.Register("price_rate_setting", &priceRateSetting)
	config.GlobalConfig.Register("price_rate_state", &priceRateState)
}

func GetPriceRateSetting() *PriceRateSetting { return &priceRateSetting }

func GetPriceRateState() *PriceRateState { return &priceRateState }

// ParseExtraDaysOff returns the listed dates as YYYY-MM-DD keys.
func ParseExtraDaysOff(value string) (map[string]bool, error) {
	days := make(map[string]bool)
	for day := range strings.SplitSeq(value, ",") {
		day = strings.TrimSpace(day)
		if day == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, day); err != nil {
			return nil, common.NewMessage("Extra days off must be dates like 2027-05-10, separated by commas")
		}
		days[day] = true
	}
	return days, nil
}

// ValidatePriceRateOption checks one saved value.
func ValidatePriceRateOption(key, value string) error {
	number, numberErr := strconv.ParseFloat(value, 64)
	inRange := func(low, high float64) bool {
		return numberErr == nil && number >= low && number <= high
	}
	whole := numberErr == nil && number == math.Trunc(number)
	switch strings.TrimPrefix(key, "price_rate_setting.") {
	case "base_rate":
		if value != "0" && !inRange(0.1, 1000) {
			return common.NewMessage("Enter the BYN per USD rate that current prices are built on")
		}
	case "threshold_percent":
		if !inRange(0.5, 10) {
			return common.NewMessage("The rate change must be from 0.5% to 10%")
		}
	case "notice_working_days":
		if !whole || !inRange(MinPriceNoticeWorkingDays, 30) {
			return common.NewMessage("The notice period must be from 5 to 30 working days")
		}
	case "emails_per_hour":
		if !whole || !inRange(1, MaxPriceEmailsPerHour) {
			return common.NewMessage("Emails per hour must be from 1 to 350")
		}
	case "extra_days_off":
		_, err := ParseExtraDaysOff(value)
		return err
	}
	return nil
}
