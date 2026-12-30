package model

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// actFirstMonth is the first month that gets acts. Only test payments were made
// before it.
var actFirstMonth = time.Date(2027, time.January, 1, 0, 0, 0, 0, InvoiceLocation)

// errActSkipped rolls the transaction back, which returns the number taken.
var errActSkipped = errors.New("no act needed")

var ErrActNotFound error = common.NewMessage("Act not found")

// Act is the monthly act of services rendered to a business customer. Like an
// invoice it is an accounting document kept for ten years and never removed.
type Act struct {
	Id     int `json:"id"`
	UserId int `json:"-" gorm:"uniqueIndex:idx_act_user_period,priority:1"`
	// Period is the month of service, as 2027-01.
	Period        string `json:"period" gorm:"type:varchar(7);uniqueIndex:idx_act_user_period,priority:2"`
	Year          int    `json:"-" gorm:"uniqueIndex:idx_act_year_sequence,priority:1"`
	Sequence      int    `json:"-" gorm:"uniqueIndex:idx_act_year_sequence,priority:2"`
	Number        string `json:"number" gorm:"type:varchar(20)"`
	AmountKopecks int64  `json:"amount_kopecks" gorm:"type:bigint"`
	IssuedAt      int64  `json:"issued_at" gorm:"type:bigint"`
	CustomerName  string `json:"customer_name" gorm:"type:varchar(255)"`
	CustomerKey   string `json:"-" gorm:"type:varchar(255)"`
	CustomerTaxId string `json:"customer_tax_id" gorm:"type:varchar(32)"`
	// EmailedAt is -1 when there is nobody to notify.
	EmailedAt     int64 `json:"-" gorm:"type:bigint"`
	EmailAttempts int   `json:"-"`
	// PDF is the document exactly as issued.
	PDF []byte `json:"-"`
}

// ActCounter holds the last number used in a year.
type ActCounter struct {
	Year         int `gorm:"primaryKey;autoIncrement:false"`
	LastSequence int
}

// ActRun marks a month whose acts are all created, so that it is not counted
// again.
type ActRun struct {
	Period    string `gorm:"primaryKey;type:varchar(7)"`
	CreatedAt int64  `gorm:"type:bigint"`
}

// ActRenderer draws the document of an act for the given buyer.
type ActRenderer func(act *Act, buyer *LegalEntity, from, to time.Time) ([]byte, error)

// CreateDueActs creates the acts of every month that is due and not yet done.
func CreateDueActs(now time.Time, render ActRenderer) error {
	for month := actFirstMonth; !ActsDueAt(month).After(now); month = month.AddDate(0, 1, 0) {
		period := month.Format("2006-01")
		var done int64
		if err := DB.Model(&ActRun{}).Where("period = ?", period).Count(&done).Error; err != nil {
			return err
		}
		if done > 0 {
			continue
		}
		if err := createActs(month, now, render); err != nil {
			return fmt.Errorf("acts for %s: %w", period, err)
		}
		if err := DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&ActRun{Period: period, CreatedAt: now.Unix()}).Error; err != nil {
			return err
		}
	}
	return nil
}

// usageQuota returns what each account spent in a month, refunds subtracted.
func usageQuota(month time.Time, userIDs []int) (map[int]int64, error) {
	var sums []struct {
		UserId int
		Type   int
		Quota  int64
	}
	if err := LOG_DB.Model(&Log{}).Select("user_id, type, SUM(quota) AS quota").
		Where("created_at >= ? AND created_at < ? AND type IN ? AND user_id IN ?",
			month.Unix(), month.AddDate(0, 1, 0).Unix(), []int{LogTypeConsume, LogTypeRefund}, userIDs).
		Group("user_id, type").Scan(&sums).Error; err != nil {
		return nil, err
	}
	spent := make(map[int]int64)
	for _, sum := range sums {
		if sum.Type == LogTypeRefund {
			sum.Quota = -sum.Quota
		}
		spent[sum.UserId] += sum.Quota
	}
	return spent, nil
}

// createActs bills each paying business customer for one month. An act never
// exceeds the money received by the end of the month less the earlier acts, so
// bonus credit is not billed: paid money counts as spent first.
func createActs(month, now time.Time, render ActRenderer) error {
	end := month.AddDate(0, 1, 0)
	var paid []struct {
		UserId  int
		Kopecks int64
	}
	if err := DB.Model(&Invoice{}).Select("user_id, SUM(paid_kopecks) AS kopecks").
		Where("status = ? AND paid_at < ?", InvoiceStatusPaid, end.Unix()).
		Group("user_id").Order("user_id").Scan(&paid).Error; err != nil {
		return err
	}
	if len(paid) == 0 {
		return nil
	}
	ids := make([]int, len(paid))
	for i, row := range paid {
		ids[i] = row.UserId
	}
	spent, err := usageQuota(month, ids)
	if err != nil {
		return err
	}
	// A refund larger than its month's spending carries into the next one.
	before, err := usageQuota(month.AddDate(0, -1, 0), ids)
	if err != nil {
		return err
	}
	for _, row := range paid {
		var user User
		err := DB.Unscoped().Select("id", "username").First(&user, row.UserId).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if isSalesTestUser(user.Username) {
			continue
		}
		quota := spent[row.UserId] + min(0, before[row.UserId])
		kopecks := decimal.NewFromInt(quota).Div(decimal.NewFromFloat(common.QuotaPerUnit)).Shift(2).Round(0).IntPart()
		if kopecks <= 0 {
			continue
		}
		if err := createAct(row.UserId, month, now, kopecks, row.Kopecks, render); err != nil {
			return err
		}
	}
	return nil
}

