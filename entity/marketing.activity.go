package entity

// MarketingActivity 营销活动
type MarketingActivity struct {
	ActivityName      string                      `json:"activityName"`
	ActivityContent   string                      `json:"activityContent"`
	ActivityLabelTag  int                         `json:"activityLabelTag"`
	SessionAssignType int                         `json:"sessionAssignType"`
	BenefitLabelName  []string                    `json:"benefitLabelName"`
	ThematicList      []MarketingActivityThematic `json:"thematicList"`
}

// MarketingActivityThematic 活动主题
type MarketingActivityThematic struct {
	ActivityThematicId   int64                   `json:"activityThematicId"`
	ActivityThematicName string                  `json:"activityThematicName"`
	ActivityType         int                     `json:"activityType"`
	BenefitLabelName     []string                `json:"benefitLabelName"`
	DurationDays         int                     `json:"durationDays"`
	EnrollSource         int                     `json:"enrollSource"`
	SalePromotionLabel   string                  `json:"salePromotionLabel"`
	EnrollDeadLine       int64                   `json:"enrollDeadLine"`
	EnrollStartAt        int64                   `json:"enrollStartAt"`
	StartTime            int64                   `json:"startTime"`
	EndTime              int64                   `json:"endTime"`
	ActivityLabelTag     int                     `json:"activityLabelTag"`
	Sites                []MarketingActivitySite `json:"sites"`
}

// MarketingActivitySite 经营站点
type MarketingActivitySite struct {
	SiteId   int64  `json:"siteId"`
	SiteName string `json:"siteName"`
}

// MarketingActivityProductResult 活动商品滚动查询结果
type MarketingActivityProductResult struct {
	SearchScrollContext string                     `json:"searchScrollContext"`
	MatchList           []MarketingActivityProduct `json:"matchList"`
	HasMore             bool                       `json:"hasMore"`
}

// MarketingActivityProduct 符合报名条件的商品
type MarketingActivityProduct struct {
	ProductId            int64                   `json:"productId"`
	ProductName          string                  `json:"productName"`
	TargetActivityStock  int                     `json:"targetActivityStock"`
	SuggestActivityStock int                     `json:"suggestActivityStock"`
	IsApparel            int                     `json:"isApparel"`
	Currency             string                  `json:"currency"`
	Sites                []MarketingActivitySite `json:"sites"`
	EnrollSessionIdList  []int64                 `json:"enrollSessionIdList"`
	SkcList              []MarketingActivitySkc  `json:"skcList"`
}

// MarketingActivitySkc 活动商品 SKC
type MarketingActivitySkc struct {
	SkcId                int64                        `json:"skcId"`
	DailyPrice           int64                        `json:"dailyPrice"`
	ActivityPrice        int64                        `json:"activityPrice"`
	SuggestActivityPrice int64                        `json:"suggestActivityPrice"`
	Currency             string                       `json:"currency"`
	SitePriceList        []MarketingActivitySitePrice `json:"sitePriceList"`
	SkuList              []MarketingActivitySku       `json:"skuList"`
}

// MarketingActivitySku 活动商品 SKU
type MarketingActivitySku struct {
	SkuId                int64                        `json:"skuId"`
	DailyPrice           int64                        `json:"dailyPrice"`
	SuggestActivityPrice int64                        `json:"suggestActivityPrice"`
	Currency             string                       `json:"currency"`
	SitePriceList        []MarketingActivitySitePrice `json:"sitePriceList"`
}

// MarketingActivitySitePrice 站点活动价格
type MarketingActivitySitePrice struct {
	SiteId               int64  `json:"siteId"`
	SiteName             string `json:"siteName"`
	DailyPrice           int64  `json:"dailyPrice"`
	SuggestActivityPrice int64  `json:"suggestActivityPrice"`
}
