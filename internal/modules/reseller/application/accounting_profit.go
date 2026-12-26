package application

import (
	"fmt"
	"strings"
	"time"

	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"

	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"

	"github.com/dujiao-next/internal/logger"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// AccountingLedgerService 分销利润入账、退款扣减与到期确认用例。
type AccountingLedgerService struct {
	store       resellercontract.AccountingLedgerStore
	confirmDays int
}

func NewAccountingLedgerService(store resellercontract.AccountingLedgerStore, confirmDays int) *AccountingLedgerService {
	const maxConfirmDays = 3650
	if confirmDays < 0 {
		confirmDays = 0
	}
	if confirmDays > maxConfirmDays {
		confirmDays = maxConfirmDays
	}
	return &AccountingLedgerService{store: store, confirmDays: confirmDays}
}

// PostOrderProfit 在调用方已开启的事务 store 上写入订单利润流水。
func (s *AccountingLedgerService) PostOrderProfit(store resellercontract.AccountingLedgerStore, order *orderdomain.Order, payment *paymentdomain.Payment) error {
	if s == nil || store == nil || order == nil || order.ID == 0 {
		return nil
	}
	if order.ResellerID == nil || *order.ResellerID == 0 {
		return nil
	}
	snapshot, err := store.GetOrderSnapshotByOrderID(order.ID)
	if err != nil {
		return err
	}
	if snapshot == nil {
		logger.Warnw("reseller_accounting_missing_snapshot_skip", "order_id", order.ID, "order_no", order.OrderNo)
		return nil
	}
	if !snapshot.ProfitEligible {
		return nil
	}
	now := time.Now()
	return forEachPayee(snapshot, func(payee *resellerdomain.OrderSnapshot, suffix string) error {
		return s.postPayeeProfit(store, order, payment, payee, suffix, now)
	})
}

// 直属店沿用旧幂等键；上级独立记账，历史归属只取下单快照。
func forEachPayee(snapshot *resellerdomain.OrderSnapshot, post func(*resellerdomain.OrderSnapshot, string) error) error {
	if snapshot.ShareCount != len(snapshot.Shares) {
		return resellercontract.ErrLedgerInvalidSnapshot
	}
	if snapshot.ParentResellerID != 0 {
		if snapshot.ParentResellerID == snapshot.ResellerID || snapshot.ParentUserID == 0 || snapshot.ParentProfitAmount.Decimal.IsNegative() ||
			!snapshot.ParentBaseAmount.Decimal.Add(snapshot.ParentProfitAmount.Decimal).Equal(snapshot.BaseAmount.Decimal) ||
			!snapshot.BaseAmount.Decimal.Add(snapshot.ProfitAmount.Decimal).Equal(snapshot.ResellerAmount.Decimal) || snapshot.ProfitAmount.Decimal.IsNegative() {
			return resellercontract.ErrLedgerInvalidSnapshot
		}
		if len(snapshot.Shares) > 0 {
			seen := map[uint]bool{snapshot.ResellerID: true}
			expected, downline := snapshot.BaseAmount.Decimal, snapshot.ResellerID
			items, _ := snapshot.PricingSnapshotJSON["items"].([]interface{})
			for i, share := range snapshot.Shares {
				if share.OrderID != snapshot.OrderID || share.Position != i || share.ResellerID == 0 || share.UserID == 0 || seen[share.ResellerID] || share.DownlineID != downline ||
					!share.SupplyAmount.Decimal.Equal(expected) || !share.CostAmount.IsPositive() || share.ProfitAmount.Decimal.IsNegative() ||
					!share.CostAmount.Decimal.Add(share.ProfitAmount.Decimal).Equal(expected) || len(items) == 0 || len(share.ItemProfits) != len(items) {
					return resellercontract.ErrLedgerInvalidSnapshot
				}
				if i == 0 && (share.ResellerID != snapshot.ParentResellerID || share.UserID != snapshot.ParentUserID || !share.CostAmount.Decimal.Equal(snapshot.ParentBaseAmount.Decimal)) {
					return resellercontract.ErrLedgerInvalidSnapshot
				}
				sum := decimal.Zero
				for _, raw := range share.ItemProfits {
					n, err := decimal.NewFromString(raw)
					if err != nil || n.IsNegative() || !n.Equal(n.Round(2)) {
						return resellercontract.ErrLedgerInvalidSnapshot
					}
					sum = sum.Add(n)
				}
				if !sum.Equal(share.ProfitAmount.Decimal) {
					return resellercontract.ErrLedgerInvalidSnapshot
				}
				seen[share.ResellerID] = true
				expected, downline = share.CostAmount.Decimal, share.ResellerID
			}
			for i := len(snapshot.Shares) - 1; i >= 0; i-- {
				share := snapshot.Shares[i]
				parent := *snapshot
				parent.ResellerID, parent.ResellerUserID, parent.ProfitAmount = share.ResellerID, share.UserID, share.ProfitAmount
				if err := post(&parent, fmt.Sprintf(":supplier:%d", share.ResellerID)); err != nil {
					return err
				}
			}
			return post(snapshot, "")
		}
		parent := *snapshot
		parent.ResellerID = snapshot.ParentResellerID
		parent.ResellerUserID = snapshot.ParentUserID
		parent.ProfitAmount = snapshot.ParentProfitAmount
		if err := post(&parent, fmt.Sprintf(":supplier:%d", parent.ResellerID)); err != nil {
			return err
		}
	} else if len(snapshot.Shares) > 0 {
		return resellercontract.ErrLedgerInvalidSnapshot
	}
	return post(snapshot, "")
}

func (s *AccountingLedgerService) postPayeeProfit(store resellercontract.AccountingLedgerStore, order *orderdomain.Order, payment *paymentdomain.Payment, snapshot *resellerdomain.OrderSnapshot, suffix string, now time.Time) error {
	profit := snapshot.ProfitAmount.Decimal.Round(2)
	if profit.LessThanOrEqual(decimal.Zero) {
		return nil
	}
	availableAt := now.AddDate(0, 0, s.confirmDays)
	orderID := order.ID
	metadata := jsonmap.JSON{
		"order_no":            order.OrderNo,
		"reseller_domain":     snapshot.Domain,
		"wallet_paid_amount":  order.WalletPaidAmount.String(),
		"online_paid_amount":  order.OnlinePaidAmount.String(),
		"snapshot_id":         snapshot.ID,
		"profit_block_reason": snapshot.ProfitBlockReason,
	}
	if payment != nil {
		metadata["payment_id"] = payment.ID
		metadata["payment_channel_id"] = payment.ChannelID
		metadata["payment_amount"] = payment.Amount.String()
		metadata["payment_status"] = payment.Status
	}
	entry := &resellerdomain.LedgerEntry{
		ResellerID:     snapshot.ResellerID,
		OrderID:        &orderID,
		Type:           resellerdomain.LedgerTypeOrderProfit,
		Amount:         money.FromDecimal(profit),
		Currency:       strings.TrimSpace(snapshot.Currency),
		IdempotencyKey: fmt.Sprintf("order_profit:%d", order.ID) + suffix,
		SupplyIncome:   suffix != "",
		MetadataJSON:   metadata,
		Status:         resellerdomain.LedgerStatusPendingConfirm,
		AvailableAt:    &availableAt,
		EmailNextAt:    &now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if entry.Currency == "" {
		entry.Currency = strings.TrimSpace(order.Currency)
	}
	if entry.Currency == "" {
		return resellercontract.ErrLedgerInvalidSnapshot
	}
	created, err := store.CreateLedgerEntryIfNotExists(entry)
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	return RefreshBalanceAccount(store, snapshot.ResellerID, entry.Currency, now)
}

// PostOrderProfitForOrder 在订单状态流转事务中入账分销利润。
// 订单用例不需要感知尚未迁移的支付持久化实体。
func (s *AccountingLedgerService) PostOrderProfitForOrder(store resellercontract.AccountingLedgerStore, order *orderdomain.Order) error {
	return s.PostOrderProfit(store, order, nil)
}

// ConfirmDueLedgerEntries 将到期待确认流水转为可用并刷新余额缓存。
func (s *AccountingLedgerService) ConfirmDueLedgerEntries(now time.Time) (int64, error) {
	if s == nil || s.store == nil {
		return 0, nil
	}
	scopes, err := s.store.ListDueLedgerScopes(now)
	if err != nil {
		return 0, err
	}
	var affected int64
	// 与提现、退款按相同顺序锁余额和流水，每个事务只锁一个账户。
	for _, scope := range scopes {
		var marked int64
		err := s.store.WithinLedgerTransaction(func(store resellercontract.AccountingLedgerStore) error {
			if _, err := store.GetOrCreateBalanceAccountForUpdate(scope.ResellerID, scope.Currency); err != nil {
				return err
			}
			count, err := store.MarkDueLedgerEntriesAvailable(now, scope)
			if err != nil {
				return err
			}
			marked = count
			return RefreshBalanceAccount(store, scope.ResellerID, scope.Currency, now)
		})
		if err != nil {
			return affected, err
		}
		affected += marked
	}
	return affected, nil
}
