package service

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

const (
	priceRateInterval = 10 * time.Minute
	// priceRateMaxChangePercent guards against a wrong rate. A larger change has
	// to be entered by the owner.
	priceRateMaxChangePercent = 15
	priceRateMaxAge           = 5 * 24 * time.Hour
	priceRateFailureAlertTime = 48 * time.Hour
	priceRateCheckHour        = 9
	priceNoticeRetryTime      = 2 * time.Hour
	priceAppliedBannerTime    = 3 * 24 * time.Hour

	billingModeOption = "billing_setting.billing_mode"
	billingExprOption = "billing_setting.billing_expr"
)

// Belarus has had no daylight saving time since 2011.
var minskTime = time.FixedZone("Europe/Minsk", 3*60*60)

var nationalBankRateURL = "https://api.nbrb.by/exrates/rates/USD?parammode=2"

var sendPriceEmail = common.SendEmail

// PriceRateProblems is what keeps prices from being updated automatically.
type PriceRateProblems struct {
	// Currency: balances must be shown in a custom currency with rate 1, so
	// that model prices are BYN amounts.
	Currency bool `json:"currency"`
	BaseRate bool `json:"base_rate"`
	// Models have no price expression that can be multiplied.
	Models []string `json:"models"`
}

func (problems PriceRateProblems) Any() bool {
	return problems.Currency || problems.BaseRate || len(problems.Models) > 0
}

// PriceChangeView is what a customer sees about the latest price change.
type PriceChangeView struct {
	Id int `json:"id"`
	// Phase is "upcoming" or "applied".
	Phase         string                   `json:"phase"`
	ChangePercent float64                  `json:"change_percent"`
	OldRate       float64                  `json:"old_rate"`
	NewRate       float64                  `json:"new_rate"`
	EffectiveAt   int64                    `json:"effective_at"`
	Currency      string                   `json:"currency"`
	Models        []PriceChangeCustomerRow `json:"models"`
}

type PriceChangeCustomerRow struct {
	Model     string  `json:"model"`
	OldInput  float64 `json:"old_input"`
	NewInput  float64 `json:"new_input"`
	OldOutput float64 `json:"old_output"`
	NewOutput float64 `json:"new_output"`
}

// IsWorkingDay reports whether a day is a working day in Belarus. Transferred
// days off come from the settings. Saturdays that become working days are not
// counted, which can only make a notice period longer.
func IsWorkingDay(day time.Time, extraDaysOff map[string]bool) bool {
	if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
		return false
	}
	switch day.Format("01-02") {
	case "01-01", "01-02", "01-07", "03-08", "05-01", "05-09", "07-03", "11-07", "12-25":
		return false
	}
	date := day.Format(time.DateOnly)
	return !extraDaysOff[date] && date != radunitsa(day.Year()).Format(time.DateOnly)
}

// radunitsa is the ninth day after Orthodox Easter, by the Julian computus.
func radunitsa(year int) time.Time {
	a, b, c := year%4, year%7, year%19
	d := (19*c + 15) % 30
	e := (2*a + 4*b - d + 34) % 7
	return time.Date(year, time.Month((d+e+114)/31), (d+e+114)%31+1+13+9, 0, 0, 0, 0, time.UTC)
}

// PlanPriceNotice returns the end of the day by which all notices are expected
// to be sent and the start of the day after workingDays full working days.
func PlanPriceNotice(now time.Time, recipients int64, setting operation_setting.PriceRateSetting) (deadline, effective time.Time, err error) {
	extraDaysOff, err := operation_setting.ParseExtraDaysOff(setting.ExtraDaysOff)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	batch := int64(priceNoticeBatch(setting))
	runs := (recipients + batch - 1) / batch
	// The next run starts an interval after the previous one ended.
	finished := now.Add(time.Duration(runs)*(priceRateInterval+time.Minute) + priceNoticeRetryTime).In(minskTime)
	day := time.Date(finished.Year(), finished.Month(), finished.Day(), 0, 0, 0, 0, minskTime).AddDate(0, 0, 1)
	deadline = day.Add(-time.Second)
	for left := max(setting.NoticeWorkingDays, operation_setting.MinPriceNoticeWorkingDays); left > 0; day = day.AddDate(0, 0, 1) {
		if IsWorkingDay(day, extraDaysOff) {
			left--
		}
	}
	return deadline, day, nil
}

