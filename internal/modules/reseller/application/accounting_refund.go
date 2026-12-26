package application

import (
	"fmt"
	"strings"
	"time"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"

	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"

	"github.com/dujiao-next/internal/logger"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type refundAllocationItem struct {
	OrderItemID          string `json:"order_item_id"`
	RefundRatio          string `json:"refund_ratio"`
	OriginalProfitAmount string `json:"original_profit_amount"`
	DeductAmount         string `json:"deduct_amount"`
}

type refundAllocation struct {
	RefundRecordID uint                   `json:"refund_record_id"`
	OrderID        uint                   `json:"order_id"`
	RefundAmount   string                 `json:"refund_amount"`
	OrderAmount    string                 `json:"order_amount"`
	Items          []refundAllocationItem `json:"items"`
}

func decimalFromSnapshotValue(v interface{}) decimal.Decimal {
	switch val := v.(type) {
	case string:
		d, err := decimal.NewFromString(strings.TrimSpace(val))
		if err == nil {
			return d.Round(2)
		}
	case float64:
		return decimal.NewFromFloat(val).Round(2)
	case int:
		return decimal.NewFromInt(int64(val)).Round(2)
	case int64:
		return decimal.NewFromInt(val).Round(2)
	case decimal.Decimal:
		return val.Round(2)
	}
	return decimal.Zero
}

func stringFromSnapshotValue(v interface{}) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case float64:
		return decimal.NewFromFloat(val).StringFixed(0)
	case int:
		return fmt.Sprintf("%d", val)
	case int64:
		return fmt.Sprintf("%d", val)
	}
	return ""
}

// HandleRefundDeduct 在调用方已开启的事务 store 上写入退款利润扣减流水。
func (s *AccountingLedgerService) HandleRefundDeduct(
	store resellercontract.AccountingLedgerStore,
	order *orderdomain.Order,
	refundRecord *orderdomain.OrderRefundRecord,
	refundedBefore decimal.Decimal,
) error {
	if s == nil || store == nil || order == nil || refundRecord == nil || refundRecord.ID == 0 {
		return nil
	}
	if order.ResellerID == nil || *order.ResellerID == 0 {
		return nil
	}
	refundAmount := refundRecord.Amount.Decimal.Round(2)
	if refundAmount.LessThanOrEqual(decimal.Zero) {
		return nil
	}
	snapshot, err := store.GetOrderSnapshotByOrderID(order.ID)
	if err != nil {
		return err
	}
	if snapshot == nil {
		logger.Warnw("reseller_refund_missing_snapshot_skip", "order_id", order.ID, "order_no", order.OrderNo, "refund_record_id", refundRecord.ID)
		return nil
	}
	if !snapshot.ProfitEligible {
		return nil
	}
	var childRefunds map[uint]decimal.Decimal
	if snapshot.ParentResellerID != 0 {
		childRefunds, err = store.ChildRefundTotals(order.ID)
		if err != nil {
			return err
		}
	}
	return forEachPayee(snapshot, func(payee *resellerdomain.OrderSnapshot, suffix string) error {
		return s.deductPayeeRefund(store, order, refundRecord, refundedBefore, payee, suffix, childRefunds)
	})
}

// 两级合计先按累计退款比例取整，再分配到各级，避免两个半分各扣一分。
func splitReversal(up, down, sale, refunded decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
	combined := up.Add(down)
	if combined.IsZero() {
		return decimal.Zero, decimal.Zero
	}
	target := combined.Mul(refunded).DivRound(sale, 2)
	supplier := target.Mul(up).DivRound(combined, 2)
	return supplier, target.Sub(supplier)
}

