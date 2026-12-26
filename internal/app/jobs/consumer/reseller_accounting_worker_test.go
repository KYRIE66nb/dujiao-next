package consumer

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	resellerapplication "github.com/dujiao-next/internal/modules/reseller/application"
	resellergormstore "github.com/dujiao-next/internal/modules/reseller/infrastructure/gormstore"
	settingsmessaging "github.com/dujiao-next/internal/modules/settings/schema/messaging"

	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/queue"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/hibiken/asynq"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type resellerMailRecorder struct {
	fail     bool
	messages []string
}

func (m *resellerMailRecorder) SendCustomEmail(to, subject, body string) error {
	if m.fail {
		return errors.New("test transport unavailable")
	}
	m.messages = append(m.messages, to+"\n"+subject+"\n"+body)
	return nil
}

func TestResellerOrderEmailDelivery(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(err)
	must(db.AutoMigrate(&resellerdomain.Profile{}, &resellerdomain.Domain{}, &resellerdomain.OrderShare{}, &resellerdomain.OrderSnapshot{}, &resellerdomain.LedgerEntry{}, &resellerdomain.BalanceAccount{}, &resellerdomain.WithdrawRequest{}))
	now := time.Now()
	owner := userdomain.User{Email: "seller@example.test", EmailVerifiedAt: &now, Locale: "zh-CN"}
	must(db.Create(&owner).Error)
	profile := resellerdomain.Profile{UserID: owner.ID, Status: resellerdomain.ProfileStatusActive}
	must(db.Create(&profile).Error)
	order := orderdomain.Order{OrderNo: "DJ-MAIL", ResellerID: &profile.ID, GuestEmail: "buyer@example.test", GuestPassword: "private", PaidAt: &now, Currency: "CNY"}
	must(db.Create(&order).Error)
	amount := func(value string) money.Amount { return money.FromDecimal(decimal.RequireFromString(value)) }
	snapshot := resellerdomain.OrderSnapshot{ResellerID: profile.ID, ResellerUserID: owner.ID, OrderID: order.ID, Domain: "demo.example.test", Currency: "CNY", ResellerAmount: amount("1.10"), BaseAmount: amount("1"), ProfitAmount: amount("0.10"), ProfitEligible: true}
	must(db.Create(&snapshot).Error)
	store := resellergormstore.New(db)
	svc := resellerapplication.NewAccountingLedgerService(store, 1)
	post := func(tx *gorm.DB) error { return svc.PostOrderProfitForOrder(store.BindTx(tx), &order) }
	sender := &resellerMailRecorder{}
	setting := settingsmessaging.DefaultOrderEmailTemplateSetting()
	deliver := func(enabled bool) {
		must(deliverResellerEmails(t.Context(), store, sender, func() (bool, error) { return enabled, nil },
			func() (settingsmessaging.OrderEmailTemplateSetting, error) { return setting, nil }))
	}
	rollback := errors.New("rollback")
	if err := db.Transaction(func(tx *gorm.DB) error { must(post(tx)); return rollback }); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	deliver(true)
	if len(sender.messages) != 0 {
		t.Fatal("rolled back profit sent")
	}
	must(db.Transaction(post))
	must(db.Transaction(post))
	sender.fail = true
	deliver(true)
	sender.fail = false
	setting.Templates.ResellerPaid.ZHCN.Subject = "New sale {{ order_no }} at {{domain}}"
	deliver(true)
	if len(sender.messages) != 0 {
		t.Fatal("retry ignored backoff")
	}
	must(db.Model(&resellerdomain.LedgerEntry{}).Where("email_attempts = 1").UpdateColumn("email_next_at", now).Error)
	deliver(true)
	deliver(true)
	if len(sender.messages) != 1 {
		t.Fatalf("expected one payment message, got %v", sender.messages)
	}
	for _, field := range []string{owner.Email, "New sale DJ-MAIL at demo.example.test", "1.10 CNY", "1.00 CNY", "+0.10 CNY", now.AddDate(0, 0, 1).Format("2006-01-02")} {
		if !strings.Contains(sender.messages[0], field) {
			t.Fatalf("missing %q: %s", field, sender.messages[0])
		}
	}
	refund := func(id uint, value, before string) {
		record := orderdomain.OrderRefundRecord{ID: id, OrderID: order.ID, Currency: "CNY", Amount: amount(value)}
		must(db.Transaction(func(tx *gorm.DB) error {
			return svc.HandleRefundDeduct(store.BindTx(tx), &order, &record, decimal.RequireFromString(before))
		}))
	}
	refund(1, "0.55", "0")
	refund(1, "0.55", "0")
	setting.Templates.ResellerRefund.ENUS = settingsmessaging.OrderEmailLocalizedTemplate{
		Subject: "Refund {{order_no}}", Body: "Refunded {{refund_amount}} {{currency}}; earnings -{{deduction}} {{currency}}",
	}
	must(db.Model(&owner).Update("locale", "en-US").Error)
	deliver(true)
	if len(sender.messages) != 2 || sender.messages[1] != owner.Email+"\nRefund DJ-MAIL\nRefunded 0.55 CNY; earnings -0.05 CNY" {
		t.Fatalf("wrong refund: %v", sender.messages)
	}
	for _, msg := range sender.messages {
		if strings.Contains(msg, order.GuestEmail) || strings.Contains(msg, order.GuestPassword) {
			t.Fatal("buyer details leaked")
		}
	}
	_, err = store.UpdateActiveProfileOrderEmail(owner.ID, false)
	must(err)
	refund(2, "0.11", "0.55")
	_, err = store.UpdateActiveProfileOrderEmail(owner.ID, true)
	must(err)
	deliver(true)
	refund(3, "0.44", "0.66")
	deliver(false)
	deliver(true)
	if len(sender.messages) != 2 {
		t.Fatal("opted-out or globally disabled email sent")
	}
}