func priceNoticeBatch(setting operation_setting.PriceRateSetting) int {
	perHour := min(max(setting.EmailsPerHour, 1), operation_setting.MaxPriceEmailsPerHour)
	return max(1, perHour/int(time.Hour/priceRateInterval))
}

// buildPriceChangeModels multiplies the price of every model customers can use.
func buildPriceChangeModels(factor float64) ([]model.PriceChangeModel, []string, error) {
	names := model.GetEnabledModels()
	if len(names) == 0 {
		return nil, nil, nil
	}
	snapshot, err := model.GetModelPricingSnapshot(names)
	if err != nil {
		return nil, nil, err
	}
	expressions := make(map[string]string, len(snapshot.Entries))
	for _, entry := range snapshot.Entries {
		if entry.Configured[billingModeOption] == billing_setting.BillingModeTieredExpr {
			expressions[entry.ModelName], _ = entry.Configured[billingExprOption].(string)
		}
	}
	slices.Sort(names)
	var models []model.PriceChangeModel
	var unsupported []string
	for _, name := range names {
		change := model.PriceChangeModel{Model: name, OldExpr: expressions[name]}
		used := billingexpr.UsedVars(change.OldExpr)
		if !used["p"] || !used["c"] {
			unsupported = append(unsupported, name)
			continue
		}
		if change.NewExpr, err = billingexpr.ScalePrices(change.OldExpr, factor); err != nil {
			unsupported = append(unsupported, name)
			continue
		}
		pricesFor := func(expr string) (input, output float64, err error) {
			const million = 1e6
			if input, _, err = billingexpr.RunExpr(expr, billingexpr.TokenParams{P: million, Len: 1000}); err != nil {
				return 0, 0, err
			}
			output, _, err = billingexpr.RunExpr(expr, billingexpr.TokenParams{C: million, Len: 1000})
			return input / million, output / million, err
		}
		oldInput, oldOutput, oldErr := pricesFor(change.OldExpr)
		newInput, newOutput, newErr := pricesFor(change.NewExpr)
		if err := errors.Join(oldErr, newErr); err != nil {
			unsupported = append(unsupported, name)
			continue
		}
		change.OldInput, change.OldOutput, change.NewInput, change.NewOutput = oldInput, oldOutput, newInput, newOutput
		models = append(models, change)
	}
	return models, unsupported, nil
}

// GetPriceRateProblems checks whether prices can follow the rate.
func GetPriceRateProblems() (PriceRateProblems, error) {
	general := operation_setting.GetGeneralSetting()
	problems := PriceRateProblems{
		Currency: general.QuotaDisplayType != operation_setting.QuotaDisplayTypeCustom || general.CustomCurrencyExchangeRate != 1,
		BaseRate: operation_setting.GetPriceRateSetting().BaseRate <= 0,
	}
	models, unsupported, err := buildPriceChangeModels(1)
	problems.Models = unsupported
	if len(models) == 0 && len(unsupported) == 0 {
		problems.Models = []string{"-"}
	}
	return problems, err
}

func fetchNationalBankRate(ctx context.Context, now time.Time) (rate float64, date string, err error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, nationalBankRateURL, nil)
	if err != nil {
		return 0, "", err
	}
	response, err := GetHttpClient().Do(request)
	if err != nil {
		return 0, "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0, "", fmt.Errorf("National Bank returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return 0, "", err
	}
	var data struct {
		Date         string  `json:"Date"`
		Abbreviation string  `json:"Cur_Abbreviation"`
		Scale        float64 `json:"Cur_Scale"`
		OfficialRate float64 `json:"Cur_OfficialRate"`
	}
	if err := common.Unmarshal(body, &data); err != nil {
		return 0, "", err
	}
	date, _, _ = strings.Cut(data.Date, "T")
	published, err := time.ParseInLocation(time.DateOnly, date, minskTime)
	if err != nil || data.Abbreviation != "USD" || data.Scale <= 0 || data.OfficialRate <= 0 {
		return 0, "", errors.New("National Bank returned an unexpected answer")
	}
	if now.Sub(published) > priceRateMaxAge {
		return 0, "", fmt.Errorf("National Bank rate is out of date: %s", date)
	}
	return data.OfficialRate / data.Scale, date, nil
}

