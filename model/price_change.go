package model

import (
	"errors"
	"time"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

const (
	PriceChangeNotifying = "notifying" // notices are being sent
	PriceChangeScheduled = "scheduled" // notices are sent, waiting for the date
	PriceChangeApplying  = "applying"  // new prices are being saved
	PriceChangeApplied   = "applied"
	PriceChangeCancelled = "cancelled"

	PriceNoticePending = "pending"
	PriceNoticeSent    = "sent"
	PriceNoticeFailed  = "failed"
	// PriceNoticeNone means the customer has no email address or is no longer
	// active; the portal notice is then the only one.
	PriceNoticeNone = "none"

	priceNoticeMaxAttempts = 5
	priceNoticeBatchSize   = 500
)

var openPriceChangeStatuses = []string{PriceChangeNotifying, PriceChangeScheduled, PriceChangeApplying}

// PriceChange is one announced change of all model prices after a change of the
// exchange rate. The rate and the new prices are fixed when it is created.
type PriceChange struct {
	Id      int     `json:"id"`
	Status  string  `json:"status" gorm:"type:varchar(16);index"`
	OldRate float64 `json:"old_rate"`
	NewRate float64 `json:"new_rate"`
	// RateDate is the date of the National Bank rate, YYYY-MM-DD.
	RateDate string `json:"rate_date" gorm:"type:varchar(10)"`
	// Prices is a JSON array of PriceChangeModel.
	Prices string `json:"-" gorm:"type:text"`
	// NoticeDeadline is the last moment a notice may be sent to give the full
	// notice period before EffectiveAt.
	NoticeDeadline int64 `json:"notice_deadline" gorm:"type:bigint"`
	EffectiveAt    int64 `json:"effective_at" gorm:"type:bigint"`
	// ApprovedBy is the owner who allowed the change although some emails
	// failed or were late.
	ApprovedBy  int   `json:"approved_by"`
	ApprovedAt  int64 `json:"approved_at" gorm:"type:bigint"`
	AppliedAt   int64 `json:"applied_at" gorm:"type:bigint"`
	CancelledBy int   `json:"cancelled_by"`
	CancelledAt int64 `json:"cancelled_at" gorm:"type:bigint"`
	// CancelNoticesDone is set when everyone who got the notice was told about
	// the cancellation.
	CancelNoticesDone bool  `json:"cancel_notices_done"`
	CreatedAt         int64 `json:"created_at" gorm:"type:bigint"`
}

// PriceChangeModel is the old and new price of one model.
type PriceChangeModel struct {
	Model     string  `json:"model"`
	OldExpr   string  `json:"old_expr"`
	NewExpr   string  `json:"new_expr"`
	OldInput  float64 `json:"old_input"`
	NewInput  float64 `json:"new_input"`
	OldOutput float64 `json:"old_output"`
	NewOutput float64 `json:"new_output"`
}

// PriceChangeNotice records how one customer was told about a change. It holds
// no email address.
type PriceChangeNotice struct {
	Id            int    `json:"id"`
	PriceChangeId int    `json:"price_change_id" gorm:"not null;uniqueIndex:idx_price_notice,priority:1"`
	UserId        int    `json:"user_id" gorm:"not null;uniqueIndex:idx_price_notice,priority:2;index"`
	EmailStatus   string `json:"email_status" gorm:"type:varchar(16)"`
	EmailAttempts int    `json:"email_attempts"`
	EmailSentAt   int64  `json:"email_sent_at" gorm:"type:bigint"`
	// CancelStatus is empty until the change is cancelled.
	CancelStatus   string `json:"cancel_status" gorm:"type:varchar(16)"`
	CancelAttempts int    `json:"cancel_attempts"`
	CancelSentAt   int64  `json:"cancel_sent_at" gorm:"type:bigint"`
	// DismissedAt is when the customer closed the banner in the portal.
	DismissedAt int64 `json:"dismissed_at" gorm:"type:bigint"`
}

// PriceNoticeCounts is the delivery summary of a change.
type PriceNoticeCounts struct {
	Pending   int64 `json:"pending"`
	Sent      int64 `json:"sent"`
	Failed    int64 `json:"failed"`
	NoEmail   int64 `json:"no_email"`
	Late      int64 `json:"late"`
	Dismissed int64 `json:"dismissed"`
}

func (change *PriceChange) Models() ([]PriceChangeModel, error) {
	var models []PriceChangeModel
	err := common.UnmarshalJsonStr(change.Prices, &models)
	return models, err
}

func (change *PriceChange) IsOpen() bool {
	return change.Status == PriceChangeNotifying || change.Status == PriceChangeScheduled || change.Status == PriceChangeApplying
}

// CountPriceChangeRecipients counts the accounts a new change must reach.
func CountPriceChangeRecipients() (int64, error) {
	var count int64
	err := DB.Model(&User{}).Where("status = ?", common.UserStatusEnabled).Count(&count).Error
	return count, err
}

// CreatePriceChange saves a change and one notice for every active account.
func CreatePriceChange(change *PriceChange, models []PriceChangeModel) error {
	encoded, err := common.Marshal(models)
	if err != nil {
		return err
	}
	change.Prices = string(encoded)
	change.Status = PriceChangeNotifying
	return DB.Transaction(func(tx *gorm.DB) error {
		var open int64
		if err := tx.Model(&PriceChange{}).Where("status IN ?", openPriceChangeStatuses).Count(&open).Error; err != nil {
			return err
		}
		if open > 0 {
			return errors.New("another price change is open")
		}
		if err := tx.Create(change).Error; err != nil {
			return err
		}
		for lastID := 0; ; {
			var ids []int
			if err := tx.Model(&User{}).Where("status = ? AND id > ?", common.UserStatusEnabled, lastID).
				Order("id").Limit(priceNoticeBatchSize).Pluck("id", &ids).Error; err != nil {
				return err
			}
			if len(ids) == 0 {
				return nil
			}
			notices := make([]PriceChangeNotice, 0, len(ids))
			for _, id := range ids {
				notices = append(notices, PriceChangeNotice{PriceChangeId: change.Id, UserId: id, EmailStatus: PriceNoticePending})
			}
			if err := tx.Create(&notices).Error; err != nil {
				return err
			}
			lastID = ids[len(ids)-1]
		}
	})
}

// GetLatestPriceChange returns the newest change, or nil when there is none.
func GetLatestPriceChange() (*PriceChange, error) {
	var changes []PriceChange
	if err := DB.Order("id desc").Limit(1).Find(&changes).Error; err != nil || len(changes) == 0 {
		return nil, err
	}
	return &changes[0], nil
}

// HasPriceChangeWork reports whether a change still needs notices or its date.
func HasPriceChangeWork() (bool, error) {
	latest, err := GetLatestPriceChange()
	if err != nil || latest == nil {
		return false, err
	}
	return latest.IsOpen() || (latest.Status == PriceChangeCancelled && !latest.CancelNoticesDone), nil
}

// MovePriceChange changes the status of a change only from an expected one, so
// that cancelling and applying cannot both succeed.
func MovePriceChange(id int, from []string, updates map[string]any) (bool, error) {
	result := DB.Model(&PriceChange{}).Where("id = ? AND status IN ?", id, from).Updates(updates)
	return result.RowsAffected == 1, result.Error
}

// CancelPriceChange stops a change that is not applied yet and queues a
// cancellation notice for everyone who may have got the first one.
func CancelPriceChange(id, userID int, now time.Time) (bool, error) {
	cancelled := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&PriceChange{}).
			Where("id = ? AND status IN ?", id, []string{PriceChangeNotifying, PriceChangeScheduled}).
			Updates(map[string]any{"status": PriceChangeCancelled, "cancelled_by": userID, "cancelled_at": now.Unix()})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		cancelled = true
		return tx.Model(&PriceChangeNotice{}).
			Where("price_change_id = ? AND email_attempts > 0", id).
			Update("cancel_status", PriceNoticePending).Error
	})
	return cancelled && err == nil, err
}

