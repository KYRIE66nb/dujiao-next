package application

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	settingscontract "github.com/dujiao-next/internal/modules/settings/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"

	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"

	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"

	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// AccountingWithdrawService 分销提现申请与审核用例。
type AccountingWithdrawService struct {
	store    resellercontract.AccountingWithdrawStore
	settings settingscontract.Store
}

func NewAccountingWithdrawService(store resellercontract.AccountingWithdrawStore, settings ...settingscontract.Store) *AccountingWithdrawService {
	s := &AccountingWithdrawService{store: store}
	if len(settings) > 0 {
		s.settings = settings[0]
	}
	return s
}

func normalizeWithdrawalPolicy(p *resellercontract.WithdrawalPolicy) error {
	if p.DailyLimit < 0 || p.DailyLimit > 100 || len(p.Channels) > 30 || utf8.RuneCountInString(p.Notice) > 500 {
		return resellercontract.ErrWithdrawPolicy
	}
	p.Notice = strings.TrimSpace(p.Notice)
	channels := []string{}
	for _, ch := range p.Channels {
		ch = strings.TrimSpace(ch)
		if ch == "" || utf8.RuneCountInString(ch) > 64 || strings.ContainsAny(ch, "\r\n") {
			return resellercontract.ErrWithdrawPolicy
		}
		if !slices.Contains(channels, ch) {
			channels = append(channels, ch)
		}
	}
	p.Channels = channels
	if !defaultMarkupFormat.MatchString(p.Minimum) || !defaultMarkupFormat.MatchString(p.Fee) {
		return resellercontract.ErrWithdrawPolicy
	}
	min, _ := decimal.NewFromString(p.Minimum)
	fee, _ := decimal.NewFromString(p.Fee)
	switch p.FeeMode {
	case "manual":
		fee = decimal.Zero
	case "fixed":
		if min.IsPositive() && fee.GreaterThanOrEqual(min) {
			return resellercontract.ErrWithdrawPolicy
		}
	case "percent":
		if fee.GreaterThanOrEqual(decimal.NewFromInt(100)) {
			return resellercontract.ErrWithdrawPolicy
		}
	default:
		return resellercontract.ErrWithdrawPolicy
	}
	p.Minimum = min.StringFixed(2)
	p.Fee = fee.StringFixed(2)
	return nil
}

func (s *AccountingWithdrawService) WithdrawalPolicy() (resellercontract.WithdrawalPolicy, error) {
	p := resellercontract.WithdrawalPolicy{Channels: []string{}, Minimum: "0.00", FeeMode: "manual", Fee: "0.00"}
	if s.settings == nil {
		return p, nil
	}
	raw, found, err := s.settings.GetByKey(constants.SettingKeyResellerWithdrawal)
	if err != nil || !found {
		return p, err
	}
	data, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(data, &p) != nil {
		return p, resellercontract.ErrWithdrawPolicy
	}
	err = normalizeWithdrawalPolicy(&p)
	return p, err
}

func (s *AccountingWithdrawService) SaveWithdrawalPolicy(p resellercontract.WithdrawalPolicy) error {
	if s.settings == nil {
		return resellercontract.ErrAccountingUnavailable
	}
	if err := normalizeWithdrawalPolicy(&p); err != nil {
		return err
	}
	_, err := s.settings.Upsert(constants.SettingKeyResellerWithdrawal, jsonmap.JSON{
		"minimum": p.Minimum, "fee": p.Fee, "fee_mode": p.FeeMode, "daily_limit": p.DailyLimit, "channels": p.Channels, "notice": p.Notice,
	})
	return err
}

func (s *AccountingWithdrawService) ApplyUserWithdraw(userID uint, input resellercontract.WithdrawApplyInput) (*resellerdomain.WithdrawRequest, error) {
	if s == nil || s.store == nil || userID == 0 {
		return nil, resellercontract.ErrAccountingUnavailable
	}
	profile, err := s.store.GetProfileByUserID(userID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, resellercontract.ErrNotOpened
	}
	if err := RequireActiveProfile(profile); err != nil {
		return nil, err
	}
	return s.ApplyWithdraw(profile.ID, input)
}