// RunPriceRate does one step: sends the next notices, applies a change whose
// date has come, and checks the rate once a day. Every step can be repeated.
func RunPriceRate(ctx context.Context, now time.Time, checkNow bool) error {
	change, err := model.GetLatestPriceChange()
	if err != nil {
		return err
	}
	if change != nil {
		if err := continuePriceChange(ctx, change, now); err != nil {
			return err
		}
	}
	setting := *operation_setting.GetPriceRateSetting()
	if !setting.Enabled {
		return nil
	}
	local := now.In(minskTime)
	checked := time.Unix(operation_setting.GetPriceRateState().CheckedAt, 0).In(minskTime)
	due := local.Hour() >= priceRateCheckHour && checked.Format(time.DateOnly) != local.Format(time.DateOnly)
	if !due && !checkNow {
		return nil
	}
	return checkPriceRate(ctx, now, setting)
}

func checkPriceRate(ctx context.Context, now time.Time, setting operation_setting.PriceRateSetting) error {
	state := operation_setting.GetPriceRateState()
	rate, date, err := fetchNationalBankRate(ctx, now)
	if err != nil {
		if saveErr := savePriceRateState(map[string]string{"last_error": err.Error()}); saveErr != nil {
			return errors.Join(err, saveErr)
		}
		if now.Sub(time.Unix(state.CheckedAt, 0)) > priceRateFailureAlertTime {
			alertPriceRateOwner(now, i18n.MsgPriceRateAlertFetch, map[string]any{"Error": err.Error()})
		}
		return err
	}
	saved := map[string]string{
		"rate": formatRate(rate), "rate_date": date, "last_error": "", "checked_at": strconv.FormatInt(now.Unix(), 10),
	}
	if err := savePriceRateState(saved); err != nil {
		return err
	}
	latest, err := model.GetLatestPriceChange()
	if err != nil {
		return err
	}
	if latest != nil && latest.IsOpen() {
		return nil
	}
	if setting.BaseRate > 0 {
		percent := changePercent(setting.BaseRate, rate)
		if math.Abs(percent) < max(setting.ThresholdPercent, 0.5) {
			return nil
		}
		if math.Abs(percent) > priceRateMaxChangePercent {
			return stopPriceRate(now, i18n.MsgPriceRateAlertImplausible, map[string]any{
				"OldRate": formatRate(setting.BaseRate), "NewRate": formatRate(rate), "Limit": priceRateMaxChangePercent,
			})
		}
	}
	problems, err := GetPriceRateProblems()
	if err != nil {
		return err
	}
	if problems.Any() {
		return stopPriceRate(now, i18n.MsgPriceRateAlertNotReady, map[string]any{"Models": strings.Join(problems.Models, ", ")})
	}
	models, _, err := buildPriceChangeModels(rate / setting.BaseRate)
	if err != nil {
		return err
	}
	recipients, err := model.CountPriceChangeRecipients()
	if err != nil {
		return err
	}
	deadline, effective, err := PlanPriceNotice(now, recipients, setting)
	if err != nil {
		return err
	}
	change := &model.PriceChange{
		OldRate: setting.BaseRate, NewRate: rate, RateDate: date,
		NoticeDeadline: deadline.Unix(), EffectiveAt: effective.Unix(), CreatedAt: now.Unix(),
	}
	if err := model.CreatePriceChange(change, models); err != nil {
		return err
	}
	common.SysLog(common.LogText("price change %d created: rate %s to %s, effective %s", change.Id, formatRate(change.OldRate), formatRate(change.NewRate), effective.Format(time.RFC3339)))
	if err := addPriceAnnouncement(now, "warning", i18n.MsgPriceChangeAnnouncement, priceChangeArgs(common.DefaultLanguage, change)); err != nil {
		common.SysError(common.LogText("failed to publish the price change announcement: %s", err.Error()))
	}
	notifyPriceRateOwner(i18n.MsgPriceRateOwnerCreated, func(lang string) map[string]any { return priceChangeArgs(lang, change) })
	return continuePriceChange(ctx, change, now)
}

