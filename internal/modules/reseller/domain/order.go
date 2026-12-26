package domain

import (
	"time"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

// OrderSnapshot 订单分销定价快照。
type OrderSnapshot struct {
	ShareCount          int          `gorm:"not null;default:0" json:"-"`
	Shares              []OrderShare `gorm:"-" json:"-"`
	ID                  uint         `gorm:"primarykey" json:"id"`
	OrderID             uint         `gorm:"not null;uniqueIndex" json:"order_id"`
	ResellerID          uint         `gorm:"not null;index" json:"reseller_id"`
	Domain              string       `gorm:"type:varchar(255);not null;index" json:"domain"`
	Currency            string       `gorm:"type:varchar(16);not null" json:"currency"`
	ResellerUserID      uint         `gorm:"not null;index" json:"reseller_user_id"`
	ParentResellerID    uint         `gorm:"not null;default:0;index" json:"-"`
	ParentUserID        uint         `gorm:"not null;default:0" json:"-"`
	ParentBaseAmount    money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"-"`
	ParentProfitAmount  money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"-"`
	BuyerUserID         uint         `gorm:"not null;default:0;index" json:"buyer_user_id"`
	BaseAmount          money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"base_amount"`
	ResellerAmount      money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"reseller_amount"`
	ProfitAmount        money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"profit_amount"`
	ProfitEligible      bool         `gorm:"not null;default:true;index" json:"profit_eligible"`
	ProfitBlockReason   string       `gorm:"type:varchar(64);index" json:"profit_block_reason"`
	PricingSnapshotJSON jsonmap.JSON `gorm:"type:json" json:"pricing_snapshot_json"`
	RiskSnapshotJSON    jsonmap.JSON `gorm:"type:json" json:"risk_snapshot_json"`
	CreatedAt           time.Time    `gorm:"index" json:"created_at"`
	UpdatedAt           time.Time    `gorm:"index" json:"updated_at"`
	DeletedAt           *time.Time   `gorm:"index" json:"-"`

	Order orderdomain.Order `gorm:"foreignKey:OrderID" json:"-"`
}

func (OrderSnapshot) TableName() string { return "reseller_order_snapshots" }

// OrderShare 固化本单每一级的直属供货关系与价差。旧订单仍由原快照结算。
type OrderShare struct {
	ID           uint         `gorm:"primarykey"`
	OrderID      uint         `gorm:"not null;uniqueIndex:idx_share_order_owner"`
	ResellerID   uint         `gorm:"not null;uniqueIndex:idx_share_order_owner;index:idx_share_team"`
	UserID       uint         `gorm:"not null"`
	DownlineID   uint         `gorm:"not null;index:idx_share_team"`
	Position     int          `gorm:"not null"`
	CostAmount   money.Amount `gorm:"type:decimal(20,2);not null"`
	SupplyAmount money.Amount `gorm:"type:decimal(20,2);not null"`
	ProfitAmount money.Amount `gorm:"type:decimal(20,2);not null"`
	ItemProfits  []string     `gorm:"serializer:json;type:json;not null"`
}

func (OrderShare) TableName() string { return "reseller_order_shares" }