func TestResellerConfirmLedgerWorkerMarksDueEntriesAvailable(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:reseller_worker?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db failed: %v", err)
	}
	if err := db.AutoMigrate(&resellerdomain.LedgerEntry{}, &resellerdomain.BalanceAccount{}, &fulfillmentdomain.Fulfillment{}); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	past := time.Now().Add(-time.Minute)
	row := resellerdomain.LedgerEntry{
		ResellerID:     1,
		Type:           resellerdomain.LedgerTypeOrderProfit,
		Amount:         money.FromDecimal(decimal.NewFromInt(10)),
		Currency:       "USD",
		IdempotencyKey: "order_profit:worker",
		Status:         resellerdomain.LedgerStatusPendingConfirm,
		AvailableAt:    &past,
	}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("seed ledger failed: %v", err)
	}
	repo := resellergormstore.New(db)
	c := New(&container.Container{
		ResellerAccountingLedger: resellerapplication.NewAccountingLedgerService(repo, 0),
	})
	if err := c.handleResellerConfirmLedger(context.Background(), queue.NewResellerConfirmLedgerTask()); err != nil {
		t.Fatalf("worker handler failed: %v", err)
	}
	var got resellerdomain.LedgerEntry
	if err := db.First(&got, row.ID).Error; err != nil {
		t.Fatalf("load ledger failed: %v", err)
	}
	if got.Status != resellerdomain.LedgerStatusAvailable {
		t.Fatalf("expected available, got %s", got.Status)
	}
}

func TestResellerConfirmLedgerTaskType(t *testing.T) {
	task := queue.NewResellerConfirmLedgerTask()
	if task == nil {
		t.Fatal("expected task")
	}
	if task.Type() != queue.TaskResellerConfirmLedger {
		t.Fatalf("unexpected task type %s", task.Type())
	}
}

func TestResellerConfirmLedgerWorkerSkipNilService(t *testing.T) {
	c := New(&container.Container{})
	if err := c.handleResellerConfirmLedger(context.Background(), asynq.NewTask(queue.TaskResellerConfirmLedger, nil)); err != nil {
		t.Fatalf("nil service should be skipped, got %v", err)
	}
}