// actBuyer returns the current company details of the account, or the copy kept
// on its last paid invoice when they were removed.
func actBuyer(tx *gorm.DB, userID int) (*LegalEntity, error) {
	var entity LegalEntity
	err := tx.Where("user_id = ?", userID).First(&entity).Error
	if err == nil || !errors.Is(err, gorm.ErrRecordNotFound) {
		return &entity, err
	}
	var invoice Invoice
	if err := tx.Select("buyer").Where("user_id = ? AND status = ?", userID, InvoiceStatusPaid).Order("paid_at desc, id desc").First(&invoice).Error; err != nil {
		return nil, err
	}
	err = common.UnmarshalJsonStr(invoice.Buyer, &entity)
	return &entity, err
}

func createAct(userID int, month, now time.Time, spentKopecks, paidKopecks int64, render ActRenderer) error {
	issued := now.In(InvoiceLocation)
	act := &Act{UserId: userID, Period: month.Format("2006-01"), Year: issued.Year(), IssuedAt: issued.Unix()}
	err := DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&ActCounter{Year: act.Year}).Error; err != nil {
			return err
		}
		// The update locks the row until commit, so acts are created one at a
		// time: numbers cannot repeat and the checks below stay true.
		if err := tx.Model(&ActCounter{}).Where("year = ?", act.Year).Update("last_sequence", gorm.Expr("last_sequence + 1")).Error; err != nil {
			return err
		}
		var counter ActCounter
		if err := lockForUpdate(tx).Where("year = ?", act.Year).First(&counter).Error; err != nil {
			return err
		}
		var earlier []Act
		if err := tx.Select("period", "amount_kopecks").Where("user_id = ?", userID).Find(&earlier).Error; err != nil {
			return err
		}
		available := paidKopecks
		for _, previous := range earlier {
			if previous.Period == act.Period {
				return errActSkipped
			}
			available -= previous.AmountKopecks
		}
		act.AmountKopecks = min(spentKopecks, available)
		if act.AmountKopecks <= 0 {
			return errActSkipped
		}
		buyer, err := actBuyer(tx, userID)
		if err != nil {
			return err
		}
		act.Sequence = counter.LastSequence
		act.Number = fmt.Sprintf("А-%d-%04d", act.Year, act.Sequence)
		act.CustomerName = shortLegalName(buyer.Name)
		act.CustomerKey = strings.ToLower(act.CustomerName)
		act.CustomerTaxId = buyer.TaxId
		if act.PDF, err = render(act, buyer, month, month.AddDate(0, 1, -1)); err != nil {
			return err
		}
		return tx.Create(act).Error
	})
	if errors.Is(err, errActSkipped) {
		return nil
	}
	return err
}

// ListActs returns the acts of an account, newest first.
func ListActs(userID int, pageInfo *common.PageInfo) ([]*Act, int64, error) {
	return listActs(func() *gorm.DB { return DB.Model(&Act{}).Where("user_id = ?", userID) }, pageInfo)
}

// ListAllActs returns the acts of every account whose company name, tax number
// or act number contains the keyword.
func ListAllActs(keyword string, pageInfo *common.PageInfo) ([]*Act, int64, error) {
	return listActs(func() *gorm.DB {
		query := DB.Model(&Act{})
		if keyword == "" {
			return query
		}
		escape := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
		name := "%" + escape.Replace(strings.ToLower(keyword)) + "%"
		number := "%" + escape.Replace(strings.ToUpper(keyword)) + "%"
		return query.Where("(customer_key LIKE ? ESCAPE '!' OR customer_tax_id LIKE ? ESCAPE '!' OR number LIKE ? ESCAPE '!')", name, name, number)
	}, pageInfo)
}

func listActs(matching func() *gorm.DB, pageInfo *common.PageInfo) ([]*Act, int64, error) {
	acts := []*Act{}
	var total int64
	if err := matching().Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := matching().Omit("pdf").Order("year desc, sequence desc").
		Limit(pageInfo.GetPageSize()).Offset(pageInfo.GetStartIdx()).Find(&acts).Error
	return acts, total, err
}

// GetActDocument returns an act with its PDF. A user ID of 0 means any account
// and is for the administrator only.
func GetActDocument(userID, id int) (*Act, error) {
	query := DB.Where("id = ?", id)
	if userID != 0 {
		query = query.Where("user_id = ?", userID)
	}
	var act Act
	err := query.First(&act).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrActNotFound
	}
	if err != nil {
		return nil, err
	}
	return &act, nil
}
