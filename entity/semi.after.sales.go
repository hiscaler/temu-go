package entity

// SemiParentAfterSales 父售后单
type SemiParentAfterSales struct {
	ParentAfterSalesSn     string `json:"parentAfterSalesSn"`
	ParentOrderSn          string `json:"parentOrderSn"`
	AfterSalesType         int    `json:"afterSalesType"`
	ParentAfterSalesStatus int    `json:"parentAfterSalesStatus"`
	AfterSalesStatusGroup  int    `json:"afterSalesStatusGroup"`
	CreateAt               int64  `json:"createAt"`
	UpdateAt               int64  `json:"updateAt"`
	AvailableOperateList   []int  `json:"availableOperateList"`
	OperateExpireTimeMs    int64  `json:"operateExpireTimeMs"`
	ReturnDeliveryType     int    `json:"returnDeliveryType"`
}

// SemiAfterSalesProduct 售后货品信息
type SemiAfterSalesProduct struct {
	ProductSkuId int64  `json:"productSkuId"`
	ExtCode      string `json:"extCode"`
}

// SemiAfterSales 售后明细单
type SemiAfterSales struct {
	AfterSalesSn               string                  `json:"afterSalesSn"`
	ParentAfterSalesSn         string                  `json:"parentAfterSalesSn"`
	ProductSkuId               int64                   `json:"productSkuId"`
	GoodsId                    int64                   `json:"goodsId"`
	SkuId                      int64                   `json:"skuId"`
	ProductList                []SemiAfterSalesProduct `json:"productList"`
	ApplyAfterSalesGoodsNumber int64                   `json:"applyAfterSalesGoodsNumber"`
	AfterSalesStatus           int                     `json:"afterSalesStatus"`
	AfterSalesType             int                     `json:"afterSalesType"`
}

// SemiAfterSalesMoney 售后金额
type SemiAfterSalesMoney struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
}

// SemiAfterSalesGoodsInfo 售后商品信息
type SemiAfterSalesGoodsInfo struct {
	ProductSkuId int64                   `json:"productSkuId"`
	GoodsId      int64                   `json:"goodsId"`
	SkuId        int64                   `json:"skuId"`
	ProductList  []SemiAfterSalesProduct `json:"productList"`
}

// SemiAfterSalesDetailItem 父售后详情中的售后明细
type SemiAfterSalesDetailItem struct {
	AfterSalesSn               string                  `json:"afterSalesSn"`
	OrderSn                    string                  `json:"orderSn"`
	ApplyAfterSalesGoodsNumber int64                   `json:"applyAfterSalesGoodsNumber"`
	ApplyRefundAmount          *SemiAfterSalesMoney    `json:"applyRefundAmount"`
	AfterSalesReasonDesc       string                  `json:"afterSalesReasonDesc"`
	AfterSalesReasonCode       int                     `json:"afterSalesReasonCode"`
	BuyerComment               string                  `json:"buyerComment"`
	AfterSalesStatus           int                     `json:"afterSalesStatus"`
	AfterSalesGoodsInfo        SemiAfterSalesGoodsInfo `json:"afterSalesGoodsInfo"`
}

// SemiParentAfterSalesDetail 父售后单详情
type SemiParentAfterSalesDetail struct {
	ParentAfterSalesSn     string                         `json:"parentAfterSalesSn"`
	ParentOrderSn          string                         `json:"parentOrderSn"`
	AfterSalesType         int                            `json:"afterSalesType"`
	ParentAfterSalesStatus int                            `json:"parentAfterSalesStatus"`
	CreateAtMillis         int64                          `json:"createAtMillis"`
	LastUpdateAtMillis     int64                          `json:"lastUpdateAtMillis"`
	AvailableOperateList   []int                          `json:"availableOperateList"`
	RefundSummary          map[string]SemiAfterSalesMoney `json:"refundSummary"`
	AfterSalesList         []SemiAfterSalesDetailItem     `json:"afterSalesList"`
}
