package contract

import (
	"fmt"
	"strings"

	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"

	"github.com/shopspring/decimal"
)

const (
	RuleSourceSKU     = "sku"
	RuleSourceProduct = "product"
	RuleSourceProfile = "profile"
	RuleSourceInherit = "inherit"
)

// PricingRule 描述分销改价规则解析结果。
type PricingRule struct {
	Mode              string
	Source            string
	SettingID         *uint
	MarkupPercent     decimal.Decimal
	FixedMarkupAmount decimal.Decimal
	FixedPriceAmount  decimal.Decimal
}

// ResolveUnitAmount 按 SKU → 商品 → 资料默认加价 → 继承底价的优先级解析成交单价。
func ResolveUnitAmount(profile *resellerdomain.Profile, productSetting *resellerdomain.ProductSetting, skuSetting *resellerdomain.ProductSetting, baseUnit decimal.Decimal) (decimal.Decimal, PricingRule, error) {
	if skuSetting != nil && strings.TrimSpace(skuSetting.PricingMode) != resellerdomain.PricingModeInherit {
		return ApplyPricingRule(*skuSetting, RuleSourceSKU, baseUnit)
	}
	if productSetting != nil && strings.TrimSpace(productSetting.PricingMode) != resellerdomain.PricingModeInherit {
		return ApplyPricingRule(*productSetting, RuleSourceProduct, baseUnit)
	}
	if profile != nil && profile.DefaultMarkupPercent.Decimal.GreaterThan(decimal.Zero) {
		rule := PricingRule{
			Mode:          resellerdomain.PricingModeMarkupPercent,
			Source:        RuleSourceProfile,
			MarkupPercent: profile.DefaultMarkupPercent.Decimal.Round(2),
		}
		return ApplyMarkupPercent(baseUnit, rule.MarkupPercent), rule, nil
	}
	return baseUnit.Round(2), PricingRule{Mode: resellerdomain.PricingModeInherit, Source: RuleSourceInherit}, nil
}

// ApplyPricingRule 按单条分销配置计算单价。
func ApplyPricingRule(setting resellerdomain.ProductSetting, source string, baseUnit decimal.Decimal) (decimal.Decimal, PricingRule, error) {
	settingID := setting.ID
	rule := PricingRule{
		Mode:              strings.TrimSpace(setting.PricingMode),
		Source:            source,
		SettingID:         &settingID,
		MarkupPercent:     setting.MarkupPercent.Decimal.Round(2),
		FixedMarkupAmount: setting.FixedMarkupAmount.Decimal.Round(2),
		FixedPriceAmount:  setting.FixedPriceAmount.Decimal.Round(2),
	}
	switch rule.Mode {
	case resellerdomain.PricingModeMarkupPercent:
		return ApplyMarkupPercent(baseUnit, rule.MarkupPercent), rule, nil
	case resellerdomain.PricingModeFixedMarkup:
		return baseUnit.Add(rule.FixedMarkupAmount).Round(2), rule, nil
	case resellerdomain.PricingModeFixedPrice:
		return rule.FixedPriceAmount.Round(2), rule, nil
	case resellerdomain.PricingModeInherit:
		return baseUnit.Round(2), rule, nil
	default:
		return decimal.Zero, rule, ErrPricingModeInvalid
	}
}

// ApplyMarkupPercent 按百分比加价。
func ApplyMarkupPercent(baseUnit decimal.Decimal, percent decimal.Decimal) decimal.Decimal {
	return baseUnit.Mul(decimal.NewFromInt(100).Add(percent)).Div(decimal.NewFromInt(100)).Round(2)
}

func SupplyKey(productID, skuID uint) string { return fmt.Sprintf("%d:%d", productID, skuID) }

// SupplierChain 逐级查找直属上级，拒绝断链、循环、同账号和暂停供货。
func SupplierChain(profile *resellerdomain.Profile, lookup func(uint) (*resellerdomain.Profile, error)) ([]*resellerdomain.Profile, error) {
	if profile == nil || profile.ID == 0 || profile.Status != resellerdomain.ProfileStatusActive {
		return nil, ErrTeamInvalid
	}
	seen := map[uint]bool{profile.ID: true}
	owners := map[uint]bool{profile.UserID: true}
	var parents []*resellerdomain.Profile
	for child := profile; child.ParentResellerID != 0; {
		id := child.ParentResellerID
		if child.SupplyPaused || seen[id] {
			return nil, ErrTeamInvalid
		}
		parent, err := lookup(id)
		if err != nil {
			return nil, err
		}
		if parent == nil || parent.ID != id || parent.UserID == 0 || owners[parent.UserID] || !parent.CanRecruit || parent.Status != resellerdomain.ProfileStatusActive {
			return nil, ErrTeamInvalid
		}
		seen[id], owners[parent.UserID] = true, true
		parents = append(parents, parent)
		child = parent
	}
	return parents, nil
}

