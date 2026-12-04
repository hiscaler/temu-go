package temu

// 半托管专属服务
type semiManagedService struct {
	Order                  semiOrderService                  // 订单
	AfterSales             semiAfterSalesService             // 售后
	OnlineOrder            semiOnlineOrderService            // 在线下单
	SalesInventory         semiSalesInventoryService         // 销售库存
	OrderLogisticsShipment semiOrderLogisticsShipmentService // 订单物流信息
	OrderLogisticsScanForm semiOrderLogisticsScanFormService // 订单物流扫描单
	FreightTemplate        semiFreightTemplateService        // 运费模板
	Logistics              semiLogisticsService              // 物流
	Ad                     semiAdService                     // 广告
	Activity               semiActivityService               // 活动
}

// 在线下单服务
type semiOnlineOrderService struct {
	Logistics semiOnlineOrderLogisticsService // 物流服务
	Package   semiOnlineOrderPackageService   // 包裹服务
}

// 在线下单物流服务
type semiOnlineOrderLogisticsService struct {
	ServiceProvider semiOnlineOrderLogisticsServiceProviderService // 服务商
	Shipment        semiOnlineOrderLogisticsShipmentService        // 发货
	Warehouse       semiOnlineOrderLogisticsWarehouseService       // 仓库
}

// 在线下单包裹服务
type semiOnlineOrderPackageService struct {
	Unshipped semiOnlineOrderUnshippedPackageService // 未发货
	Shipped   semiOnlineOrderShippedPackageService   // 已发货
}
