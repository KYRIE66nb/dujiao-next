package domain

import (
	"time"

	"github.com/dujiao-next/internal/shared/jsonmap"
)

// Domain 分销商域名绑定。
type Domain struct {
	ID                 uint       `gorm:"primarykey" json:"id"`
	ResellerID         uint       `gorm:"not null;index" json:"reseller_id"`
	Domain             string     `gorm:"type:varchar(255);not null;index" json:"domain"`
	Type               string     `gorm:"type:varchar(24);not null" json:"type"`
	VerificationToken  string     `gorm:"type:varchar(128)" json:"verification_token,omitempty"`
	VerificationStatus string     `gorm:"type:varchar(24);index;not null;default:'pending'" json:"verification_status"`
	Status             string     `gorm:"type:varchar(24);index;not null;default:'pending_review'" json:"status"`
	IsPrimary          bool       `gorm:"not null;default:false" json:"is_primary"`
	VerifiedAt         *time.Time `gorm:"index" json:"verified_at,omitempty"`
	CreatedAt          time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt          time.Time  `gorm:"index" json:"updated_at"`
	DeletedAt          *time.Time `gorm:"index" json:"-"`

	Profile *Profile `gorm:"foreignKey:ResellerID" json:"profile,omitempty"`
}

func (Domain) TableName() string { return "reseller_domains" }

// SiteConfig 分销站点白标配置。
type SiteConfig struct {
	ID               uint         `gorm:"primarykey" json:"id"`
	ResellerID       uint         `gorm:"not null;index" json:"reseller_id"`
	SiteName         string       `gorm:"type:varchar(120)" json:"site_name"`
	Logo             string       `gorm:"type:varchar(500)" json:"logo"`
	Favicon          string       `gorm:"type:varchar(500)" json:"favicon"`
	AnnouncementJSON jsonmap.JSON `gorm:"type:json" json:"announcement_json"`
	LegalJSON        jsonmap.JSON `gorm:"type:json" json:"legal_json"`
	SupportJSON      jsonmap.JSON `gorm:"type:json" json:"support_json"`
	SEOJSON          jsonmap.JSON `gorm:"type:json" json:"seo_json"`
	FooterLinksJSON  jsonmap.JSON `gorm:"type:json" json:"footer_links_json"`
	NavConfigJSON    jsonmap.JSON `gorm:"type:json" json:"nav_config_json"`
	ThemeJSON        jsonmap.JSON `gorm:"type:json" json:"theme_json"` // 内容结构见 SiteThemeState
	CreatedAt        time.Time    `gorm:"index" json:"created_at"`
	UpdatedAt        time.Time    `gorm:"index" json:"updated_at"`
	DeletedAt        *time.Time   `gorm:"index" json:"-"`

	Profile *Profile `gorm:"foreignKey:ResellerID;references:ID" json:"profile,omitempty"`
}

func (SiteConfig) TableName() string { return "reseller_site_configs" }

// SiteConfigListItem 仅用于后台列表，以分销商 ID 关联域名，不参与迁移。
type SiteConfigListItem struct {
	SiteConfig
	Domains []Domain `gorm:"foreignKey:ResellerID;references:ResellerID" json:"-"`
}

// SiteTheme 是代理站的一份页面风格：以某套内置模板为底，叠加配色、样式和页面区块。
// 空字段表示沿用内置模板；Base 为空表示跟随主站当前模板。
type SiteTheme struct {
	Base      string       `json:"base"`
	ColorMode string       `json:"color_mode"`
	Radius    string       `json:"radius"`
	Font      string       `json:"font"`
	Light     ThemePalette `json:"light"`
	Dark      ThemePalette `json:"dark"`
	CSS       string       `json:"css"`
	Blocks    ThemeBlocks  `json:"blocks"`
}

// ThemePalette 是一种明暗模式下可调整的颜色，格式为 #rrggbb。
type ThemePalette struct {
	Accent  string `json:"accent"`
	Page    string `json:"page"`
	Surface string `json:"surface"`
	Text    string `json:"text"`
}

// ThemeBlocks 是可插入固定位置的 HTML 区块，入库前已按白名单过滤。
type ThemeBlocks struct {
	HomeTop    string `json:"home_top"`
	HomeBottom string `json:"home_bottom"`
	Footer     string `json:"footer"`
}

// SiteThemeState 是 SiteConfig.ThemeJSON 的内容：编辑中的草稿、线上版本和可回退的上一版。
type SiteThemeState struct {
	Draft       *SiteTheme `json:"draft,omitempty"`
	Published   *SiteTheme `json:"published,omitempty"`
	Previous    *SiteTheme `json:"previous,omitempty"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
}
