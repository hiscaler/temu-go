package temu

import (
	"context"

	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/hiscaler/temu-go/entity"
	"github.com/hiscaler/temu-go/normal"
)

// marketingActivityService PA 网关营销活动只读服务
type marketingActivityService service

// MarketingActivityQueryParams 活动列表查询参数
// 官方文档未列出业务入参，activityType 根据接口错误说明传入
type MarketingActivityQueryParams struct {
	ActivityType int `json:"activityType"`
}

// Query 查询 PA 网关活动列表
// https://agentpartner.temu.com/document?cataId=875198836203&docId=925541647527
func (s marketingActivityService) Query(ctx context.Context, params MarketingActivityQueryParams) ([]entity.MarketingActivity, error) {
	if err := validation.Validate(params.ActivityType, validation.Required, validation.In(1, 5, 13, 27, 101)); err != nil {
		return nil, invalidInput(err)
	}
	var result struct {
		normal.Response
		Result struct {
			ActivityList []entity.MarketingActivity `json:"activityList"`
		} `json:"result"`
	}
	resp, err := s.httpClient.R().SetContext(ctx).SetBody(params).SetResult(&result).Post("bg.marketing.activity.list.get.global")
	if err = recheckError(resp, result.Response, err); err != nil {
		return nil, err
	}
	return result.Result.ActivityList, nil
}

// MarketingActivityProductQueryParams 活动商品滚动查询参数
type MarketingActivityProductQueryParams struct {
	ActivityType        int      `json:"activityType"`
	RowCount            int      `json:"rowCount"`
	SearchScrollContext string   `json:"searchScrollContext,omitempty"`
	ProductIds          []int64  `json:"productIds,omitempty"`
	ProductSkuExtCodes  []string `json:"productSkuExtCodes,omitempty"`
	ProductSkcIds       []int64  `json:"productSkcIds,omitempty"`
	ProductSkcExtCodes  []string `json:"productSkcExtCodes,omitempty"`
	ProductSkuIds       []int64  `json:"productSkuIds,omitempty"`
	SiteId              int64    `json:"siteId,omitempty"`
	SiteIds             []int64  `json:"siteIds,omitempty"`
	ActivityThematicId  int64    `json:"activityThematicId,omitempty"`
}

// Products 查询符合活动报名条件的商品
// https://agentpartner.temu.com/document?cataId=875198836203&docId=925542694225
func (s marketingActivityService) Products(ctx context.Context, params MarketingActivityProductQueryParams) (*entity.MarketingActivityProductResult, error) {
	if err := validation.ValidateStruct(&params,
		validation.Field(&params.ActivityType, validation.Required, validation.In(1, 5, 13, 27, 101)),
		validation.Field(&params.RowCount, validation.Required, validation.Min(1)),
	); err != nil {
		return nil, invalidInput(err)
	}
	var result struct {
		normal.Response
		Result entity.MarketingActivityProductResult `json:"result"`
	}
	resp, err := s.httpClient.R().SetContext(ctx).SetBody(params).SetResult(&result).Post("bg.marketing.activity.product.get.global")
	if err = recheckError(resp, result.Response, err); err != nil {
		return nil, err
	}
	return &result.Result, nil
}
