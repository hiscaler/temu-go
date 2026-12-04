package entity

import "gopkg.in/guregu/null.v4"

// GoodsQuantity
// Deprecated: 使用 SemiSalesInventory 代替
type GoodsQuantity struct {
	ProductSkuId     int64    `json:"productSkuId"`     // 货品SKUId
	SkuStockQuantity null.Int `json:"skuStockQuantity"` // 货品 SKU 销售库存，不允许查看时返回 null
	WarehouseId      string   `json:"warehouseId"`      // 发货仓库 ID
	ShippingMode     int      `json:"shippingMode"`     // 发货模式：1-卖家自发货，2-合作对接仓托管
	TempLockQuantity null.Int `json:"tempLockQuantity"` // 未支付的库存数量（这部分库存可能存在消费者取消订单后的库存返增）
}