// 按子单退回该行的实际价差；没有指定商品的主单退款在剩余货款中按比例分摊。
func refundTarget(snapshot *resellerdomain.OrderSnapshot, children map[uint]decimal.Decimal, total, refunded, profit decimal.Decimal, parent bool) (decimal.Decimal, error) {
	if refunded.GreaterThanOrEqual(total) {
		return profit, nil
	}
	if snapshot.ParentResellerID == 0 {
		return profit.Mul(refunded).DivRound(total, 2), nil
	}
	up := snapshot.ParentProfitAmount.Decimal
	down := total.Sub(snapshot.BaseAmount.Decimal)
	items, _ := snapshot.PricingSnapshotJSON["items"].([]interface{})
	allocated, reversedUp, reversedDown := decimal.Zero, decimal.Zero, decimal.Zero
	matched := 0
	for _, raw := range items {
		item, _ := raw.(map[string]interface{})
		amount, ok := children[uintFromOrderSnapshotValue(item["child_order_id"])]
		if !ok {
			continue
		}
		sale := decimalFromSnapshotValue(item["reseller_total_amount"])
		if !sale.IsPositive() || amount.GreaterThan(sale) {
			return decimal.Zero, resellercontract.ErrLedgerInvalidSnapshot
		}
		a, b := splitReversal(decimalFromSnapshotValue(item["parent_profit_amount"]), decimalFromSnapshotValue(item["profit_amount"]), sale, amount)
		reversedUp = reversedUp.Add(a)
		reversedDown = reversedDown.Add(b)
		allocated = allocated.Add(amount)
		matched++
	}
	if matched != len(children) || allocated.GreaterThan(refunded) || reversedUp.GreaterThan(up) || reversedDown.GreaterThan(down) {
		return decimal.Zero, resellercontract.ErrLedgerInvalidSnapshot
	}
	a, b := splitReversal(up.Sub(reversedUp), down.Sub(reversedDown), total.Sub(allocated), refunded.Sub(allocated))
	if parent {
		return reversedUp.Add(a), nil
	}
	return reversedDown.Add(b), nil
}

