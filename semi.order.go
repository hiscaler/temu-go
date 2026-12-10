package temu

import (
	"context"
	"crypto/md5"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	gci "github.com/echo-ok/goods-customization-information"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-resty/resty/v2"
	"github.com/hiscaler/gox/filex"
	"github.com/hiscaler/gox/randx"
	"github.com/hiscaler/temu-go/entity"
	"github.com/hiscaler/temu-go/helpers"
	"github.com/hiscaler/temu-go/internal/httplog"
	"github.com/hiscaler/temu-go/normal"
	"github.com/hiscaler/temu-go/validators/is"
	"gopkg.in/guregu/null.v4"
)

// 订单服务（半托管专属，必须在 US/EU 网关调用）
type semiOrderService service

const maxCustomizationInformationOrders = 10

type SemiOrderQueryParams struct {
	normal.ParameterWithPager
	PageNumber int `json:"pageNumber"` // 第几页
	// 父单状态，默认查全部枚举值如下
	// 0-全部
	// 1-”PENDING“，待处理
	// 2-"UN_SHIPPING"，待发货
	// 3-"CANCELED",已取消
	// 4-"SHIPPED"，已发货
	// 5-“RECEIPTED”,已签收
	// 41-部分发货（仅本地店铺）
	// 51-部分收货（仅本地店铺）
	ParentOrderStatus         null.Int `json:"parentOrderStatus,omitempty"`         // 父单状态
	CreateBefore              string   `json:"createBefore,omitempty"`              // 父单创建时间结束查询时间，格式是秒时间戳。查询时间需要同时入参开始和结束时间才生效
	CreateAfter               string   `json:"createAfter,omitempty"`               // 父单创建时间开始查询时间，格式是秒时间戳
	ParentOrderSnList         []string `json:"parentOrderSnList,omitempty"`         // 父单号列表，单次请求最多 20 个
	SkuId                     int64    `json:"skuId,omitempty"`                     // 订单商品 SKU ID
	ExpectShipLatestTimeStart string   `json:"expectShipLatestTimeStart,omitempty"` // 期望最晚发货时间开始查询时间，格式是秒时间戳
	ExpectShipLatestTimeEnd   string   `json:"expectShipLatestTimeEnd,omitempty"`   // 期望最晚发货时间结束查询时间，格式是秒时间戳。查询时间需要同时入参开始和结束时间才生效
	UpdateAtStart             string   `json:"updateAtStart,omitempty"`             // 订单更新时间开始查询时间，格式是秒时间戳
	UpdateAtEnd               string   `json:"updateAtEnd,omitempty"`               // 订单更新时间结束查询时间，格式是秒时间戳。查询时间需要同时入参开始和结束时间才生效
	RegionId                  int      `json:"regionId"`                            // 区域 ID，美国-211
	// 子订单履约类型，具体枚举值如下：
	// 1. 数组只传入 fulfillBySeller，只返回卖家履约子订单列表
	// 2. 数组只传入 fulfillByCooperativeWarehouse，只返回合作仓履约子订单列表
	// 3. 数组传入 fulfillBySeller 和 fulfillByCooperativeWarehouse，返回卖家履约子订单列表+合作仓履约子订单列表
	// 4. fulfillmentTypeList不传或者传了为空，默认返回卖家履约子订单列表
	FulfillmentTypeList     []string    `json:"fulfillmentTypeList,omitempty"`     // 子订单履约类型
	ParentOrderLabel        []string    `json:"parentOrderLabel,omitempty"`        // PO 单订单状态标签
	PackageAbnormalTypeList []string    `json:"packageAbnormalTypeList,omitempty"` // 发货后的包裹物流异常筛选
	SortBy                  null.String `json:"sortby,omitempty"`                  // 排序依据，倒序输出。默认按照订单创建时间，对应枚举为：updateTime、createTime
}