func (s *AccountingWithdrawService) ApplyWithdraw(resellerID uint, input resellercontract.WithdrawApplyInput) (*resellerdomain.WithdrawRequest, error) {
	if s == nil || s.store == nil || resellerID == 0 {
		return nil, resellercontract.ErrAccountingUnavailable
	}
	amount := input.Amount.Round(2)
	currency := strings.TrimSpace(input.Currency)
	channel := strings.TrimSpace(input.Channel)
	account := strings.TrimSpace(input.Account)
	if amount.LessThanOrEqual(decimal.Zero) {
		return nil, resellercontract.ErrWithdrawAmountInvalid
	}
	if currency == "" {
		return nil, resellercontract.ErrWithdrawCurrencyUnavailable
	}
	if channel == "" || account == "" || utf8.RuneCountInString(channel) > 64 || utf8.RuneCountInString(account) > 255 || !input.Amount.Equal(amount) || len(currency) > 16 {
		return nil, resellercontract.ErrWithdrawAmountInvalid
	}
	policy, err := s.WithdrawalPolicy()
	if err != nil {
		return nil, err
	}
	minimum, _ := decimal.NewFromString(policy.Minimum)
	if amount.LessThan(minimum) {
		return nil, resellercontract.ErrWithdrawMinimum
	}
	if len(policy.Channels) > 0 && !slices.Contains(policy.Channels, channel) {
		return nil, resellercontract.ErrWithdrawChannel
	}
	fee, _ := decimal.NewFromString(policy.Fee)
	if policy.FeeMode == "percent" {
		fee = fee.Mul(amount).DivRound(decimal.NewFromInt(100), 2)
	}
	if fee.GreaterThanOrEqual(amount) {
		return nil, resellercontract.ErrWithdrawFeeTooHigh
	}
	var createdID uint
	err = s.store.WithinWithdrawTransaction(func(store resellercontract.AccountingWithdrawStore) error {
		profile, err := store.GetProfileForUpdate(resellerID)
		if err != nil {
			return err
		}
		if err := RequireActiveProfile(profile); err != nil {
			return err
		}
		if policy.DailyLimit > 0 {
			now := time.Now()
			since := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			count, err := store.CountWithdrawalsSince(resellerID, since)
			if err != nil {
				return err
			}
			if count >= int64(policy.DailyLimit) {
				return resellercontract.ErrWithdrawLimit
			}
		}
		balance, err := store.GetOrCreateBalanceAccountForUpdate(resellerID, currency)
		if err != nil {
			return err
		}
		if balance.Status == resellerdomain.BalanceStatusNegativeBalance ||
			balance.Status == resellerdomain.BalanceStatusFrozenReview ||
			balance.Status == resellerdomain.BalanceStatusDisabled {
			return resellercontract.ErrBalanceAccountFrozen
		}
		// 可提现额必须以「净可用余额」为准（含退款扣减等负数流水），
		// 防止仅凭正数流水之和超额提现，导致账户被提成负余额、造成平台资损。
		availableSums, err := store.SumLedgerAmountGroupedByStatus(resellerID, currency, []string{resellerdomain.LedgerStatusAvailable})
		if err != nil {
			return err
		}
		if amount.GreaterThan(availableSums[resellerdomain.LedgerStatusAvailable].Round(2)) {
			return resellercontract.ErrWithdrawInsufficient
		}
		ledgers, err := store.ListAvailableLedgerEntriesForUpdate(resellerID, currency)
		if err != nil {
			return err
		}
		remaining := amount
		selectedIDs := make([]uint, 0)
		now := time.Now()
		for i := range ledgers {
			if remaining.LessThanOrEqual(decimal.Zero) {
				break
			}
			row := ledgers[i]
			rowAmount := row.Amount.Decimal.Round(2)
			if rowAmount.LessThanOrEqual(decimal.Zero) {
				continue
			}
			if rowAmount.LessThanOrEqual(remaining) {
				selectedIDs = append(selectedIDs, row.ID)
				remaining = remaining.Sub(rowAmount).Round(2)
				continue
			}
			lockAmount := remaining.Round(2)
			remainAmount := rowAmount.Sub(lockAmount).Round(2)
			row.Amount = money.FromDecimal(lockAmount)
			row.UpdatedAt = now
			if err := store.UpdateLedgerEntry(&row); err != nil {
				return err
			}
			remainRow := row
			// 提现拆分不是新订单，不继承原流水的邮件任务。
			remainRow.EmailNextAt, remainRow.EmailSentAt, remainRow.EmailAttempts = nil, nil, 0
			remainRow.ID = 0
			remainRow.Amount = money.FromDecimal(remainAmount)
			remainRow.Status = resellerdomain.LedgerStatusAvailable
			remainRow.WithdrawRequestID = nil
			remainRow.IdempotencyKey = fmt.Sprintf("split:%d:%d", row.ID, now.UnixNano())
			remainRow.CreatedAt = now
			remainRow.UpdatedAt = now
			if _, err := store.CreateLedgerEntryIfNotExists(&remainRow); err != nil {
				return err
			}
			selectedIDs = append(selectedIDs, row.ID)
			remaining = decimal.Zero
			break
		}
		if remaining.GreaterThan(decimal.Zero) {
			return resellercontract.ErrWithdrawInsufficient
		}
		req := &resellerdomain.WithdrawRequest{
			FeeAmount:  money.FromDecimal(fee),
			FeeFixed:   policy.FeeMode != "manual",
			ResellerID: resellerID,
			Amount:     money.FromDecimal(amount),
			Currency:   currency,
			Channel:    channel,
			Account:    account,
			Status:     resellerdomain.WithdrawStatusPending,
			CreatedAt:  now,
			UpdatedAt:  now,
		}
		if err := store.CreateWithdrawRequest(req); err != nil {
			return err
		}
		if err := store.BatchUpdateLedgerEntries(selectedIDs, map[string]interface{}{
			"status":              resellerdomain.LedgerStatusLocked,
			"withdraw_request_id": req.ID,
		}); err != nil {
			return err
		}
		createdID = req.ID
		return RefreshBalanceAccount(store, resellerID, currency, now)
	})
	if err != nil {
		return nil, err
	}
	return s.store.GetWithdrawRequestByID(createdID)
}