func (s *AccountingLedgerService) deductPayeeRefund(store resellercontract.AccountingLedgerStore, order *orderdomain.Order, refundRecord *orderdomain.OrderRefundRecord, refundedBefore decimal.Decimal, snapshot *resellerdomain.OrderSnapshot, suffix string, childRefunds map[uint]decimal.Decimal) error {
	refundAmount := refundRecord.Amount.Decimal.Round(2)
	profit := snapshot.ProfitAmount.Decimal.Round(2)
	if profit.LessThanOrEqual(decimal.Zero) {
		return nil
	}
	orderAmount := snapshot.ResellerAmount.Decimal.Round(2)
	if orderAmount.LessThanOrEqual(decimal.Zero) {
		orderAmount = order.TotalAmount.Decimal.Round(2)
	}
	if orderAmount.LessThanOrEqual(decimal.Zero) {
		return resellercontract.ErrLedgerInvalidSnapshot
	}
	refundedBefore = refundedBefore.Round(2)
	remainingBefore := orderAmount.Sub(refundedBefore).Round(2)
	if remainingBefore.LessThanOrEqual(decimal.Zero) {
		return nil
	}
	if refundAmount.GreaterThan(remainingBefore) {
		refundAmount = remainingBefore
	}
	key := fmt.Sprintf("refund_deduct:%d", refundRecord.ID) + suffix
	existing, err := store.GetLedgerEntryByIdempotencyKey(key)
	if err != nil || existing != nil {
		return err
	}
	currency := strings.TrimSpace(snapshot.Currency)
	if currency == "" {
		currency = strings.TrimSpace(refundRecord.Currency)
	}
	if currency == "" {
		currency = strings.TrimSpace(order.Currency)
	}
	if currency == "" {
		return resellercontract.ErrLedgerInvalidSnapshot
	}
	// 确认任务、提现与退款串行读取同一账户的流水状态。
	if _, err := store.GetOrCreateBalanceAccountForUpdate(snapshot.ResellerID, currency); err != nil {
		return err
	}
	deductedSoFar, err := store.SumPayeeRefunds(order.ID, snapshot.ResellerID)
	if err != nil {
		return err
	}
	remainingProfit := profit.Sub(deductedSoFar.Abs().Round(2)).Round(2)
	fullyRefunded := refundedBefore.Add(refundAmount).GreaterThanOrEqual(orderAmount)
	if remainingProfit.LessThanOrEqual(decimal.Zero) {
		// 分次退款时，按分取整可能在最后一笔之前已扣完收益。
		if fullyRefunded {
			return settleRefund(store, snapshot, order.ID, currency, true, time.Now())
		}
		return nil
	}
	ratio := refundAmount.Div(orderAmount)
	target, err := refundTarget(snapshot, childRefunds, orderAmount, refundedBefore.Add(refundAmount), profit, suffix != "")
	if err != nil {
		return err
	}
	deduct := target.Sub(deductedSoFar.Abs())
	if fullyRefunded || deduct.GreaterThan(remainingProfit) {
		deduct = remainingProfit
	}
	if deduct.LessThanOrEqual(decimal.Zero) {
		return nil
	}
	allocRatio := deduct.Div(profit)
	allocation := refundAllocation{
		RefundRecordID: refundRecord.ID,
		OrderID:        order.ID,
		RefundAmount:   refundAmount.StringFixed(2),
		OrderAmount:    orderAmount.StringFixed(2),
		Items:          make([]refundAllocationItem, 0),
	}
	if rawItems, ok := snapshot.PricingSnapshotJSON["items"].([]interface{}); ok {
		for _, raw := range rawItems {
			itemMap, ok := raw.(map[string]interface{})
			if !ok {
				continue
			}
			if len(childRefunds) > 0 && refundRecord.OrderID != order.ID && uintFromOrderSnapshotValue(itemMap["child_order_id"]) != refundRecord.OrderID {
				continue
			}
			itemProfit := decimalFromSnapshotValue(itemMap["profit_amount"])
			if suffix != "" {
				itemProfit = decimalFromSnapshotValue(itemMap["parent_profit_amount"])
			}
			itemDeduct := itemProfit.Mul(allocRatio).Round(2)
			if len(childRefunds) > 0 && refundRecord.OrderID != order.ID {
				itemDeduct = deduct
			}
			if itemDeduct.LessThanOrEqual(decimal.Zero) {
				continue
			}
			allocation.Items = append(allocation.Items, refundAllocationItem{
				OrderItemID:          stringFromSnapshotValue(itemMap["order_item_id"]),
				RefundRatio:          ratio.StringFixed(8),
				OriginalProfitAmount: itemProfit.StringFixed(2),
				DeductAmount:         itemDeduct.StringFixed(2),
			})
		}
	}
	now := time.Now()
	orderID := order.ID

	deductStatus := resellerdomain.LedgerStatusAvailable
	var deductAvailableAt *time.Time
	profitEntry, err := store.GetLedgerEntryByIdempotencyKey(fmt.Sprintf("order_profit:%d", order.ID) + suffix)
	if err != nil {
		return err
	}
	if profitEntry != nil && profitEntry.Status == resellerdomain.LedgerStatusPendingConfirm {
		deductStatus = resellerdomain.LedgerStatusPendingConfirm
		if profitEntry.AvailableAt != nil {
			deductAvailableAt = profitEntry.AvailableAt
		} else {
			at := now.AddDate(0, 0, s.confirmDays)
			deductAvailableAt = &at
		}
	}

	entry := &resellerdomain.LedgerEntry{
		ResellerID:  snapshot.ResellerID,
		OrderID:     &orderID,
		Type:        resellerdomain.LedgerTypeRefundDeduct,
		Amount:      money.FromDecimal(deduct.Neg()),
		Currency:    currency,
		Status:      deductStatus,
		AvailableAt: deductAvailableAt,
		EmailNextAt: &now,
		MetadataJSON: jsonmap.JSON{
			"refund_record_id":       refundRecord.ID,
			"refund_type":            refundRecord.Type,
			"refund_amount":          refundAmount.StringFixed(2),
			"refunded_before":        refundedBefore.Round(2).StringFixed(2),
			"refund_allocation_json": allocation,
			"snapshot_id":            snapshot.ID,
			"deduct_status":          deductStatus,
		},
		IdempotencyKey: key,
		SupplyIncome:   suffix != "",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	_, err = store.CreateLedgerEntryIfNotExists(entry)
	if err != nil {
		return err
	}
	if err := store.HoldRefundWithdrawals(order.ID, snapshot.ResellerID); err != nil {
		return err
	}
	return settleRefund(store, snapshot, order.ID, entry.Currency, fullyRefunded, now)
}

func settleRefund(store resellercontract.AccountingLedgerStore, snapshot *resellerdomain.OrderSnapshot, orderID uint, currency string, full bool, now time.Time) error {
	if full {
		if err := store.CancelOffsetOrderEntries(orderID, snapshot.ResellerID, currency); err != nil {
			return err
		}
	}
	return RefreshBalanceAccount(store, snapshot.ResellerID, currency, now)
}