func (m SemiOrderQueryParams) validate() error {
	return validation.ValidateStruct(&m,
		validation.Field(&m.ParentOrderStatus, validation.When(m.ParentOrderStatus.Valid, validation.By(func(value interface{}) error {
			v, ok := value.(null.Int)
			if !ok {
				return errors.New("无效的父单状态")
			}

			return validation.Validate(int(v.Int64), validation.In(
				entity.SemiOrderStatusAll,
				entity.SemiOrderStatusPending,
				entity.SemiOrderStatusUnShipping,
				entity.SemiOrderStatusCanceled,
				entity.SemiOrderStatusShipped,
				entity.SemiOrderStatusReceipted,
				entity.SemiOrderStatusPartialCanceled,
				entity.SemiOrderStatusPartialReceipted,
			).Error("无效的父单状态"))
		}))),
		validation.Field(&m.CreateBefore,
			validation.When(m.CreateBefore != "" || m.CreateAfter != "", validation.By(is.TimeRange(m.CreateAfter, m.CreateBefore, time.DateTime))),
		),
		validation.Field(&m.ExpectShipLatestTimeStart,
			validation.When(m.ExpectShipLatestTimeStart != "" || m.ExpectShipLatestTimeEnd != "", validation.By(is.TimeRange(m.ExpectShipLatestTimeStart, m.ExpectShipLatestTimeEnd, time.DateTime))),
		),
		validation.Field(&m.UpdateAtStart,
			validation.When(m.UpdateAtStart != "" || m.UpdateAtEnd != "", validation.By(is.TimeRange(m.UpdateAtStart, m.UpdateAtEnd, time.DateTime))),
		),
		validation.Field(&m.RegionId, validation.By(is.RegionId(entity.RegionIds))),
		validation.Field(&m.FulfillmentTypeList, validation.Each(validation.By(func(value interface{}) error {
			v, ok := value.(string)
			if !ok {
				return errors.New("无效的子订单履约类型")
			}
			return validation.Validate(v, validation.In(
				entity.SemiOrderFulfillmentTypeBySeller,
				entity.SemiOrderFulfillmentTypeByCooperativeWarehouse,
			).Error("无效的子订单履约类型"))
		}))),
		validation.Field(&m.ParentOrderLabel, validation.Each(validation.By(func(value interface{}) error {
			v, ok := value.(string)
			if !ok {
				return errors.New("无效的父单状态标签")
			}
			return validation.Validate(v, validation.In(
				entity.SemiParentOrderLabelSoonToBeOverdue,
				entity.SemiParentOrderLabelPastDue,
				entity.SemiParentOrderLabelPendingBuyerCancellation,
				entity.SemiParentOrderLabelPendingBuyerAddressChange,
			).Error("无效的父单状态标签"))
		}))),
		validation.Field(&m.SortBy, validation.When(m.SortBy.Valid, validation.By(func(value interface{}) error {
			v, ok := value.(null.String)
			if !ok {
				return errors.New("无效的排序依据")
			}
			return validation.Validate(v.String, validation.In(
				entity.SemiOrderOrderByCreateTime,
				entity.SemiOrderOrderByUpdateTime,
			).Error("无效的排序依据"))
		}))),
	)
}

