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

// SupplyTerms 在店铺展示、试算和下单时使用同一份上下级价格。二级未获供货时禁止回落到主站价。
func SupplyTerms(profile *resellerdomain.Profile, product *productdomain.Product, sku *productdomain.ProductSKU) (productcontract.ResellerTerms, decimal.Decimal) {
	if profile.ParentResellerID == 0 {
		return productcontract.PricesForReseller(product, sku, profile.ID), decimal.Zero
	}
	terms := productcontract.PricesForReseller(product, sku, profile.ParentResellerID)
	upstream := terms.Supply
	terms.Supply = decimal.Zero
	terms.CustomSupply = true
	if profile.SupplyPaused || !upstream.IsPositive() || upstream.LessThan(terms.Cost) {
		return terms, upstream
	}
	price := profile.SupplyPrices[SupplyKey(product.ID, 0)]
	if sku != nil {
		if v, ok := profile.SupplyPrices[SupplyKey(product.ID, sku.ID)]; ok {
			price = v
		}
	}
	value, err := decimal.NewFromString(price)
	if err == nil && value.GreaterThanOrEqual(upstream) && value.Equal(value.Round(2)) {
		terms.Supply = value
	}
	return terms, upstream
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