func (s *AccountingWithdrawService) ReviewWithdraw(adminID uint, withdrawID uint, action string, rejectReason string, fee money.Amount) (*resellerdomain.WithdrawRequest, error) {
	if s == nil || s.store == nil || withdrawID == 0 {
		return nil, productcontract.ErrNotFound
	}
	act := strings.ToLower(strings.TrimSpace(action))
	if act != resellercontract.WithdrawActionReject && act != resellercontract.WithdrawActionPay {
		return nil, resellercontract.ErrWithdrawStatusInvalid
	}
	err := s.store.WithinWithdrawTransaction(func(store resellercontract.AccountingWithdrawStore) error {
		initial, err := store.GetWithdrawRequestByID(withdrawID)
		if err != nil {
			return err
		}
		if initial == nil {
			return productcontract.ErrNotFound
		}
		profile, err := store.GetProfileForUpdate(initial.ResellerID)
		if err != nil {
			return err
		}
		balance, err := store.GetOrCreateBalanceAccountForUpdate(initial.ResellerID, initial.Currency)
		if err != nil {
			return err
		}
		req, err := store.GetWithdrawRequestByIDForUpdate(withdrawID)
		if err != nil {
			return err
		}
		if req == nil {
			return productcontract.ErrNotFound
		}
		if req.Status != resellerdomain.WithdrawStatusPending {
			return resellercontract.ErrWithdrawStatusInvalid
		}
		now := time.Now()
		req.ProcessedBy = &adminID
		req.ProcessedAt = &now
		req.UpdatedAt = now
		if act == resellercontract.WithdrawActionReject {
			var refunded []uint
			if req.RefundHold {
				refunded, err = store.RefundedOrdersForWithdrawal(withdrawID)
				if err != nil {
					return err
				}
			}
			req.RefundHold = false
			req.Status = resellerdomain.WithdrawStatusRejected
			req.RejectReason = strings.TrimSpace(rejectReason)
			req.FeeAmount = money.FromDecimal(decimal.Zero)
			if err := store.BatchUpdateLedgerEntriesByWithdrawID(withdrawID, map[string]interface{}{
				"status":              resellerdomain.LedgerStatusAvailable,
				"withdraw_request_id": nil,
			}); err != nil {
				return err
			}
			for _, orderID := range refunded {
				if err := store.CancelOffsetOrderEntries(orderID, req.ResellerID, req.Currency); err != nil {
					return err
				}
			}
		} else {
			if req.RefundHold || RequireActiveProfile(profile) != nil || balance.Status != resellerdomain.BalanceStatusNormal || balance.AvailableAmountCache.Decimal.IsNegative() {
				return resellercontract.ErrWithdrawHold
			}
			if req.FeeFixed && !fee.Decimal.Equal(req.FeeAmount.Decimal) {
				return resellercontract.ErrWithdrawFeeInvalid
			}
			// 手续费只允许落在 [0, 提现金额) 区间：负数会把实际打款金额做大，
			// 等于或超过提现金额则等于不付款，两者都不允许。
			// 先按分归一化再比较：直接构造的三位小数（如 9.999）不能绕过边界，
			// 落库口径也与前端 toFixed(2) 的提交口径一致。
			normalizedFee := fee.Decimal.Round(2)
			if normalizedFee.IsNegative() || normalizedFee.GreaterThanOrEqual(req.Amount.Decimal.Round(2)) {
				return resellercontract.ErrWithdrawFeeInvalid
			}
			req.FeeAmount = money.FromDecimal(normalizedFee)
			req.Status = resellerdomain.WithdrawStatusPaid
			req.RejectReason = ""
			if err := store.BatchUpdateLedgerEntriesByWithdrawID(withdrawID, map[string]interface{}{
				"status": resellerdomain.LedgerStatusWithdrawn,
			}); err != nil {
				return err
			}
		}
		if err := store.UpdateWithdrawRequest(req); err != nil {
			return err
		}
		return RefreshBalanceAccount(store, req.ResellerID, req.Currency, now)
	})
	if err != nil {
		return nil, err
	}
	return s.store.GetWithdrawRequestByID(withdrawID)
}