// Query 订单列表查询接口
// https://seller.kuajingmaihuo.com/sop/view/867739977041685428#r2WKrz
func (s semiOrderService) Query(ctx context.Context, params SemiOrderQueryParams) (items []entity.ParentOrder, total, totalPages int, isLastPage bool, err error) {
	params.PageNumber = params.TidyPager().Page
	params.OmitPage()
	if err = params.validate(); err != nil {
		err = invalidInput(err)
		return
	}

	if params.CreateBefore != "" && params.CreateAfter != "" {
		if start, end, e := helpers.StrTime2Unix(params.CreateAfter, params.CreateBefore); e == nil {
			params.CreateBefore = end
			params.CreateAfter = start
		}
	}

	if params.ExpectShipLatestTimeStart != "" && params.ExpectShipLatestTimeEnd != "" {
		if start, end, e := helpers.StrTime2Unix(params.ExpectShipLatestTimeStart, params.ExpectShipLatestTimeEnd); e == nil {
			params.ExpectShipLatestTimeStart = start
			params.ExpectShipLatestTimeEnd = end
		}
	}

	if params.UpdateAtStart != "" && params.UpdateAtEnd != "" {
		if start, end, e := helpers.StrTime2Unix(params.UpdateAtStart, params.UpdateAtEnd); e == nil {
			params.UpdateAtStart = start
			params.UpdateAtEnd = end
		}
	}

	var result = struct {
		normal.Response
		Result struct {
			TotalItemNum int                  `json:"totalItemNum"`
			PageItems    []entity.ParentOrder `json:"pageItems"`
		} `json:"result"`
	}{}

	resp, err := s.httpClient.R().
		SetContext(ctx).
		SetBody(params).
		SetResult(&result).
		Post("bg.order.list.v2.get")
	if err = recheckError(resp, result.Response, err); err != nil {
		return
	}

	items = result.Result.PageItems
	total, totalPages, isLastPage = parseResponseTotal(params.Page, params.PageSize, result.Result.TotalItemNum)
	return
}

type SemiOrderDetailQueryParams struct {
	ParentOrderSn string `json:"parentOrderSn"` // Parent order number
	// The type of order fulfillment. Enum values:
	// fulfillBySeller: fulfill by seller.
	// fulfillByCooperativeWarehouse: fulfill by Partner Warehouse.
	// fulfillBy3rdPartyReturnWarehouse: fulfill by third-party returning warehouse.
	// If not filled in, it defaults to fulfillBySeller.
	FulfillmentTypeList []string `json:"fulfillmentTypeList"`
}

func validateCustomizationInformationOrderNumbers(orderNumbers []string) error {
	if len(orderNumbers) == 0 {
		return errors.New("待查询半托订单定制信息子单号列表不能为空")
	}
	if len(orderNumbers) > maxCustomizationInformationOrders {
		return fmt.Errorf("待查询半托订单定制信息子单号列表不能超过 %d 个", maxCustomizationInformationOrders)
	}
	for _, number := range orderNumbers {
		if number == "" {
			return errors.New("待查询半托订单定制信息子单号列表不能包含空字符串")
		}
		if number != strings.TrimSpace(number) {
			return fmt.Errorf("无效的子单号 %s", number)
		}
	}

	return nil
}

func (m SemiOrderDetailQueryParams) validate() error {
	return validation.ValidateStruct(&m,
		validation.Field(&m.ParentOrderSn, validation.Required.Error("父单号不能为空")),
	)
}

// Detail 订单详情
// https://partner-us.temu.com/documentation?menu_code=fb16b05f7a904765aac4af3a24b87d4a&sub_menu_code=9bf33a25319e4d7bbaf5ece4b823b9c3
func (s semiOrderService) Detail(ctx context.Context, params SemiOrderDetailQueryParams) (*entity.ParentOrder, error) {
	if err := params.validate(); err != nil {
		err = invalidInput(err)
		return nil, err
	}

	var result = struct {
		normal.Response
		Result entity.ParentOrder `json:"result"`
	}{}

	resp, err := s.httpClient.R().
		SetContext(ctx).
		SetBody(params).
		SetResult(&result).
		Post("bg.order.detail.v2.get")
	if err = recheckError(resp, result.Response, err); err != nil {
		return nil, err
	}

	return &result.Result, nil
}