type SupplySource interface {
	GetProfileByID(uint) (*resellerdomain.Profile, error)
	ListProductSettingsForPricing(uint, []uint, []uint) ([]resellerdomain.ProductSetting, error)
}

// LoadSupply 将供货线和上级的下架范围按批加载；同一请求展示、试算、成交共用。
func LoadSupply(repo SupplySource, profile *resellerdomain.Profile, products, skus []uint) error {
	if profile.ParentResellerID == 0 {
		return nil
	}
	parents, err := SupplierChain(profile, repo.GetProfileByID)
	if err != nil {
		return err
	}
	profile.Suppliers = parents
	profile.HiddenSupply = map[string]bool{}
	for _, parent := range parents {
		rows, err := repo.ListProductSettingsForPricing(parent.ID, products, skus)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if !row.IsListed {
				profile.HiddenSupply[SupplyKey(row.ProductID, row.SKUID)] = true
			}
		}
	}
	return nil
}

// SupplyCosts 返回逐级拿货价，顺序为销售方、直属上级、再上级……。固定价优先，未设置的百分比不等于零加价。
func SupplyCosts(profile *resellerdomain.Profile, product *productdomain.Product, sku *productdomain.ProductSKU) (productcontract.ResellerTerms, []decimal.Decimal) {
	if profile.ParentResellerID == 0 {
		t := productcontract.PricesForReseller(product, sku, profile.ID)
		return t, []decimal.Decimal{t.Supply}
	}
	n := len(profile.Suppliers)
	if n == 0 || profile.SupplyPaused {
		return productcontract.ResellerTerms{}, nil
	}
	terms := productcontract.PricesForReseller(product, sku, profile.Suppliers[n-1].ID)
	costs := make([]decimal.Decimal, n+1)
	costs[n] = terms.Supply
	terms.Supply, terms.CustomSupply = decimal.Zero, true
	key := SupplyKey(product.ID, 0)
	if !costs[n].IsPositive() || costs[n].LessThan(terms.Cost) || profile.HiddenSupply[key] || (sku != nil && profile.HiddenSupply[SupplyKey(product.ID, sku.ID)]) {
		return terms, nil
	}
	for i := n - 1; i >= 0; i-- {
		child := profile
		if i > 0 {
			child = profile.Suppliers[i-1]
		}
		raw := child.SupplyPrices[key]
		if sku != nil {
			if price, ok := child.SupplyPrices[SupplyKey(product.ID, sku.ID)]; ok {
				raw = price
			}
		}
		var next decimal.Decimal
		if raw != "" {
			price, err := decimal.NewFromString(raw)
			if err != nil || !price.Equal(price.Round(2)) {
				return terms, nil
			}
			next = price
		} else if child.SupplyMarkupPercent != nil && !child.SupplyMarkupPercent.Decimal.IsNegative() {
			next = ApplyMarkupPercent(costs[i+1], child.SupplyMarkupPercent.Decimal)
		} else {
			return terms, nil
		}
		if next.LessThan(costs[i+1]) || next.GreaterThanOrEqual(decimal.New(1, 18)) {
			return terms, nil
		}
		costs[i] = next
	}
	terms.Supply = costs[0]
	return terms, costs
}

func SupplyTerms(profile *resellerdomain.Profile, product *productdomain.Product, sku *productdomain.ProductSKU) (productcontract.ResellerTerms, decimal.Decimal) {
	terms, costs := SupplyCosts(profile, product, sku)
	if len(costs) > 1 {
		return terms, costs[1]
	}
	return terms, decimal.Zero
}

func Quote(profile *resellerdomain.Profile, productSetting, skuSetting *resellerdomain.ProductSetting, terms productcontract.ResellerTerms) (decimal.Decimal, PricingRule, error) {
	baseUnit := terms.Supply.Round(2)
	resellerUnit, rule, err := ResolveUnitAmount(profile, productSetting, skuSetting, baseUnit)
	if err != nil {
		return decimal.Zero, rule, err
	}
	if rule.Source == RuleSourceInherit {
		resellerUnit = decimal.Max(terms.Retail, baseUnit, terms.Minimum).Round(2)
	}
	if !baseUnit.IsPositive() || resellerUnit.LessThan(baseUnit) || resellerUnit.LessThan(terms.Minimum) || resellerUnit.LessThan(terms.Cost) || (terms.CustomSupply && baseUnit.LessThan(terms.Cost)) {
		return resellerUnit, rule, ErrPriceBelowBase
	}
	if profile != nil && profile.MaxMarkupPercent.IsPositive() {
		implicit := resellerUnit.Sub(baseUnit).Div(baseUnit).Mul(decimal.NewFromInt(100)).Round(4)
		if implicit.GreaterThan(profile.MaxMarkupPercent.Decimal.Round(4)) {
			return resellerUnit, rule, ErrMarkupExceeded
		}
	}
	return resellerUnit, rule, nil
}