// PriceNoticeRecipient is a notice joined with what is needed to send it.
type PriceNoticeRecipient struct {
	Notice PriceChangeNotice
	User   User
}

// GetPendingPriceNotices returns the next notices to send. cancellation selects
// the notices about a cancelled change.
func GetPendingPriceNotices(changeID int, cancellation bool, limit int) ([]PriceNoticeRecipient, error) {
	column, attempts := "email_status", "email_attempts"
	if cancellation {
		column, attempts = "cancel_status", "cancel_attempts"
	}
	var notices []PriceChangeNotice
	// Fewer attempts first: a failing address must not hold back the others.
	if err := DB.Where("price_change_id = ? AND "+column+" = ?", changeID, PriceNoticePending).
		Order(attempts + ", id").Limit(limit).Find(&notices).Error; err != nil || len(notices) == 0 {
		return nil, err
	}
	ids := make([]int, 0, len(notices))
	for _, notice := range notices {
		ids = append(ids, notice.UserId)
	}
	var users []User
	if err := DB.Select("id", "email", "status", "setting").Where("id IN ?", ids).Find(&users).Error; err != nil {
		return nil, err
	}
	byID := make(map[int]User, len(users))
	for _, user := range users {
		byID[user.Id] = user
	}
	recipients := make([]PriceNoticeRecipient, 0, len(notices))
	for _, notice := range notices {
		recipients = append(recipients, PriceNoticeRecipient{Notice: notice, User: byID[notice.UserId]})
	}
	return recipients, nil
}