// Amount 查询父订单及子订单的金额，金额以对应币种的最小单位返回。
// https://partner-us.temu.com/documentation?menu_code=fb16b05f7a904765aac4af3a24b87d4a&sub_menu_code=5454abbb70374f4ba7f72ac654fdb174
func (s semiOrderService) Amount(ctx context.Context, parentOrderNumber string) (*entity.SemiOrderAmount, error) {
	if strings.TrimSpace(parentOrderNumber) == "" {
		return nil, invalidInput(errors.New("父单号不能为空"))
	}

	var result struct {
		normal.Response
		Result entity.SemiOrderAmount `json:"result"`
	}
	resp, err := s.httpClient.R().
		SetContext(ctx).
		SetBody(map[string]string{"parentOrderSn": parentOrderNumber}).
		SetResult(&result).
		Post("bg.order.amount.query")
	if err = recheckError(resp, result.Response, err); err != nil {
		return nil, err
	}

	return &result.Result, nil
}

// ShippingInformation 订单收货地址查询接口（bg.order.shippinginfo.v2.get）
// https://seller.kuajingmaihuo.com/sop/view/867739977041685428#AVEKr6
func (s semiOrderService) ShippingInformation(ctx context.Context, parentOrderNumber string) (entity.SemiOrderShippingInformation, error) {
	var result = struct {
		normal.Response
		Result entity.SemiOrderShippingInformation `json:"result"`
	}{}

	resp, err := s.httpClient.
		R().
		SetContext(ctx).
		SetBody(map[string]string{"parentOrderSn": parentOrderNumber}).
		SetResult(&result).
		Post("bg.order.shippinginfo.v2.get")
	if err = recheckError(resp, result.Response, err); err != nil {
		return entity.SemiOrderShippingInformation{}, err
	}

	return result.Result, nil
}

// CustomizationInformation 半托订单定制信息查询
// https://partner.temu.com/documentation?menu_code=fb16b05f7a904765aac4af3a24b87d4a&sub_menu_code=e8f86a2f5241441e9b095bf309d04dce
// 注意：orderNumbers 为子单号
func (s semiOrderService) CustomizationInformation(ctx context.Context, orderNumbers ...string) ([]entity.SemiOrderCustomizationInformation, error) {
	if err := validateCustomizationInformationOrderNumbers(orderNumbers); err != nil {
		return nil, err
	}

	var result = struct {
		normal.Response
		Result []entity.SemiOrderCustomizationInformation `json:"result"`
	}{}
	resp, err := s.httpClient.
		R().
		SetContext(ctx).
		SetBody(map[string][]string{"orderSnList": orderNumbers}).
		SetResult(&result).
		Post("bg.order.customization.get")
	if err = recheckError(resp, result.Response, err); err != nil {
		return nil, err
	}

	results := result.Result
	if len(results) == 0 {
		return results, nil
	}

	imagePreviews := make(map[int]map[int]entity.SemiOrderCustomizationInformationPreview)
	for i, res := range results {
		for j, v := range res.PreviewList {
			if v.PreviewType == 1 || v.PreviewType == 3 {
				if _, ok := imagePreviews[i]; !ok {
					imagePreviews[i] = make(map[int]entity.SemiOrderCustomizationInformationPreview)
				}
				imagePreviews[i][j] = v
			}
		}
	}
	if len(imagePreviews) == 0 {
		return results, nil
	}

	keys := []string{
		"toa-access-token",
		"toa-app-key",
		"toa-random",
		"toa-timestamp",
	}
	dir := "./static_files/temu/semi/images"
	sb := strings.Builder{}
	headers := map[string]string{
		"toa-app-key":      s.config.AppKey,
		"toa-access-token": s.config.AccessToken,
	}
	timeout := time.Duration(s.config.Timeout) * time.Second
	httpClient := resty.New().
		SetHeaders(map[string]string{
			"Content-Type": "application/json",
			"User-Agent":   UserAgent,
		}).
		SetAllowGetMethodPayload(true).
		SetTimeout(timeout).
		SetTransport(&http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !s.config.VerifySSL},
			DialContext: (&net.Dialer{
				Timeout: timeout,
			}).DialContext,
		})
	if s.config.ProxyURL != "" {
		httpClient.SetProxy(s.config.ProxyURL)
	}
	httplog.Configure(httpClient, s.config)
	if s.debug {
		httpClient.EnableTrace()
	}
	for i, res := range imagePreviews {
		for j, pl := range res {
			if !pl.ImageUrl.Valid {
				continue
			}

			var parsedURL *url.URL
			parsedURL, err = url.Parse(pl.ImageUrl.String)
			if err != nil {
				results[i].PreviewList[j].ImageDownloadError = null.StringFrom(err.Error())
				continue
			}
			filename := strings.ToLower(filepath.Base(parsedURL.Path))
			if filename == "" {
				results[i].PreviewList[j].ImageDownloadError = null.StringFrom("无法获取文件名")
			}
			savePath := filepath.Join(dir, filename)
			if filex.Exists(savePath) {
				results[i].PreviewList[j].ImageDownloadUrl = null.StringFrom(urlJoin(s.config.StaticFileServer, savePath))
				continue
			}

			headers["toa-random"] = randx.Number(32)
			headers["toa-timestamp"] = strconv.FormatInt(time.Now().Unix(), 10)
			sb.Reset()
			sb.WriteString(s.config.AppSecret)
			for _, key := range keys {
				sb.WriteString(key)
				sb.WriteString(headers[key])
			}
			sb.WriteString(s.config.AppSecret)
			headers["toa-sign"] = strings.ToUpper(fmt.Sprintf("%x", md5.Sum([]byte(sb.String()))))
			resp, err = httpClient.
				SetOutputDirectory(dir).
				R().
				SetHeaders(headers).
				SetOutput(filename).
				Get(pl.ImageUrl.String)
			if err != nil {
				results[i].PreviewList[j].ImageDownloadError = null.StringFrom(err.Error())
			} else {
				if resp.IsError() {
					results[i].PreviewList[j].ImageDownloadError = null.StringFrom(resp.String())
				} else if resp.IsSuccess() {
					results[i].PreviewList[j].ImageDownloadUrl = null.StringFrom(urlJoin(s.config.StaticFileServer, path.Join(dir, filename)))
				} else {
					results[i].PreviewList[j].ImageDownloadError = null.StringFrom(resp.String())
				}
			}
		}
	}

	return results, nil
}

