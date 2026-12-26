package productwrite

import (
	"github.com/dujiao-next/internal/modules/catalog/product/contract"
	"github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/shopspring/decimal"
)

type ResellerDirectory interface {
	CountResellerProfiles(ids []uint) (int64, error)
}

func (s *WriteService) validateResellers(input CreateProductInput) error {
	ids := map[uint]bool{}
	collect := func(rule *productdomain.ResellerPricing) {
		if rule != nil {
			for _, special := range rule.Overrides {
				ids[special.ResellerID] = true
			}
		}
	}
	collect(input.ResellerPricing)
	for _, sku := range input.SKUs {
		collect(sku.ResellerPricing)
	}
	if len(ids) == 0 {
		return nil
	}
	if s.resellers == nil || ids[0] || len(ids) > 1000 {
		return productcontract.ErrResellerPricingInvalid
	}
	keys := make([]uint, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	count, err := s.resellers.CountResellerProfiles(keys)
	if err != nil {
		return err
	}
	if count != int64(len(ids)) {
		return productcontract.ErrResellerPricingInvalid
	}
	return nil
}

func supplyRule(rule *productdomain.ResellerPricing) *productdomain.ResellerPricing {
	if rule != nil && rule.SupplyPrice == nil && rule.MinimumPrice == nil && len(rule.Overrides) == 0 {
		return nil
	}
	return rule
}

func validateSupplyRule(rule *productdomain.ResellerPricing, cost decimal.Decimal) error {
	if rule == nil {
		return nil
	}
	valid := func(price decimal.Decimal) bool {
		return price.IsPositive() && price.Exponent() >= -2 && price.Exponent() <= 17 && price.LessThan(decimal.New(1, 18))
	}
	if rule.MinimumPrice != nil && !valid(*rule.MinimumPrice) {
		return productcontract.ErrResellerPricingInvalid
	}
	if rule.SupplyPrice != nil && (!valid(*rule.SupplyPrice) || rule.SupplyPrice.LessThan(cost)) {
		return productcontract.ErrResellerPricingInvalid
	}
	seen := map[uint]bool{}
	for _, entry := range rule.Overrides {
		if entry.ResellerID == 0 || seen[entry.ResellerID] || !valid(entry.Price) || entry.Price.LessThan(cost) {
			return productcontract.ErrResellerPricingInvalid
		}
		seen[entry.ResellerID] = true
	}
	return nil
}

func validateProductSupply(product *productdomain.Product, skus []productdomain.ProductSKU) error {
	if err := validateSupplyRule(product.ResellerPricing, product.CostPriceAmount.Decimal); err != nil {
		return err
	}
	for index := range skus {
		sku := &skus[index]
		if err := validateSupplyRule(sku.ResellerPricing, sku.CostPriceAmount.Decimal); err != nil {
			return err
		}
		if !sku.IsActive || product.ResellerPricing == nil {
			continue
		}
		terms := productcontract.PricesForReseller(product, sku, 0)
		if product.ResellerPricing.SupplyPrice != nil && terms.Supply.LessThan(terms.Cost) {
			return productcontract.ErrResellerPricingInvalid
		}
		for _, special := range product.ResellerPricing.Overrides {
			if productcontract.PricesForReseller(product, sku, special.ResellerID).Supply.LessThan(terms.Cost) {
				return productcontract.ErrResellerPricingInvalid
			}
		}
	}
	return nil
}
