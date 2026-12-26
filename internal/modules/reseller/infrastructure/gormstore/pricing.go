package gormstore

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	resellerdomain "github.com/dujiao-next/internal/modules/reseller/domain"
	"gorm.io/gorm"
)

// ListProductSettingsForPricing 批量获取分销定价所需的商品级与 SKU 级配置。
func (r *Store) ListProductSettingsForPricing(resellerID uint, productIDs []uint, skuIDs []uint) ([]resellerdomain.ProductSetting, error) {
	if resellerID == 0 || len(productIDs) == 0 {
		return []resellerdomain.ProductSetting{}, nil
	}
	productIDs = uniqueUintSlice(productIDs)
	skuIDs = uniqueUintSlice(skuIDs)

	query := r.db.Where("reseller_id = ? AND product_id IN ? AND deleted_at IS NULL", resellerID, productIDs)
	if len(skuIDs) > 0 {
		query = query.Where("(sku_id = 0 OR sku_id IN ?)", skuIDs)
	}

	var rows []resellerdomain.ProductSetting
	if err := query.Order("product_id ASC, sku_id ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

// ListHiddenProductIDs 返回分销前台列表应在查询层排除的商品 ID。
func (r *Store) ListHiddenProductIDs(resellerID uint) ([]uint, error) {
	if resellerID == 0 {
		return []uint{}, nil
	}

	var profile resellerdomain.Profile
	if err := r.db.Where("id=? AND deleted_at IS NULL", resellerID).Limit(1).Find(&profile).Error; err != nil {
		return nil, err
	}
	if profile.ParentResellerID != 0 {
		return r.hiddenSupplyProducts(&profile)
	}
	hidden := map[uint]struct{}{}
	var productHidden []uint
	if err := r.db.Model(&resellerdomain.ProductSetting{}).
		Where("reseller_id = ? AND sku_id = 0 AND is_listed = ? AND deleted_at IS NULL", resellerID, false).
		Pluck("product_id", &productHidden).Error; err != nil {
		return nil, err
	}
	for _, id := range productHidden {
		if id != 0 {
			hidden[id] = struct{}{}
		}
	}

	var skuHidden []uint
	if err := r.db.Model(&productdomain.ProductSKU{}).
		Select("product_skus.product_id").
		Joins(
			"JOIN reseller_product_settings rps ON rps.product_id = product_skus.product_id AND rps.sku_id = product_skus.id AND rps.reseller_id = ? AND rps.is_listed = ? AND rps.deleted_at IS NULL",
			resellerID,
			false,
		).
		Where("product_skus.is_active = ? AND product_skus.deleted_at IS NULL", true).
		Group("product_skus.product_id").
		Having("COUNT(product_skus.id) = (SELECT COUNT(1) FROM product_skus ps2 WHERE ps2.product_id = product_skus.product_id AND ps2.is_active = ? AND ps2.deleted_at IS NULL)", true).
		Pluck("product_skus.product_id", &skuHidden).Error; err != nil {
		return nil, err
	}
	for _, id := range skuHidden {
		if id != 0 {
			hidden[id] = struct{}{}
		}
	}

	ids := make([]uint, 0, len(hidden))
	for id := range hidden {
		ids = append(ids, id)
	}
	return ids, nil
}

// 分页前按整条供货线检查同一个 SKU 是否可售；各级可供的 SKU 可能互不重叠。
func (r *Store) hiddenSupplyProducts(profile *resellerdomain.Profile) ([]uint, error) {
	active := r.db.Model(&productdomain.Product{}).Where("deleted_at IS NULL AND is_active = ?", true)
	var hidden []uint
	parents, err := resellercontract.SupplierChain(profile, r.GetProfileByID)
	if errors.Is(err, resellercontract.ErrTeamInvalid) {
		err = active.Pluck("id", &hidden).Error
		return hidden, err
	}
	if err != nil {
		return nil, err
	}
	profile.Suppliers = parents
	// 任何没有百分比兜底的层级都限定了候选范围。先排除未报价商品，避免为它们加载全部 SKU。
	child := profile
	for _, parent := range parents {
		if child.SupplyMarkupPercent == nil {
			var allowed []uint
			for key := range child.SupplyPrices {
				pid, _, ok := strings.Cut(key, ":")
				if n, err := strconv.ParseUint(pid, 10, 64); ok && err == nil && n != 0 {
					allowed = append(allowed, uint(n))
				}
			}
			if len(allowed) == 0 {
				err = active.Pluck("id", &hidden).Error
				return hidden, err
			}
			allowed = uniqueUintSlice(allowed)
			if err := active.Session(&gorm.Session{}).Where("id NOT IN ?", allowed).Pluck("id", &hidden).Error; err != nil {
				return nil, err
			}
			active = active.Where("id IN ?", allowed)
			break
		}
		child = parent
	}
	ids := []uint{profile.ID}
	for _, p := range parents {
		ids = append(ids, p.ID)
	}
	var settings []resellerdomain.ProductSetting
	if err := r.db.Where("reseller_id IN ? AND deleted_at IS NULL AND (reseller_id = ? OR is_listed = ?)", ids, profile.ID, false).Find(&settings).Error; err != nil {
		return nil, err
	}
	profile.HiddenSupply = map[string]bool{}
	var own []resellerdomain.ProductSetting
	for _, setting := range settings {
		if !setting.IsListed {
			profile.HiddenSupply[resellercontract.SupplyKey(setting.ProductID, setting.SKUID)] = true
		} else {
			own = append(own, setting)
		}
	}
	products, skus := resellercontract.BuildSettingIndexes(own)
	visible := func(p *productdomain.Product, sku *productdomain.ProductSKU) bool {
		var setting *resellerdomain.ProductSetting
		if sku != nil {
			setting = skus[resellercontract.SettingKey{ProductID: p.ID, SKUID: sku.ID}]
		}
		terms, _ := resellercontract.SupplyTerms(profile, p, sku)
		_, _, err := resellercontract.Quote(profile, products[p.ID], setting, terms)
		return err == nil
	}
	var batch []productdomain.Product
	err = active.Select("id", "price_amount", "cost_price_amount", "reseller_pricing").
		Preload("SKUs", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "product_id", "price_amount", "cost_price_amount", "reseller_pricing").
				Where("deleted_at IS NULL AND is_active = ?", true)
		}).FindInBatches(&batch, 500, func(_ *gorm.DB, _ int) error {
		for i := range batch {
			p := &batch[i]
			if len(p.SKUs) == 0 && visible(p, nil) || slices.ContainsFunc(p.SKUs, func(sku productdomain.ProductSKU) bool { return visible(p, &sku) }) {
				continue
			}
			hidden = append(hidden, p.ID)
		}
		return nil
	}).Error
	return hidden, err
}

func uniqueUintSlice(values []uint) []uint {
	if len(values) == 0 {
		return nil
	}
	seen := make(map[uint]struct{}, len(values))
	result := make([]uint, 0, len(values))
	for _, value := range values {
		if value == 0 {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