// customizationTextKey 定制文字的区域和原文，用于匹配预览项
type customizationTextKey struct {
	region string
	text   string
}

// customizationFonts 仅提取能够唯一对应到预览项的文字字体
func customizationFonts(data entity.CustomizedData, previews []entity.SemiOrderCustomizationInformationPreview) map[customizationTextKey]*gci.Font {
	var parsed struct {
		Surfaces []struct {
			Regions []struct {
				Elements []struct {
					Type  int                        `json:"type"`
					Index *int                       `json:"r_index"`
					Text  string                     `json:"text"`
					Font  *entity.CustomizedTextFont `json:"font"`
				} `json:"elements"`
			} `json:"regions"`
		} `json:"surfaces"`
	}
	fonts := make(map[customizationTextKey]*gci.Font)
	if json.Unmarshal([]byte(data), &parsed) != nil {
		return fonts
	}
	counts := make(map[customizationTextKey]int)
	for _, surface := range parsed.Surfaces {
		for _, region := range surface.Regions {
			for _, element := range region.Elements {
				if element.Type != 2 || element.Index == nil {
					continue
				}
				key := customizationTextKey{region: strconv.Itoa(*element.Index), text: element.Text}
				counts[key]++
				if element.Font != nil && element.Font.Name != "" {
					fonts[key] = &gci.Font{Name: element.Font.Name, URL: element.Font.URL}
				}
			}
		}
	}
	previewCounts := make(map[customizationTextKey]int)
	for _, preview := range previews {
		if preview.PreviewType == 4 && preview.CustomizedAreaId.Valid && preview.CustomizedText.Valid {
			previewCounts[customizationTextKey{region: preview.CustomizedAreaId.String, text: preview.CustomizedText.String}]++
		}
	}
	for key := range fonts {
		if counts[key] != 1 || previewCounts[key] != 1 {
			delete(fonts, key)
		}
	}
	return fonts
}