func continuePriceChange(ctx context.Context, change *model.PriceChange, now time.Time) error {
	switch change.Status {
	case model.PriceChangeCancelled:
		if change.CancelNoticesDone {
			return nil
		}
		done, err := sendPriceNotices(ctx, change, true, now)
		if err != nil || !done {
			return err
		}
		_, err = model.MovePriceChange(change.Id, []string{model.PriceChangeCancelled}, map[string]any{"cancel_notices_done": true})
		return err
	case model.PriceChangeNotifying:
		done, err := sendPriceNotices(ctx, change, false, now)
		if err != nil {
			return err
		}
		if done {
			moved, err := model.MovePriceChange(change.Id, []string{model.PriceChangeNotifying}, map[string]any{"status": model.PriceChangeScheduled})
			if err != nil || !moved {
				return err
			}
			change.Status = model.PriceChangeScheduled
		}
	case model.PriceChangeApplying:
		return applyPriceChange(change, now)
	case model.PriceChangeScheduled:
	default:
		return nil
	}

	counts, err := model.CountPriceNotices(change)
	if err != nil {
		return err
	}
	if PriceChangeNeedsApproval(change, counts, now) {
		alertPriceRateOwner(now, i18n.MsgPriceRateAlertNotices, map[string]any{"Count": counts.Failed + counts.Late + counts.Pending})
		return nil
	}
	if change.Status != model.PriceChangeScheduled || now.Unix() < change.EffectiveAt {
		return nil
	}
	moved, err := model.MovePriceChange(change.Id, []string{model.PriceChangeScheduled}, map[string]any{"status": model.PriceChangeApplying})
	if err != nil || !moved {
		return err
	}
	return applyPriceChange(change, now)
}

// PriceChangeNeedsApproval reports that some customers did not get their email
// in time. New prices then wait for the owner's decision.
func PriceChangeNeedsApproval(change *model.PriceChange, counts model.PriceNoticeCounts, now time.Time) bool {
	if change.ApprovedAt > 0 {
		return false
	}
	return counts.Failed > 0 || counts.Late > 0 || (counts.Pending > 0 && now.Unix() > change.NoticeDeadline)
}

// sendPriceNotices sends one batch and reports whether nothing is left.
func sendPriceNotices(ctx context.Context, change *model.PriceChange, cancellation bool, now time.Time) (bool, error) {
	batch := priceNoticeBatch(*operation_setting.GetPriceRateSetting())
	recipients, err := model.GetPendingPriceNotices(change.Id, cancellation, batch)
	if err != nil {
		return false, err
	}
	models, err := change.Models()
	if err != nil {
		return false, err
	}
	started := time.Now()
	for _, recipient := range recipients {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		if recipient.User.Email == "" || recipient.User.Status != common.UserStatusEnabled {
			if err := model.FinishPriceNotice(recipient.Notice, cancellation, model.PriceNoticeNone, now); err != nil {
				return false, err
			}
			continue
		}
		if started, err := model.StartPriceNotice(recipient.Notice, cancellation); err != nil || !started {
			return false, err
		}
		subject, content := priceChangeEmail(recipient.User.GetSetting().Language, change, models, cancellation)
		status := model.PriceNoticeSent
		if err := sendPriceEmail(subject, recipient.User.Email, content); err != nil {
			status = model.PriceNoticeFailed
			common.SysError(common.LogText("failed to send price notice to user %d: %s", recipient.User.Id, err.Error()))
		}
		if err := model.FinishPriceNotice(recipient.Notice, cancellation, status, now.Add(time.Since(started))); err != nil {
			return false, err
		}
	}
	left, err := model.GetPendingPriceNotices(change.Id, cancellation, 1)
	return len(left) == 0, err
}

