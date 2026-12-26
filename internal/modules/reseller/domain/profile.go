package domain

import (
	"time"

	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	"github.com/dujiao-next/internal/shared/money"
)

// Profile 分销商资料。
type Profile struct {
	RecruitmentConfigured bool          `gorm:"not null;default:false" json:"-"`
	ID                    uint          `gorm:"primarykey" json:"id"`
	UserID                uint          `gorm:"not null;uniqueIndex" json:"user_id"`
	ParentResellerID      uint          `gorm:"not null;default:0;index" json:"parent_reseller_id"`
	CanRecruit            bool          `gorm:"not null;default:false" json:"can_recruit"`
	InviteCode            *string       `gorm:"type:varchar(32);uniqueIndex" json:"-"`
	SupplyPaused          bool          `gorm:"not null;default:false" json:"supply_paused"`
	SupplyMarkupPercent   *money.Amount `gorm:"type:decimal(10,2)" json:"supply_markup_percent,omitempty"`
	ReviewedByParentID    uint          `gorm:"not null;default:0" json:"reviewed_by_parent_id,omitempty"`
	// 本次定价请求加载的上游链，由近到远；不可作为接口字段或持久化关联。
	Suppliers            []*Profile        `gorm:"-" json:"-"`
	HiddenSupply         map[string]bool   `gorm:"-" json:"-"`
	SupplyPrices         map[string]string `gorm:"serializer:json;type:json" json:"-"`
	Status               string            `gorm:"type:varchar(32);index;not null;default:'pending_review'" json:"status"`
	ApplyReason          string            `gorm:"type:text" json:"apply_reason,omitempty"`
	AppliedAt            *time.Time        `json:"-"`
	RejectReason         string            `gorm:"type:text" json:"reject_reason,omitempty"`
	DefaultMarkupPercent money.Amount      `gorm:"type:decimal(10,2);not null;default:0" json:"default_markup_percent"`
	MaxMarkupPercent     money.Amount      `gorm:"type:decimal(10,2);not null;default:0" json:"max_markup_percent"`
	SettlementStatus     string            `gorm:"type:varchar(32);index;not null;default:'normal'" json:"settlement_status"`
	OrderEmailDisabled   bool              `gorm:"not null;default:false" json:"-"`
	OrderEmailEnabledAt  *time.Time        `json:"-"`
	ReviewedBy           *uint             `gorm:"index" json:"reviewed_by,omitempty"`
	ReviewedAt           *time.Time        `gorm:"index" json:"reviewed_at,omitempty"`
	CreatedAt            time.Time         `gorm:"index" json:"created_at"`
	UpdatedAt            time.Time         `gorm:"index" json:"updated_at"`
	DeletedAt            *time.Time        `gorm:"index" json:"-"`

	User *userdomain.User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

func (Profile) TableName() string { return "reseller_profiles" }
