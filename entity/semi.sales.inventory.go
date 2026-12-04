package entity

import "gopkg.in/guregu/null.v4"

// SemiSalesInventory 半托管销售库存
type SemiSalesInventory struct {
	ProductSkuId         int64     `json:"productSkuId"`         // 货品 SKUId
	SkuStockQuantity     null.Int  `json:"skuStockQuantity"`     // 货品 SKU 销售库存, 不允许查看时返回 null
	WarehouseId          string    `json:"warehouseId"`          // 发货仓库 ID
	WarehouseName        string    `json:"warehouseName"`        // 发货仓库名称
	EnablePreSale        null.Bool `json:"enablePreSale"`        // 是否开启预售
	PreSaleDeliveryDay   null.Int  `json:"preSaleDeliveryDay"`   // 在途库存补货日期
	PreSaleStockQuantity null.Int  `json:"preSaleStockQuantity"` // 预售库存数量
	ShippingMode         int       `json:"shippingMode"`         // 发货模式：1-卖家自发货，2-合作对接仓托管
	TempLockQuantity     null.Int  `json:"tempLockQuantity"`     // 未支付的库存数量（这部分库存可能存在消费者取消订单后的库存返增）
}