// applyPriceChange saves the announced prices. It can be repeated after a crash:
// models that already have the new price are skipped.
func applyPriceChange(change *model.PriceChange, now time.Time) error {
	models, err := change.Models()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(models))
	for _, item := range models {
		names = append(names, item.Model)
	}
	snapshot, err := model.GetModelPricingSnapshot(names)
	if err != nil {
		return err
	}
	entries := make(map[string]model.ModelPricingEntry, len(snapshot.Entries))
	for _, entry := range snapshot.Entries {
		entries[entry.ModelName] = entry
	}
	var changes []model.ModelPricingChange
	var conflicts []string
	for _, item := range models {
		entry := entries[item.Model]
		current, _ := entry.Configured[billingExprOption].(string)
		if current == item.NewExpr || current == "" {
			// Applied before a crash, or the model was removed meanwhile.
			continue
		}
		if current != item.OldExpr {
			conflicts = append(conflicts, item.Model)
			continue
		}
		entry.Configured[billingExprOption] = item.NewExpr
		changes = append(changes, model.ModelPricingChange{ModelName: item.Model, ExpectedVersion: entry.Version, Pricing: entry.Configured})
	}
	if len(conflicts) == 0 && len(changes) > 0 {
		if err := model.UpdateModelPricing(changes); errors.Is(err, model.ErrModelPricingConflict) {
			conflicts = names
		} else if err != nil {
			return err
		}
	}
	if len(conflicts) > 0 {
		// Customers were promised other prices, so the owner has to decide.
		if _, err := model.MovePriceChange(change.Id, []string{model.PriceChangeApplying}, map[string]any{"status": model.PriceChangeScheduled}); err != nil {
			return err
		}
		alertPriceRateOwner(now, i18n.MsgPriceRateAlertConflict, map[string]any{"Models": strings.Join(conflicts, ", ")})
		return errors.New("model prices were edited after the price change was announced")
	}
	if err := model.UpdateOption("price_rate_setting.base_rate", formatRate(change.NewRate)); err != nil {
		return err
	}
	if _, err := model.MovePriceChange(change.Id, []string{model.PriceChangeApplying}, map[string]any{"status": model.PriceChangeApplied, "applied_at": now.Unix()}); err != nil {
		return err
	}
	common.SysLog(common.LogText("price change %d applied", change.Id))
	notifyPriceRateOwner(i18n.MsgPriceRateOwnerApplied, func(lang string) map[string]any { return priceChangeArgs(lang, change) })
	return nil
}

// CancelPriceChange stops an announced change, tells customers, and turns the
// automatic update off: the rate that caused the change is still there.
func CancelPriceChange(id, userID int, now time.Time) (bool, error) {
	cancelled, err := model.CancelPriceChange(id, userID, now)
	if err != nil || !cancelled {
		return cancelled, err
	}
	if err := model.UpdateOption("price_rate_setting.enabled", "false"); err != nil {
		return true, err
	}
	change, err := model.GetLatestPriceChange()
	if err != nil || change == nil {
		return true, err
	}
	return true, addPriceAnnouncement(now, "success", i18n.MsgPriceChangeCancelAnnouncement, priceChangeArgs(common.DefaultLanguage, change))
}

