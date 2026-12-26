package application

import (
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	"github.com/shopspring/decimal"
)

const (
	RuleSourceSKU     = resellercontract.RuleSourceSKU
	RuleSourceProduct = resellercontract.RuleSourceProduct
	RuleSourceProfile = resellercontract.RuleSourceProfile
	RuleSourceInherit = resellercontract.RuleSourceInherit
)

func ResolveUnitAmount(profile *resellerdomain.Profile, productSetting, skuSetting *resellerdomain.ProductSetting, baseUnit decimal.Decimal) (decimal.Decimal, resellercontract.PricingRule, error) {
	return resellercontract.ResolveUnitAmount(profile, productSetting, skuSetting, baseUnit)
}