// NormalizedCustomizationInformation 半托订单定制信息（规范化后的）查询
// https://partner.temu.com/documentation?menu_code=fb16b05f7a904765aac4af3a24b87d4a&sub_menu_code=e8f86a2f5241441e9b095bf309d04dce
// 注意：orderNumbers 为子单号
func (s semiOrderService) NormalizedCustomizationInformation(ctx context.Context, orderNumbers ...string) ([]gci.GoodsCustomizedInformation, error) {
	if err := validateCustomizationInformationOrderNumbers(orderNumbers); err != nil {
		return nil, err
	}

	var result = struct {
		normal.Response
		Result []entity.SemiOrderCustomizationInformation `json:"result"`
	}{}
	resp, err := s.httpClient.
		R().
		SetContext(ctx).
		SetBody(map[string][]string{"orderSnList": orderNumbers}).
		SetResult(&result).
		Post("bg.order.customization.get")
	if err = recheckError(resp, result.Response, err); err != nil {
		return nil, err
	}

	results := result.Result
	if len(results) == 0 {
		return nil, errors.New("未查询到定制信息")
	}

	ciList := make([]gci.GoodsCustomizedInformation, len(results))
	for i, res := range results {
		ci := gci.NewGoodsCustomizedInformation(res.OrderSn)
		ci.SetRawData(res)
		fonts := customizationFonts(res.CustomizedData, res.PreviewList)
		for _, archive := range res.CustomizedSvgList {
			file, downloadErr := archive.CompressedFileUrl.Decode(s.config)
			entry := gci.Archive{Filename: file.Filename}
			if downloadErr != nil || len(file.Content) == 0 {
				entry.Error = "定制文件下载失败"
			} else {
				entry.Base64 = base64.StdEncoding.EncodeToString(file.Content)
			}
			ci.Archives = append(ci.Archives, entry)
		}
		surface := gci.NewSurface()
		if res.CustomizedType == 1 && res.CustomizedText.Valid {
			region := gci.NewRegion()
			if strings.TrimSpace(res.CustomizedText.String) == "" {
				region.SetError("定制信息内容为空")
			} else {
				region.AddText(gci.Text{Value: res.CustomizedText.String})
			}
			surface.AddRegion(region)
		}
		for _, v := range res.PreviewList {
			region := gci.NewRegion()
			region.Name = v.CustomizedAreaId
			var img gci.Image
			switch v.PreviewType {
			case 1: // 预览图
				surface.Name = v.CustomizedAreaId
				if v.ImageUrl.Valid {
					if img, err = gci.NewImage(v.ImageUrl.String, true); err == nil {
						img.Label = v.CustomizedAreaId
						surface.SetPreviewImage(img)
					} else {
						region.SetError(err)
					}
				} else {
					region.SetError("预览图片地址为空")
				}
				continue
			case 3: // 用户上传的定制图片
				region.Name = v.CustomizedAreaId
				if v.ImageUrl.Valid {
					if img, err = gci.NewImage(v.ImageUrl.String, true); err == nil {
						img.Label = v.CustomizedAreaId
						region.AddImage(img)
					} else {
						region.SetError(err)
					}
				} else {
					region.SetError("用户上传图片地址为空")
				}
			case 4: // 用户定制的文本
				if v.CustomizedText.Valid && strings.TrimSpace(v.CustomizedText.String) != "" {
					region.AddText(gci.Text{Label: v.CustomizedAreaId.ValueOrZero(), Value: v.CustomizedText.String, Font: fonts[customizationTextKey{region: v.CustomizedAreaId.ValueOrZero(), text: v.CustomizedText.String}]})
				} else {
					region.SetError("定制信息内容为空")
				}
			default:
				continue
			}
			surface.AddRegion(region)
		}
		ci.AddSurface(surface)
		ciList[i] = ci
	}

	keys := []string{
		"toa-access-token",
		"toa-app-key",
		"toa-random",
		"toa-timestamp",
	}
	dir := "./static_files/temu/semi/images"
	sb := strings.Builder{}
	headers := map[string]string{
		"toa-app-key":      s.config.AppKey,
		"toa-access-token": s.config.AccessToken,
	}
	timeout := time.Duration(s.config.Timeout) * time.Second
	httpClient := resty.New().
		SetHeaders(map[string]string{
			"Content-Type": "application/json",
			"User-Agent":   UserAgent,
		}).
		SetAllowGetMethodPayload(true).
		SetTimeout(timeout).
		SetTransport(&http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !s.config.VerifySSL},
			DialContext: (&net.Dialer{
				Timeout: timeout,
			}).DialContext,
		})
	if s.config.ProxyURL != "" {
		httpClient.SetProxy(s.config.ProxyURL)
	}
	httplog.Configure(httpClient, s.config)
	if s.debug {
		httpClient.EnableTrace()
	}
	for i, ci := range ciList {
		for j, surface := range ci.Surfaces {
			if surface.PreviewImage != nil && surface.PreviewImage.Redownload {
				var parsedURL *url.URL
				parsedURL, err = url.Parse(surface.PreviewImage.RawUrl)
				if err != nil {
					ciList[i].Surfaces[j].PreviewImage.SetError(err.Error())
					continue
				}
				filename := strings.ToLower(filepath.Base(parsedURL.Path))
				if filename == "" {
					ciList[i].Surfaces[j].PreviewImage.SetError("无法获取文件名")
				} else {
					savePath := filepath.Join(dir, filename)
					if filex.Exists(savePath) && setCustomizationImageBase64FromFile(ciList[i].Surfaces[j].PreviewImage, savePath) {
						ciList[i].Surfaces[j].PreviewImage.SetUrl(urlJoin(s.config.StaticFileServer, savePath))
					} else {
						headers["toa-random"] = randx.Letter(32, true)
						headers["toa-timestamp"] = strconv.FormatInt(time.Now().Unix(), 10)
						sb.Reset()
						sb.WriteString(s.config.AppSecret)
						for _, key := range keys {
							sb.WriteString(key)
							sb.WriteString(headers[key])
						}
						sb.WriteString(s.config.AppSecret)
						headers["toa-sign"] = strings.ToUpper(fmt.Sprintf("%x", md5.Sum([]byte(sb.String()))))
						resp, err = httpClient.R().SetContext(ctx).SetHeaders(headers).Get(surface.PreviewImage.RawUrl)
						if err != nil {
							ciList[i].Surfaces[j].PreviewImage.SetError(err.Error())
						} else {
							if resp.IsError() {
								ciList[i].Surfaces[j].PreviewImage.SetError(customizationImageError(resp.Body(), resp.Status()).Error())
							} else if resp.IsSuccess() {
								if err = saveCustomizationImage(savePath, resp.Body()); err != nil {
									ciList[i].Surfaces[j].PreviewImage.SetError(err.Error())
								} else {
									ciList[i].Surfaces[j].PreviewImage.SetUrl(urlJoin(s.config.StaticFileServer, path.Join(dir, filename)))
									setCustomizationImageBase64(ciList[i].Surfaces[j].PreviewImage, resp.Body())
								}
							} else {
								ciList[i].Surfaces[j].PreviewImage.SetError(resp.Status())
							}
						}
					}
				}
			}
			for k, region := range surface.Regions {
				for kk, img := range region.Images {
					if img.RawUrl != "" && img.Redownload {
						var parsedURL *url.URL
						parsedURL, err = url.Parse(img.RawUrl)
						if err != nil {
							ciList[i].Surfaces[j].Regions[k].Images[kk].SetError(err.Error())
							continue
						}
						filename := strings.ToLower(filepath.Base(parsedURL.Path))
						if filename == "" {
							ciList[i].Surfaces[j].Regions[k].Images[kk].SetError("无法获取文件名")
						}
						savePath := filepath.Join(dir, filename)
						if filex.Exists(savePath) && setCustomizationImageBase64FromFile(&ciList[i].Surfaces[j].Regions[k].Images[kk], savePath) {
							ciList[i].Surfaces[j].Regions[k].Images[kk].SetUrl(urlJoin(s.config.StaticFileServer, savePath))
							continue
						}

						headers["toa-random"] = randx.Letter(32, true)
						headers["toa-timestamp"] = strconv.FormatInt(time.Now().Unix(), 10)
						sb.Reset()
						sb.WriteString(s.config.AppSecret)
						for _, key := range keys {
							sb.WriteString(key)
							sb.WriteString(headers[key])
						}
						sb.WriteString(s.config.AppSecret)
						headers["toa-sign"] = strings.ToUpper(fmt.Sprintf("%x", md5.Sum([]byte(sb.String()))))
						resp, err = httpClient.R().SetContext(ctx).SetHeaders(headers).Get(img.RawUrl)
						if err != nil {
							ciList[i].Surfaces[j].Regions[k].Images[kk].SetError(err.Error())
						} else {
							if resp.IsError() {
								ciList[i].Surfaces[j].Regions[k].Images[kk].SetError(customizationImageError(resp.Body(), resp.Status()).Error())
							} else if resp.IsSuccess() {
								if err = saveCustomizationImage(savePath, resp.Body()); err != nil {
									ciList[i].Surfaces[j].Regions[k].Images[kk].SetError(err.Error())
								} else {
									ciList[i].Surfaces[j].Regions[k].Images[kk].SetUrl(urlJoin(s.config.StaticFileServer, path.Join(dir, filename)))
									setCustomizationImageBase64(&ciList[i].Surfaces[j].Regions[k].Images[kk], resp.Body())
								}
							} else {
								ciList[i].Surfaces[j].Regions[k].Images[kk].SetError(resp.Status())
							}
						}
					}
				}
			}
		}
	}

	return ciList, nil
}