// GetPriceChangeView returns the banner for a customer, or nil when there is
// nothing to show or the customer has closed it.
func GetPriceChangeView(userID int, now time.Time) (*PriceChangeView, error) {
	change, err := model.GetLatestPriceChange()
	if err != nil || change == nil {
		return nil, err
	}
	phase, since := "", int64(0)
	switch {
	case change.Status == model.PriceChangeApplied && now.Unix() < change.AppliedAt+int64(priceAppliedBannerTime.Seconds()):
		phase, since = "applied", change.AppliedAt
	case change.IsOpen() && now.Unix() < change.EffectiveAt:
		phase, since = "upcoming", 1
	default:
		return nil, nil
	}
	dismissedAt, err := model.GetPriceNoticeDismissedAt(change.Id, userID)
	if err != nil || dismissedAt >= since {
		return nil, err
	}
	models, err := change.Models()
	if err != nil {
		return nil, err
	}
	view := &PriceChangeView{
		Id: change.Id, Phase: phase, ChangePercent: changePercent(change.OldRate, change.NewRate),
		OldRate: change.OldRate, NewRate: change.NewRate, EffectiveAt: change.EffectiveAt,
		Currency: operation_setting.GetCurrencySymbol(), Models: make([]PriceChangeCustomerRow, 0, len(models)),
	}
	for _, item := range models {
		view.Models = append(view.Models, PriceChangeCustomerRow{
			Model: item.Model, OldInput: item.OldInput, NewInput: item.NewInput, OldOutput: item.OldOutput, NewOutput: item.NewOutput,
		})
	}
	return view, nil
}

func priceChangeEmail(lang string, change *model.PriceChange, models []model.PriceChangeModel, cancellation bool) (subject, content string) {
	args := priceChangeArgs(lang, change)
	if cancellation {
		return i18n.Translate(lang, i18n.MsgPriceChangeCancelSubject, args),
			"<p>" + i18n.Translate(lang, i18n.MsgPriceChangeCancelBody, args) + "</p>"
	}
	const cell = `<td style="padding:6px 12px;border:1px solid #ddd">%s</td>`
	var rows strings.Builder
	for _, item := range models {
		rows.WriteString("<tr>")
		for _, value := range []string{
			html.EscapeString(item.Model),
			formatPrice(lang, item.OldInput) + " → <strong>" + formatPrice(lang, item.NewInput) + "</strong>",
			formatPrice(lang, item.OldOutput) + " → <strong>" + formatPrice(lang, item.NewOutput) + "</strong>",
		} {
			fmt.Fprintf(&rows, cell, value)
		}
		rows.WriteString("</tr>")
	}
	header := ""
	for _, key := range []string{i18n.MsgPriceChangeColumnModel, i18n.MsgPriceChangeColumnInput, i18n.MsgPriceChangeColumnOutput} {
		header += fmt.Sprintf(cell, "<strong>"+i18n.Translate(lang, key)+"</strong>")
	}
	link := html.EscapeString(PaymentReturnURL("/pricing"))
	content = "<p>" + i18n.Translate(lang, i18n.MsgPriceChangeIntro, args) + "</p>" +
		"<p>" + i18n.Translate(lang, i18n.MsgPriceChangeUnit, args) + "</p>" +
		`<table style="border-collapse:collapse"><tr>` + header + "</tr>" + rows.String() + "</table>" +
		"<p>" + i18n.Translate(lang, i18n.MsgPriceChangeDetails, args) + "</p>" +
		`<p><a href="` + link + `">` + link + "</a></p>"
	// Mail servers reject lines longer than 998 bytes (RFC 5321).
	content = strings.NewReplacer("</p>", "</p>\r\n", "</td>", "</td>\r\n", "</tr>", "</tr>\r\n").Replace(content)
	return i18n.Translate(lang, i18n.MsgPriceChangeSubject, args), content
}

func priceChangeArgs(lang string, change *model.PriceChange) map[string]any {
	percent := changePercent(change.OldRate, change.NewRate)
	sign := "+"
	if percent < 0 {
		sign = "−"
	}
	return map[string]any{
		"SystemName": common.SystemName,
		"Percent":    sign + localDecimal(lang, strconv.FormatFloat(math.Abs(percent), 'f', 1, 64)),
		"OldRate":    localDecimal(lang, formatRate(change.OldRate)),
		"NewRate":    localDecimal(lang, formatRate(change.NewRate)),
		"Date":       time.Unix(change.EffectiveAt, 0).In(minskTime).Format("02.01.2006"),
		"Currency":   operation_setting.GetCurrencySymbol(),
	}
}

func changePercent(oldRate, newRate float64) float64 { return (newRate/oldRate - 1) * 100 }

