package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net"
	"net/url"
	"regexp"
	"strings"
	"time"

	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"

	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"

	"github.com/dujiao-next/internal/cache"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type ManagementService struct {
	store resellercontract.ManagementStore
	cfg   config.ResellerConfig
}

type ResellerApplyInput struct {
	InviteCode string
	Reason     string
}

type ResellerApproveInput struct {
	DefaultMarkupPercent decimal.Decimal
	MaxMarkupPercent     decimal.Decimal
}

type ResellerProfileUpdateInput struct {
	CanRecruit           *bool
	DefaultMarkupPercent decimal.Decimal
	MaxMarkupPercent     decimal.Decimal
	SettlementStatus     string
	Reason               string
}

type ResellerSystemDomainInput struct {
	Subdomain string
}

type ResellerApproveResult struct {
	Profile      *resellerdomain.Profile
	SystemDomain *resellerdomain.Domain
}

func NewManagementService(store resellercontract.ManagementStore, cfg config.ResellerConfig) *ManagementService {
	return &ManagementService{store: store, cfg: cfg}
}

func (s *ManagementService) GetUserManagementSnapshot(userID uint) (*resellerdomain.Profile, []resellerdomain.Domain, bool, error) {
	if s == nil || s.store == nil || userID == 0 {
		return nil, []resellerdomain.Domain{}, false, nil
	}
	profile, err := s.store.GetProfileByUserID(userID)
	if err != nil {
		return nil, nil, false, err
	}
	if profile == nil {
		return nil, []resellerdomain.Domain{}, s.cfg.Enabled && s.cfg.SelfApplyEnabled, nil
	}
	domains, err := s.store.ListDomainsByResellerID(profile.ID)
	if err != nil {
		return nil, nil, false, err
	}
	canApply := profile.Status == resellerdomain.ProfileStatusRejected && s.cfg.Enabled && s.cfg.SelfApplyEnabled
	return profile, domains, canApply, nil
}

// Matches the precision of the decimal(10,2) profile column.
var defaultMarkupFormat = regexp.MustCompile(`^[0-9]{1,8}(\.[0-9]{1,2})?$`)

func (s *ManagementService) UpdateUserOrderEmail(userID uint, enabled bool) error {
	if s == nil || s.store == nil || !s.cfg.Enabled || userID == 0 {
		return resellercontract.ErrNotOpened
	}
	updated, err := s.store.UpdateActiveProfileOrderEmail(userID, enabled)
	if err != nil {
		return err
	}
	if !updated {
		return resellercontract.ErrProfileInactive
	}
	return nil
}