// StartPriceNotice counts an attempt before the email is sent. It returns false
// when the change was cancelled meanwhile: the
// row lock makes sure that everyone who gets the first notice after that point
// also gets the cancellation.
func StartPriceNotice(notice PriceChangeNotice, cancellation bool) (bool, error) {
	column, status := "email_attempts", PriceChangeNotifying
	if cancellation {
		column, status = "cancel_attempts", PriceChangeCancelled
	}
	started := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		var change PriceChange
		if err := lockForUpdate(tx).Select("id", "status").First(&change, notice.PriceChangeId).Error; err != nil {
			return err
		}
		if change.Status != status {
			return nil
		}
		started = true
		return tx.Model(&PriceChangeNotice{}).Where("id = ?", notice.Id).Update(column, gorm.Expr(column+" + 1")).Error
	})
	return started && err == nil, err
}

// FinishPriceNotice saves the outcome of a started notice. A failed one stays
// pending until its attempts are used up.
func FinishPriceNotice(notice PriceChangeNotice, cancellation bool, status string, now time.Time) error {
	prefix, attempts := "email", notice.EmailAttempts
	if cancellation {
		prefix, attempts = "cancel", notice.CancelAttempts
	}
	updates := map[string]any{prefix + "_status": status}
	if status == PriceNoticeSent {
		updates[prefix+"_sent_at"] = now.Unix()
	}
	if status == PriceNoticeFailed && attempts+1 < priceNoticeMaxAttempts {
		updates[prefix+"_status"] = PriceNoticePending
	}
	return DB.Model(&PriceChangeNotice{}).Where("id = ?", notice.Id).Updates(updates).Error
}

func CountPriceNotices(change *PriceChange) (PriceNoticeCounts, error) {
	var counts PriceNoticeCounts
	count := func(target *int64, condition string, args ...any) error {
		return DB.Model(&PriceChangeNotice{}).Where("price_change_id = ?", change.Id).Where(condition, args...).Count(target).Error
	}
	err := errors.Join(
		count(&counts.Pending, "email_status = ?", PriceNoticePending),
		count(&counts.Sent, "email_status = ?", PriceNoticeSent),
		count(&counts.Failed, "email_status = ?", PriceNoticeFailed),
		count(&counts.NoEmail, "email_status = ?", PriceNoticeNone),
		count(&counts.Late, "email_status = ? AND email_sent_at > ?", PriceNoticeSent, change.NoticeDeadline),
		count(&counts.Dismissed, "dismissed_at > 0"),
	)
	return counts, err
}

// GetPriceNoticeDismissedAt returns when a customer closed the banner, or 0.
func GetPriceNoticeDismissedAt(changeID, userID int) (int64, error) {
	var times []int64
	err := DB.Model(&PriceChangeNotice{}).Where("price_change_id = ? AND user_id = ?", changeID, userID).
		Limit(1).Pluck("dismissed_at", &times).Error
	if err != nil || len(times) == 0 {
		return 0, err
	}
	return times[0], nil
}

// DismissPriceNotice records that a customer closed the banner. Accounts created
// after the change have no notice yet and get one without an email.
func DismissPriceNotice(changeID, userID int, now time.Time) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		notice := PriceChangeNotice{PriceChangeId: changeID, UserId: userID}
		if err := tx.Where(&notice).Attrs(PriceChangeNotice{EmailStatus: PriceNoticeNone}).FirstOrCreate(&notice).Error; err != nil {
			return err
		}
		return tx.Model(&PriceChangeNotice{}).Where("id = ?", notice.Id).Update("dismissed_at", now.Unix()).Error
	})
}