func formatRate(rate float64) string { return strconv.FormatFloat(rate, 'f', -1, 64) }

func formatPrice(lang string, price float64) string {
	return localDecimal(lang, strconv.FormatFloat(price, 'f', 4, 64))
}

func localDecimal(lang, number string) string {
	if lang == "" {
		lang = common.DefaultLanguage
	}
	if strings.HasPrefix(strings.ToLower(lang), "ru") {
		return strings.Replace(number, ".", ",", 1)
	}
	return number
}

// addPriceAnnouncement adds an entry to the bell in the portal header.
func addPriceAnnouncement(now time.Time, kind, key string, args map[string]any) error {
	announcements := console_setting.GetAnnouncements()
	if len(announcements) >= 100 {
		return errors.New("the announcement list is full")
	}
	id := 0
	for _, announcement := range announcements {
		if value, ok := announcement["id"].(float64); ok {
			id = max(id, int(value))
		}
	}
	encoded, err := common.Marshal(append(announcements, map[string]any{
		"id": id + 1, "type": kind, "publishDate": now.UTC().Format(time.RFC3339),
		"content": i18n.Translate(common.DefaultLanguage, key, args), "extra": "",
	}))
	if err != nil {
		return err
	}
	if err := console_setting.ValidateConsoleSettings(string(encoded), "Announcements"); err != nil {
		return err
	}
	return model.UpdateOption("console_setting.announcements", string(encoded))
}

func savePriceRateState(values map[string]string) error {
	options := make(map[string]string, len(values))
	for key, value := range values {
		options["price_rate_state."+key] = value
	}
	return model.UpdateOptionsBulk(options)
}

// stopPriceRate reports a reason not to change prices and keeps it on the
// settings page.
func stopPriceRate(now time.Time, key string, args map[string]any) error {
	reason := i18n.Translate(i18n.LangEn, key, args)
	if err := savePriceRateState(map[string]string{"last_error": reason}); err != nil {
		return err
	}
	alertPriceRateOwner(now, key, args)
	return errors.New(reason)
}

// alertPriceRateOwner sends one kind of alert at most once a day.
func alertPriceRateOwner(now time.Time, key string, args map[string]any) {
	state := operation_setting.GetPriceRateState()
	if state.LastAlert == key && now.Sub(time.Unix(state.LastAlertedAt, 0)) < 24*time.Hour {
		return
	}
	notifyPriceRateOwner(key, func(string) map[string]any { return args })
	if err := savePriceRateState(map[string]string{"last_alert": key, "last_alerted_at": strconv.FormatInt(now.Unix(), 10)}); err != nil {
		common.SysError(common.LogText("failed to save the price rate alert: %s", err.Error()))
	}
}

func notifyPriceRateOwner(key string, args func(lang string) map[string]any) {
	var owners []model.User
	if err := model.DB.Select("id", "email", "setting").
		Where("status = ? AND role = ?", common.UserStatusEnabled, common.RoleRootUser).Find(&owners).Error; err != nil {
		common.SysError(common.LogText("failed to query administrators to notify: %s", err.Error()))
		return
	}
	for _, owner := range owners {
		if owner.Email == "" {
			common.SysError(common.LogText("price notice for the owner was not sent: user %d has no email", owner.Id))
			continue
		}
		lang := owner.GetSetting().Language
		values := args(lang)
		escaped := make(map[string]any, len(values))
		for name, value := range values {
			escaped[name] = html.EscapeString(fmt.Sprint(value))
		}
		link := html.EscapeString(PaymentReturnURL("/system-settings/billing/exchange-rate"))
		subject := i18n.Translate(lang, i18n.MsgPriceRateOwnerSubject, map[string]any{"SystemName": common.SystemName})
		content := "<p>" + i18n.Translate(lang, key, escaped) + `</p><p><a href="` + link + `">` + link + "</a></p>"
		if err := sendPriceEmail(subject, owner.Email, content); err != nil {
			common.SysError(common.LogText("failed to send price notice to user %d: %s", owner.Id, err.Error()))
		}
	}
}