func (s *ManagementService) UpdateUserDefaultMarkup(userID uint, value string) (*resellerdomain.Profile, error) {
	if s == nil || s.store == nil || !s.cfg.Enabled || userID == 0 {
		return nil, resellercontract.ErrNotOpened
	}
	value = strings.TrimSpace(value)
	if !defaultMarkupFormat.MatchString(value) {
		return nil, resellercontract.ErrDefaultMarkupInvalid
	}
	percent, err := decimal.NewFromString(value)
	if err != nil {
		return nil, resellercontract.ErrDefaultMarkupInvalid
	}

	var profile *resellerdomain.Profile
	err = s.store.WithinManagementTransaction(func(store resellercontract.ManagementStore) error {
		updated, err := store.UpdateActiveProfileDefaultMarkup(userID, money.FromDecimal(percent))
		if err != nil {
			return err
		}
		profile, err = store.GetProfileByUserID(userID)
		if err != nil {
			return err
		}
		if profile == nil {
			return resellercontract.ErrNotOpened
		}
		if profile.Status != resellerdomain.ProfileStatusActive {
			return resellercontract.ErrProfileInactive
		}
		if !updated {
			return resellercontract.ErrMarkupExceeded
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return profile, nil
}

// StoreEnrollment 只投影当前登录人在当前分销站的申请进度。
type StoreEnrollment struct {
	Visible      bool   `json:"visible"`
	CanApply     bool   `json:"can_apply"`
	Status       string `json:"status,omitempty"`
	RejectReason string `json:"reject_reason,omitempty"`
	ConsoleURL   string `json:"console_url,omitempty"`
}

// 以解析后的租户为准，重新校验域名归属，避免缓存中的旧授权用于申请。
func storeParent(repo resellercontract.ManagementStore, site resellercontract.TenantContext, uid uint, lock bool) (*resellerdomain.Profile, error) {
	if !site.IsReseller() || *site.ResellerID == 0 || site.Host == "" || uid == 0 || uid == site.ResellerUserID {
		return nil, nil
	}
	d, err := repo.FindDomainByHost(site.Host)
	if err != nil || d == nil {
		return nil, err
	}
	if lock {
		d, err = repo.GetDomainByIDForUpdate(d.ID)
		if err != nil || d == nil {
			return nil, err
		}
	}
	if d.Domain != site.Host || d.ResellerID != *site.ResellerID || d.Status != resellerdomain.DomainStatusActive || d.VerificationStatus != resellerdomain.DomainVerificationVerified {
		return nil, nil
	}
	p := d.Profile
	if lock {
		p, err = repo.GetProfileForUpdate(d.ResellerID)
		if err != nil {
			return nil, err
		}
	}
	if p == nil || p.ID != d.ResellerID || p.UserID != site.ResellerUserID || p.UserID == uid || p.Status != resellerdomain.ProfileStatusActive {
		return nil, nil
	}
	return p, nil
}

func (s *ManagementService) GetStoreEnrollment(ctx context.Context, uid uint) (StoreEnrollment, error) {
	var result StoreEnrollment
	if !s.cfg.Enabled {
		return result, nil
	}
	parent, err := storeParent(s.store, resellercontract.TenantOrMain(ctx), uid, false)
	if err != nil || parent == nil {
		return result, err
	}
	profile, err := s.store.GetProfileByUserID(uid)
	if err != nil {
		return result, err
	}
	open := s.cfg.SelfApplyEnabled && canInvite(parent)
	if open {
		_, chainErr := resellercontract.SupplierChain(parent, s.store.GetProfileByID)
		open = chainErr == nil
	}
	if profile == nil {
		return StoreEnrollment{Visible: open, CanApply: open}, nil
	}
	if profile.ParentResellerID != parent.ID {
		// 同一账号只能有一份分销资料，不展示其他站的申请或审核内容。
		return result, nil
	}
	result.Visible = true
	result.Status = profile.Status
	if profile.Status == resellerdomain.ProfileStatusRejected {
		result.CanApply = open
		result.RejectReason = profile.RejectReason
	}
	if profile.Status == resellerdomain.ProfileStatusActive {
		if resellercontract.RequestAccountSiteID(ctx) != 0 {
			result.ConsoleURL = "/reseller"
			return result, nil
		}
		for _, raw := range s.cfg.MainHosts {
			host := resellercontract.NormalizeHost(raw)
			if host != "localhost" && net.ParseIP(host) == nil && strings.Contains(host, ".") && !strings.ContainsAny(host, "/\\?#@:% ") {
				result.ConsoleURL = (&url.URL{Scheme: "https", Host: host, Path: "/reseller"}).String()
				break
			}
		}
	}
	return result, nil
}

func (s *ManagementService) ApplyStoreEnrollment(ctx context.Context, uid uint, reason string) error {
	site := resellercontract.TenantOrMain(ctx)
	if !site.IsReseller() || *site.ResellerID == 0 || site.ResellerUserID == uid {
		return resellercontract.ErrTeamInvalid
	}
	_, err := s.applyUserReseller(uid, ResellerApplyInput{Reason: reason}, &site)
	return err
}

func (s *ManagementService) ApplyUserReseller(userID uint, input ResellerApplyInput) (*resellerdomain.Profile, error) {
	return s.applyUserReseller(userID, input, nil)
}

func (s *ManagementService) applyUserReseller(userID uint, input ResellerApplyInput, site *resellercontract.TenantContext) (*resellerdomain.Profile, error) {
	if s == nil || s.store == nil || userID == 0 {
		return nil, productcontract.ErrNotFound
	}
	if !s.cfg.Enabled || !s.cfg.SelfApplyEnabled {
		return nil, resellercontract.ErrApplyDisabled
	}
	code := strings.ToUpper(strings.TrimSpace(input.InviteCode))
	var id uint
	err := s.store.WithinManagementTransaction(func(tx resellercontract.ManagementStore) error {
		p, err := tx.GetProfileByUserID(userID)
		if err != nil {
			return err
		}
		if p != nil {
			p, err = tx.GetProfileForUpdate(p.ID)
			if err != nil {
				return err
			}
			if p == nil || p.Status == resellerdomain.ProfileStatusDisabled {
				return resellercontract.ErrProfileInactive
			}
			if site != nil && (p.ParentResellerID != *site.ResellerID || (p.Status != resellerdomain.ProfileStatusRejected && p.Status != resellerdomain.ProfileStatusPendingReview)) {
				return resellercontract.ErrTeamInvalid
			}
			if site == nil && p.Status != resellerdomain.ProfileStatusRejected {
				id = p.ID
				return nil
			}
		} else {
			p = &resellerdomain.Profile{UserID: userID, SettlementStatus: resellerdomain.SettlementStatusNormal}
		}
		if site != nil {
			parent, err := storeParent(tx, *site, userID, true)
			if err != nil {
				return err
			}
			if !canInvite(parent) {
				return resellercontract.ErrTeamInvalid
			}
			if _, err := resellercontract.SupplierChain(parent, tx.GetProfileForUpdate); err != nil {
				return err
			}
			if p.Status == resellerdomain.ProfileStatusPendingReview {
				id = p.ID
				return nil
			}
			p.ParentResellerID = parent.ID
		} else if code != "" {
			parent, err := tx.GetProfileByInviteCode(code)
			if err != nil {
				return err
			}
			if parent != nil {
				parent, err = tx.GetProfileForUpdate(parent.ID)
				if err != nil {
					return err
				}
			}
			if !canInvite(parent) || parent.InviteCode == nil || *parent.InviteCode != code || parent.UserID == userID || parent.ID == p.ID {
				return resellercontract.ErrTeamInvalid
			}
			if _, err := resellercontract.SupplierChain(parent, tx.GetProfileForUpdate); err != nil {
				return err
			}
			p.ParentResellerID = parent.ID
		} else {
			p.ParentResellerID = 0
		}
		now := time.Now()
		p.AppliedAt = &now
		p.ApplyReason = strings.TrimSpace(input.Reason)
		p.Status = resellerdomain.ProfileStatusPendingReview
		p.RejectReason = ""
		p.ReviewedAt = nil
		p.ReviewedBy = nil
		p.ReviewedByParentID = 0
		if p.ID == 0 {
			err = tx.CreateProfile(p)
		} else {
			err = tx.UpdateProfile(p)
		}
		id = p.ID
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.store.GetProfileByID(id)
}

func canInvite(p *resellerdomain.Profile) bool {
	return p != nil && p.CanRecruit && p.Status == resellerdomain.ProfileStatusActive
}

type TeamMember struct {
	Application string            `json:"application,omitempty"`
	Markup      *money.Amount     `json:"markup_percent"`
	CanRestore  bool              `json:"can_restore"`
	CanRecruit  bool              `json:"can_recruit"`
	AppliedAt   time.Time         `json:"applied_at"`
	ID          uint              `json:"id"`
	Status      string            `json:"status"`
	Paused      bool              `json:"paused"`
	Prices      map[string]string `json:"prices"`
	Domain      string            `json:"domain"`
}

func (s *ManagementService) Team(uid uint, page int) ([]TeamMember, int64, error) {
	parent, err := s.store.GetProfileByUserID(uid)
	if err != nil {
		return nil, 0, err
	}
	if !canInvite(parent) {
		return nil, 0, resellercontract.ErrTeamInvalid
	}
	rows, total, err := s.store.ListProfiles(resellercontract.ProfileListFilter{ParentResellerID: parent.ID, Page: page, PageSize: 20})
	if err != nil {
		return nil, 0, err
	}
	result := make([]TeamMember, 0, len(rows))
	for _, p := range rows {
		member := TeamMember{ID: p.ID, Status: p.Status, Paused: p.SupplyPaused, Prices: p.SupplyPrices, Markup: p.SupplyMarkupPercent, CanRestore: p.Status == resellerdomain.ProfileStatusDisabled && p.ReviewedByParentID == parent.ID, CanRecruit: p.CanRecruit, AppliedAt: p.CreatedAt}
		if p.AppliedAt != nil {
			member.AppliedAt = *p.AppliedAt
		}
		if p.Status == resellerdomain.ProfileStatusPendingReview {
			member.Application = p.ApplyReason
		}
		domains, err := s.store.ListDomainsByResellerID(p.ID)
		if err != nil {
			return nil, 0, err
		}
		for _, d := range domains {
			if d.Status == resellerdomain.DomainStatusActive && d.VerificationStatus == resellerdomain.DomainVerificationVerified {
				member.Domain = d.Domain
				break
			}
		}
		result = append(result, member)
	}
	return result, total, nil
}

func (s *ManagementService) SupplyOrders(uid, childID uint, page int) ([]resellercontract.SupplyOrder, int64, error) {
	parent, err := s.store.GetProfileByUserID(uid)
	if err != nil {
		return nil, 0, err
	}
	if parent == nil || parent.Status != resellerdomain.ProfileStatusActive || childID == 0 {
		return nil, 0, resellercontract.ErrTeamInvalid
	}
	return s.store.ListSupplyOrders(parent.ID, childID, page)
}

type SupplyChange struct {
	MarkupPercent *string `json:"markup_percent"`
	Paused        *bool   `json:"paused"`
	ProductID     uint    `json:"product_id"`
	SKUID         uint    `json:"sku_id"`
	Price         *string `json:"price"`
}

func (s *ManagementService) SetChildSupply(uid, childID uint, in SupplyChange) error {
	return s.store.WithinManagementTransaction(func(tx resellercontract.ManagementStore) error {
		child, err := tx.GetProfileForUpdate(childID)
		if err != nil {
			return err
		}
		if child == nil || child.ParentResellerID == 0 || child.Status != resellerdomain.ProfileStatusActive {
			return resellercontract.ErrTeamInvalid
		}
		parent, err := tx.GetProfileForUpdate(child.ParentResellerID)
		if err != nil {
			return err
		}
		if !canInvite(parent) || parent.UserID != uid || uid == 0 {
			return resellercontract.ErrTeamInvalid
		}
		if in.MarkupPercent != nil {
			if in.Paused != nil || in.Price != nil || in.ProductID != 0 || in.SKUID != 0 {
				return resellercontract.ErrTeamInvalid
			}
			raw := strings.TrimSpace(*in.MarkupPercent)
			child.SupplyMarkupPercent = nil
			if raw != "" {
				if !defaultMarkupFormat.MatchString(raw) {
					return resellercontract.ErrDefaultMarkupInvalid
				}
				n, err := decimal.NewFromString(raw)
				if err != nil || n.IsNegative() || n.GreaterThan(decimal.NewFromInt(10000)) {
					return resellercontract.ErrDefaultMarkupInvalid
				}
				value := money.FromDecimal(n)
				child.SupplyMarkupPercent = &value
			}
		} else if in.Paused != nil && in.Price == nil {
			child.SupplyPaused = *in.Paused
		} else if in.Price != nil && in.ProductID != 0 && in.Paused == nil {
			key := resellercontract.SupplyKey(in.ProductID, in.SKUID)
			raw := strings.TrimSpace(*in.Price)
			if raw == "" {
				delete(child.SupplyPrices, key)
			} else {
				if !defaultMarkupFormat.MatchString(raw) {
					return resellercontract.ErrPriceBelowBase
				}
				value, err := decimal.NewFromString(raw)
				if err != nil || !value.IsPositive() {
					return resellercontract.ErrPriceBelowBase
				}
				row, err := tx.GetProductWithSettings(parent.ID, in.ProductID)
				if err != nil {
					return err
				}
				if row == nil || !row.Product.IsActive {
					return productcontract.ErrNotFound
				}
				sku := findProductSKU(row.Product.SKUs, in.SKUID)
				if in.SKUID != 0 && (sku == nil || !sku.IsActive) {
					return productcontract.ErrProductSKUInvalid
				}
				if err := resellercontract.LoadSupply(tx, parent, []uint{in.ProductID}, nil); err != nil {
					return err
				}
				terms, _ := resellercontract.SupplyTerms(parent, &row.Product, sku)
				if !terms.Supply.IsPositive() || value.LessThan(terms.Supply) || value.LessThan(terms.Cost) {
					return resellercontract.ErrPriceBelowBase
				}
				if child.SupplyPrices == nil {
					child.SupplyPrices = map[string]string{}
				}
				child.SupplyPrices[key] = value.StringFixed(2)
			}
		} else {
			return resellercontract.ErrTeamInvalid
		}
		return tx.SaveChildSupply(child)
	})
}

func setRecruitment(p *resellerdomain.Profile, enabled bool) error {
	if enabled && p.Status != resellerdomain.ProfileStatusActive {
		return resellercontract.ErrTeamInvalid
	}
	if enabled && p.InviteCode == nil {
		var token [12]byte
		if _, err := rand.Read(token[:]); err != nil {
			return err
		}
		code := strings.ToUpper(hex.EncodeToString(token[:]))
		p.InviteCode = &code
	}
	if !enabled {
		p.InviteCode = nil
	}
	p.CanRecruit = enabled
	p.RecruitmentConfigured = true
	return nil
}

// ReviewChild 只允许直属上级处理自己收到的申请。平台停用只能由平台解除。
func (s *ManagementService) ReviewChild(ctx context.Context, uid, childID uint, action, reason string) error {
	if uid == 0 || childID == 0 || !s.cfg.Enabled {
		return resellercontract.ErrTeamInvalid
	}
	var domains []resellerdomain.Domain
	err := s.store.WithinManagementTransaction(func(tx resellercontract.ManagementStore) error {
		child, err := tx.GetProfileForUpdate(childID)
		if err != nil {
			return err
		}
		if child == nil || child.ParentResellerID == 0 || child.UserID == uid {
			return resellercontract.ErrTeamInvalid
		}
		parent, err := tx.GetProfileForUpdate(child.ParentResellerID)
		if err != nil {
			return err
		}
		if !canInvite(parent) || parent.UserID != uid {
			return resellercontract.ErrTeamInvalid
		}
		if _, err := resellercontract.SupplierChain(parent, tx.GetProfileForUpdate); err != nil {
			return err
		}
		reason = strings.TrimSpace(reason)
		switch action {
		case "approve":
			if child.Status != resellerdomain.ProfileStatusPendingReview {
				return resellercontract.ErrProfileStatusInvalid
			}
			child.Status = resellerdomain.ProfileStatusActive
			child.RejectReason = ""
			if err := setRecruitment(child, true); err != nil {
				return err
			}
		case "reject":
			if child.Status != resellerdomain.ProfileStatusPendingReview || reason == "" {
				return resellercontract.ErrProfileStatusInvalid
			}
			child.Status = resellerdomain.ProfileStatusRejected
			child.RejectReason = reason
		case "disable":
			if child.Status != resellerdomain.ProfileStatusActive || reason == "" {
				return resellercontract.ErrProfileStatusInvalid
			}
			child.Status = resellerdomain.ProfileStatusDisabled
			child.RejectReason = reason
		case "restore":
			if child.Status != resellerdomain.ProfileStatusDisabled || child.ReviewedByParentID != parent.ID {
				return resellercontract.ErrTeamInvalid
			}
			child.Status = resellerdomain.ProfileStatusActive
			child.RejectReason = ""
		default:
			return resellercontract.ErrProfileStatusInvalid
		}
		now := time.Now()
		child.ReviewedAt, child.ReviewedBy, child.ReviewedByParentID = &now, nil, parent.ID
		domains, err = tx.ListDomainsByResellerID(child.ID)
		if err != nil {
			return err
		}
		return tx.UpdateProfile(child)
	})
	if err == nil {
		for _, d := range domains {
			_ = cache.DelResellerDomain(ctx, d.Domain)
		}
	}
	return err
}

func (s *ManagementService) ApproveProfile(ctx context.Context, adminID, profileID uint, input ResellerApproveInput) (*ResellerApproveResult, error) {
	if s == nil || s.store == nil || adminID == 0 || profileID == 0 {
		return nil, productcontract.ErrNotFound
	}
	if err := validateResellerProfileMarkup(input.DefaultMarkupPercent, input.MaxMarkupPercent); err != nil {
		return nil, err
	}
	var result *ResellerApproveResult
	err := s.store.WithinManagementTransaction(func(repoTx resellercontract.ManagementStore) error {
		profile, err := repoTx.GetProfileForUpdate(profileID)
		if err != nil {
			return err
		}
		if profile == nil {
			return productcontract.ErrNotFound
		}
		if profile.Status != resellerdomain.ProfileStatusPendingReview && profile.Status != resellerdomain.ProfileStatusRejected {
			return resellercontract.ErrProfileStatusInvalid
		}
		now := time.Now()
		if profile.ParentResellerID != 0 {
			parent, err := repoTx.GetProfileForUpdate(profile.ParentResellerID)
			if err != nil {
				return err
			}
			if !canInvite(parent) || parent.UserID == profile.UserID {
				return resellercontract.ErrTeamInvalid
			}
		}
		profile.Status = resellerdomain.ProfileStatusActive
		profile.ReviewedByParentID = 0
		if profile.ParentResellerID != 0 {
			if err := setRecruitment(profile, true); err != nil {
				return err
			}
		}
		profile.RejectReason = ""
		profile.DefaultMarkupPercent = money.FromDecimal(input.DefaultMarkupPercent)
		profile.MaxMarkupPercent = money.FromDecimal(input.MaxMarkupPercent)
		profile.SettlementStatus = resellerdomain.SettlementStatusNormal
		profile.ReviewedBy = &adminID
		profile.ReviewedAt = &now
		if err := repoTx.UpdateProfile(profile); err != nil {
			return err
		}
		result = &ResellerApproveResult{Profile: profile}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if result != nil && result.SystemDomain != nil {
		_ = cache.DelResellerDomain(ctx, result.SystemDomain.Domain)
	}
	return result, nil
}

func (s *ManagementService) AssignSystemSubdomain(ctx context.Context, adminID, profileID uint, input ResellerSystemDomainInput) (*resellerdomain.Domain, error) {
	if s == nil || s.store == nil || adminID == 0 || profileID == 0 {
		return nil, productcontract.ErrNotFound
	}
	base := resellercontract.NormalizeHost(s.cfg.SubdomainBase)
	if base == "" {
		return nil, resellercontract.ErrSubdomainBaseMissing
	}
	nextDomain, err := normalizeAndValidateSystemSubdomain(input.Subdomain, base, s.cfg)
	if err != nil {
		return nil, err
	}
	cacheDomains := make([]string, 0, 3)
	var updatedID uint
	err = s.store.WithinManagementTransaction(func(repoTx resellercontract.ManagementStore) error {
		profile, err := repoTx.GetProfileForUpdate(profileID)
		if err != nil {
			return err
		}
		if profile == nil {
			return productcontract.ErrNotFound
		}
		existingHost, err := repoTx.FindDomainByHost(nextDomain)
		if err != nil {
			return err
		}
		domains, err := repoTx.ListDomainsByResellerID(profile.ID)
		if err != nil {
			return err
		}
		var systemDomain *resellerdomain.Domain
		hasPrimary := false
		for i := range domains {
			domain := domains[i]
			if domain.IsPrimary {
				hasPrimary = true
			}
			if domain.Type == resellerdomain.DomainTypeSubdomain && systemDomain == nil {
				copyDomain := domain
				systemDomain = &copyDomain
			}
		}
		if existingHost != nil && existingHost.ResellerID != profile.ID {
			return resellercontract.ErrDomainConflict
		}
		if existingHost != nil && systemDomain != nil && existingHost.ID != systemDomain.ID {
			return resellercontract.ErrDomainConflict
		}
		now := time.Now()
		shouldBePrimary := !hasPrimary || (systemDomain != nil && systemDomain.IsPrimary)
		if systemDomain == nil {
			row, err := repoTx.UpsertDomain(resellerdomain.Domain{
				ResellerID:         profile.ID,
				Domain:             nextDomain,
				Type:               resellerdomain.DomainTypeSubdomain,
				VerificationStatus: resellerdomain.DomainVerificationVerified,
				Status:             resellerdomain.DomainStatusActive,
				IsPrimary:          shouldBePrimary,
				VerifiedAt:         &now,
			})
			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "already exists") ||
					strings.Contains(strings.ToLower(err.Error()), "unique") ||
					strings.Contains(strings.ToLower(err.Error()), "duplicate") {
					return resellercontract.ErrDomainConflict
				}
				return err
			}
			updatedID = row.ID
			cacheDomains = append(cacheDomains, row.Domain)
			return nil
		}
		if systemDomain.Domain != "" {
			cacheDomains = append(cacheDomains, systemDomain.Domain)
		}
		systemDomain.Domain = nextDomain
		systemDomain.Type = resellerdomain.DomainTypeSubdomain
		systemDomain.VerificationToken = ""
		systemDomain.VerificationStatus = resellerdomain.DomainVerificationVerified
		systemDomain.Status = resellerdomain.DomainStatusActive
		systemDomain.IsPrimary = shouldBePrimary
		systemDomain.VerifiedAt = &now
		if err := repoTx.UpdateDomain(systemDomain); err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "already exists") ||
				strings.Contains(strings.ToLower(err.Error()), "unique") ||
				strings.Contains(strings.ToLower(err.Error()), "duplicate") {
				return resellercontract.ErrDomainConflict
			}
			return err
		}
		updatedID = systemDomain.ID
		cacheDomains = append(cacheDomains, systemDomain.Domain)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, domain := range cacheDomains {
		if domain != "" {
			_ = cache.DelResellerDomain(ctx, domain)
		}
	}
	return s.store.GetDomainByID(updatedID)
}

func (s *ManagementService) RejectProfile(adminID, profileID uint, reason string) (*resellerdomain.Profile, error) {
	return s.updateProfileReviewStatus(adminID, profileID, resellerdomain.ProfileStatusRejected, strings.TrimSpace(reason))
}

func (s *ManagementService) DisableProfile(adminID, profileID uint, reason string) (*resellerdomain.Profile, error) {
	return s.updateProfileReviewStatus(adminID, profileID, resellerdomain.ProfileStatusDisabled, strings.TrimSpace(reason))
}

func (s *ManagementService) RestoreProfile(adminID, profileID uint) (*resellerdomain.Profile, error) {
	return s.updateProfileReviewStatus(adminID, profileID, resellerdomain.ProfileStatusActive, "")
}

func (s *ManagementService) UpdateProfileOperationalConfig(adminID, profileID uint, input ResellerProfileUpdateInput) (*resellerdomain.Profile, error) {
	if s == nil || s.store == nil || adminID == 0 || profileID == 0 {
		return nil, productcontract.ErrNotFound
	}
	if err := validateResellerProfileMarkup(input.DefaultMarkupPercent, input.MaxMarkupPercent); err != nil {
		return nil, err
	}
	settlementStatus := strings.TrimSpace(input.SettlementStatus)
	if settlementStatus != "" && settlementStatus != resellerdomain.SettlementStatusNormal && settlementStatus != resellerdomain.SettlementStatusFrozen {
		return nil, resellercontract.ErrProfileStatusInvalid
	}
	var updated *resellerdomain.Profile
	err := s.store.WithinManagementTransaction(func(repoTx resellercontract.ManagementStore) error {
		profile, err := repoTx.GetProfileForUpdate(profileID)
		if err != nil {
			return err
		}
		if profile == nil {
			return productcontract.ErrNotFound
		}
		profile.DefaultMarkupPercent = money.FromDecimal(input.DefaultMarkupPercent)
		profile.MaxMarkupPercent = money.FromDecimal(input.MaxMarkupPercent)
		if input.CanRecruit != nil {
			if err := setRecruitment(profile, *input.CanRecruit); err != nil {
				return err
			}
		}
		if settlementStatus != "" {
			profile.SettlementStatus = settlementStatus
		}
		// 运营配置变更有单独的后台审计记录，不改写最近一次状态审核人和时间。
		if err := repoTx.UpdateProfile(profile); err != nil {
			return err
		}
		updated = profile
		return nil
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, productcontract.ErrNotFound
	}
	return s.store.GetProfileByID(profileID)
}

func (s *ManagementService) SubmitUserCustomDomain(userID uint, rawDomain string) (*resellerdomain.Domain, error) {
	if s == nil || s.store == nil || userID == 0 {
		return nil, productcontract.ErrNotFound
	}
	profile, err := s.store.GetProfileByUserID(userID)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, resellercontract.ErrNotOpened
	}
	if profile.Status != resellerdomain.ProfileStatusActive {
		return nil, resellercontract.ErrProfileInactive
	}
	domain, err := normalizeAndValidateCustomDomain(rawDomain, s.cfg)
	if err != nil {
		return nil, err
	}
	// 暂不启用 DNS 自动校验，自定义域名走后台人工审核。
	row, err := s.store.UpsertDomain(resellerdomain.Domain{
		ResellerID:         profile.ID,
		Domain:             domain,
		Type:               resellerdomain.DomainTypeCustom,
		VerificationStatus: resellerdomain.DomainVerificationPending,
		Status:             resellerdomain.DomainStatusPendingReview,
		IsPrimary:          false,
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "already exists") {
			return nil, resellercontract.ErrDomainConflict
		}
		return nil, err
	}
	return row, nil
}

func (s *ManagementService) ApproveDomain(ctx context.Context, adminID, domainID uint) (*resellerdomain.Domain, error) {
	return s.updateDomainStatus(ctx, adminID, domainID, resellerdomain.DomainStatusActive)
}

func (s *ManagementService) DisableDomain(ctx context.Context, adminID, domainID uint) (*resellerdomain.Domain, error) {
	return s.updateDomainStatus(ctx, adminID, domainID, resellerdomain.DomainStatusDisabled)
}

func (s *ManagementService) SetPrimaryDomain(ctx context.Context, adminID, domainID uint) (*resellerdomain.Domain, error) {
	if s == nil || s.store == nil || adminID == 0 || domainID == 0 {
		return nil, productcontract.ErrNotFound
	}
	cacheDomains := make([]string, 0, 4)
	err := s.store.WithinManagementTransaction(func(repoTx resellercontract.ManagementStore) error {
		target, err := repoTx.GetDomainByIDForUpdate(domainID)
		if err != nil {
			return err
		}
		if target == nil {
			return productcontract.ErrNotFound
		}
		if target.Status != resellerdomain.DomainStatusActive || target.VerificationStatus != resellerdomain.DomainVerificationVerified {
			return resellercontract.ErrDomainStatusInvalid
		}
		domains, err := repoTx.ListDomainsByResellerID(target.ResellerID)
		if err != nil {
			return err
		}
		for i := range domains {
			domain := domains[i]
			nextPrimary := domain.ID == target.ID
			if domain.IsPrimary == nextPrimary {
				if domain.Domain != "" {
					cacheDomains = append(cacheDomains, domain.Domain)
				}
				continue
			}
			domain.IsPrimary = nextPrimary
			if err := repoTx.UpdateDomain(&domain); err != nil {
				return err
			}
			if domain.Domain != "" {
				cacheDomains = append(cacheDomains, domain.Domain)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, domain := range cacheDomains {
		_ = cache.DelResellerDomain(ctx, domain)
	}
	return s.store.GetDomainByID(domainID)
}

func (s *ManagementService) updateProfileReviewStatus(adminID, profileID uint, targetStatus, reason string) (*resellerdomain.Profile, error) {
	if s == nil || s.store == nil || adminID == 0 || profileID == 0 {
		return nil, productcontract.ErrNotFound
	}
	cacheDomains := make([]string, 0, 4)
	err := s.store.WithinManagementTransaction(func(repoTx resellercontract.ManagementStore) error {
		profile, err := repoTx.GetProfileForUpdate(profileID)
		if err != nil {
			return err
		}
		if profile == nil {
			return productcontract.ErrNotFound
		}
		switch targetStatus {
		case resellerdomain.ProfileStatusRejected:
			if profile.Status != resellerdomain.ProfileStatusPendingReview {
				return resellercontract.ErrProfileStatusInvalid
			}
		case resellerdomain.ProfileStatusDisabled:
			if profile.Status != resellerdomain.ProfileStatusPendingReview && profile.Status != resellerdomain.ProfileStatusActive && profile.Status != resellerdomain.ProfileStatusRejected && !(profile.Status == resellerdomain.ProfileStatusDisabled && profile.ReviewedByParentID != 0) {
				return resellercontract.ErrProfileStatusInvalid
			}
		case resellerdomain.ProfileStatusActive:
			if profile.Status != resellerdomain.ProfileStatusDisabled {
				return resellercontract.ErrProfileStatusInvalid
			}
			if profile.ParentResellerID != 0 {
				parent, err := repoTx.GetProfileForUpdate(profile.ParentResellerID)
				if err != nil {
					return err
				}
				if !canInvite(parent) {
					return resellercontract.ErrTeamInvalid
				}
			}
		default:
			return resellercontract.ErrProfileStatusInvalid
		}
		domains, err := repoTx.ListDomainsByResellerID(profile.ID)
		if err != nil {
			return err
		}
		for i := range domains {
			if domains[i].Domain != "" {
				cacheDomains = append(cacheDomains, domains[i].Domain)
			}
		}
		now := time.Now()
		profile.ReviewedByParentID = 0
		profile.Status = targetStatus
		if targetStatus == resellerdomain.ProfileStatusRejected || targetStatus == resellerdomain.ProfileStatusDisabled {
			profile.RejectReason = strings.TrimSpace(reason)
		} else {
			profile.RejectReason = ""
		}
		profile.ReviewedBy = &adminID
		profile.ReviewedAt = &now
		return repoTx.UpdateProfile(profile)
	})
	if err != nil {
		return nil, err
	}
	for _, domain := range cacheDomains {
		_ = cache.DelResellerDomain(context.Background(), domain)
	}
	return s.store.GetProfileByID(profileID)
}

func (s *ManagementService) updateDomainStatus(ctx context.Context, adminID, domainID uint, targetStatus string) (*resellerdomain.Domain, error) {
	if s == nil || s.store == nil || adminID == 0 || domainID == 0 {
		return nil, productcontract.ErrNotFound
	}
	cacheDomains := make([]string, 0, 4)
	err := s.store.WithinManagementTransaction(func(repoTx resellercontract.ManagementStore) error {
		domain, err := repoTx.GetDomainByIDForUpdate(domainID)
		if err != nil {
			return err
		}
		if domain == nil {
			return productcontract.ErrNotFound
		}
		domains, err := repoTx.ListDomainsByResellerID(domain.ResellerID)
		if err != nil {
			return err
		}
		for i := range domains {
			if domains[i].Domain != "" {
				cacheDomains = append(cacheDomains, domains[i].Domain)
			}
		}
		switch targetStatus {
		case resellerdomain.DomainStatusActive:
			if domain.Status != resellerdomain.DomainStatusPendingReview && domain.Status != resellerdomain.DomainStatusDisabled {
				return resellercontract.ErrDomainStatusInvalid
			}
			now := time.Now()
			domain.Status = resellerdomain.DomainStatusActive
			domain.VerificationStatus = resellerdomain.DomainVerificationVerified
			domain.VerifiedAt = &now
			if !hasActiveVerifiedPrimary(domains, domain.ID) {
				domain.IsPrimary = true
			}
		case resellerdomain.DomainStatusDisabled:
			if domain.Status != resellerdomain.DomainStatusPendingReview && domain.Status != resellerdomain.DomainStatusActive {
				return resellercontract.ErrDomainStatusInvalid
			}
			domain.Status = resellerdomain.DomainStatusDisabled
			wasPrimary := domain.IsPrimary
			domain.IsPrimary = false
			if wasPrimary {
				for i := range domains {
					candidate := domains[i]
					if candidate.ID == domain.ID || candidate.Status != resellerdomain.DomainStatusActive || candidate.VerificationStatus != resellerdomain.DomainVerificationVerified {
						continue
					}
					if !candidate.IsPrimary {
						candidate.IsPrimary = true
						if err := repoTx.UpdateDomain(&candidate); err != nil {
							return err
						}
					}
					break
				}
			}
		default:
			return resellercontract.ErrDomainStatusInvalid
		}
		if err := repoTx.UpdateDomain(domain); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, domain := range cacheDomains {
		_ = cache.DelResellerDomain(ctx, domain)
	}
	return s.store.GetDomainByID(domainID)
}

func validateResellerProfileMarkup(defaultMarkup, maxMarkup decimal.Decimal) error {
	if defaultMarkup.LessThan(decimal.Zero) || maxMarkup.LessThan(decimal.Zero) {
		return resellercontract.ErrProfileStatusInvalid
	}
	if maxMarkup.GreaterThan(decimal.Zero) && defaultMarkup.GreaterThan(maxMarkup) {
		return resellercontract.ErrProfileStatusInvalid
	}
	return nil
}

func hasActiveVerifiedPrimary(domains []resellerdomain.Domain, excludeID uint) bool {
	for i := range domains {
		domain := domains[i]
		if domain.ID == excludeID {
			continue
		}
		if domain.IsPrimary && domain.Status == resellerdomain.DomainStatusActive && domain.VerificationStatus == resellerdomain.DomainVerificationVerified {
			return true
		}
	}
	return false
}

func normalizeAndValidateCustomDomain(raw string, cfg config.ResellerConfig) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", resellercontract.ErrDomainInvalid
	}
	if strings.Contains(trimmed, "://") || strings.ContainsAny(trimmed, "/?#") {
		return "", resellercontract.ErrDomainInvalid
	}
	domain := resellercontract.NormalizeHost(trimmed)
	if domain == "" {
		return "", resellercontract.ErrDomainInvalid
	}
	for _, mainHost := range cfg.MainHosts {
		if domain == resellercontract.NormalizeHost(mainHost) {
			return "", resellercontract.ErrDomainMainHostNotAllowed
		}
	}
	base := resellercontract.NormalizeHost(cfg.SubdomainBase)
	if base != "" && (domain == base || strings.HasSuffix(domain, "."+base)) {
		return "", resellercontract.ErrDomainMainHostNotAllowed
	}
	return domain, nil
}

func normalizeAndValidateSystemSubdomain(raw string, base string, cfg config.ResellerConfig) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", resellercontract.ErrDomainInvalid
	}
	if strings.Contains(trimmed, "://") || strings.Contains(trimmed, ":") || strings.ContainsAny(trimmed, "/?#") || strings.ContainsAny(trimmed, " \t\r\n") {
		return "", resellercontract.ErrDomainInvalid
	}
	base = resellercontract.NormalizeHost(base)
	if base == "" {
		return "", resellercontract.ErrSubdomainBaseMissing
	}
	normalized := resellercontract.NormalizeHost(trimmed)
	if normalized == "" {
		return "", resellercontract.ErrDomainInvalid
	}
	domain := normalized
	if !strings.Contains(normalized, ".") {
		if !isValidResellerSubdomainLabel(normalized) {
			return "", resellercontract.ErrDomainInvalid
		}
		domain = normalized + "." + base
	}
	if domain == base || !strings.HasSuffix(domain, "."+base) {
		return "", resellercontract.ErrDomainInvalid
	}
	label := strings.TrimSuffix(domain, "."+base)
	if strings.Contains(label, ".") || !isValidResellerSubdomainLabel(label) {
		return "", resellercontract.ErrDomainInvalid
	}
	for _, mainHost := range cfg.MainHosts {
		if domain == resellercontract.NormalizeHost(mainHost) {
			return "", resellercontract.ErrDomainMainHostNotAllowed
		}
	}
	return domain, nil
}

func isValidResellerSubdomainLabel(label string) bool {
	if label == "" || len(label) > 63 {
		return false
	}
	if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
		return false
	}
	for _, ch := range label {
		switch {
		case ch >= 'a' && ch <= 'z':
		case ch >= '0' && ch <= '9':
		case ch == '-':
		default:
			return false
		}
	}
	return true
}