// setCustomizationImageBase64FromFile 从已有图片文件读取 Base64
func setCustomizationImageBase64FromFile(image *gci.Image, filename string) bool {
	content, err := os.ReadFile(filename)
	if err != nil {
		return false
	}
	if !strings.HasPrefix(http.DetectContentType(content), "image/") {
		return false
	}
	setCustomizationImageBase64(image, content)
	return true
}

// setCustomizationImageBase64 将图片内容写入规范化图片的 Base64 字段
func setCustomizationImageBase64(image *gci.Image, content []byte) {
	mimeType := http.DetectContentType(content)
	if !strings.HasPrefix(mimeType, "image/") {
		image.SetError("图片内容无效")
		return
	}
	image.SetBase64("data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(content))
}

// saveCustomizationImage 保存下载成功的定制图片
func saveCustomizationImage(filename string, content []byte) error {
	if !strings.HasPrefix(http.DetectContentType(content), "image/") {
		return customizationImageError(content, "Temu 返回的内容不是有效图片")
	}
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		return err
	}
	return os.WriteFile(filename, content, 0644)
}

// customizationImageError 解析定制图片下载失败原因
func customizationImageError(content []byte, fallback string) error {
	var response struct {
		ErrorMessage string `json:"error_msg"`
	}
	if json.Unmarshal(content, &response) == nil && response.ErrorMessage == "NOT_IN_IP_WHITE_LIST" {
		return errors.New("TEMU_IMAGE_IP_NOT_ALLOWED")
	}
	return errors.New(fallback)
}
