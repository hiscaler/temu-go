package temu

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/go-resty/resty/v2"
	"github.com/hiscaler/temu-go/entity"
	"github.com/hiscaler/temu-go/normal"
)

const SemiAfterSalesMaxUploadBytes = 20 * 1024 * 1024

// semiAfterSalesService 半托管售后查询服务
type semiAfterSalesService service

// SemiParentAfterSalesQueryParams 父售后单查询条件，时间为秒级时间戳
type SemiParentAfterSalesQueryParams struct {
	PageNo                 int      `json:"pageNo,omitempty"`
	PageSize               int      `json:"pageSize,omitempty"`
	ParentOrderSnList      []string `json:"parentOrderSnList,omitempty"`
	ParentAfterSalesSnList []string `json:"parentAfterSalesSnList,omitempty"`
	CreateAtStart          int64    `json:"createAtStart,omitempty"`
	CreateAtEnd            int64    `json:"createAtEnd,omitempty"`
	UpdateAtStart          int64    `json:"updateAtStart,omitempty"`
	UpdateAtEnd            int64    `json:"updateAtEnd,omitempty"`
	AfterSalesStatusGroup  int      `json:"afterSalesStatusGroup,omitempty"`
}

// Normalize 校验筛选条件并补充分页默认值
func (p *SemiParentAfterSalesQueryParams) Normalize() error {
	if err := normalizeAfterSalesPage(&p.PageNo, &p.PageSize); err != nil {
		return err
	}
	if err := validateAfterSalesRange(p.CreateAtStart, p.CreateAtEnd); err != nil {
		return fmt.Errorf("创建时间: %w", err)
	}
	if err := validateAfterSalesRange(p.UpdateAtStart, p.UpdateAtEnd); err != nil {
		return fmt.Errorf("更新时间: %w", err)
	}
	if p.CreateAtStart == 0 && p.UpdateAtStart == 0 {
		return fmt.Errorf("必须提供创建时间或更新时间范围")
	}
	if p.AfterSalesStatusGroup < 0 || p.AfterSalesStatusGroup > 7 {
		return fmt.Errorf("无效的售后状态分组")
	}
	if err := validateAfterSalesNumbers(p.ParentOrderSnList); err != nil {
		return err
	}
	return validateAfterSalesNumbers(p.ParentAfterSalesSnList)
}

// SemiAfterSalesQueryParams 售后明细查询条件
type SemiAfterSalesQueryParams struct {
	PageNo                 int      `json:"pageNo,omitempty"`
	PageSize               int      `json:"pageSize,omitempty"`
	ParentAfterSalesSnList []string `json:"parentAfterSalesSnList"`
}

// SemiParentAfterSalesDetailParams 父售后详情查询条件
type SemiParentAfterSalesDetailParams struct {
	ParentOrderSn      string `json:"parentOrderSn"`
	ParentAfterSalesSn string `json:"parentAfterSalesSn"`
}

const SemiAfterSalesFullRefund = 1

const (
	SemiAfterSalesOperationRefund            = 1
	SemiAfterSalesOperationUploadReturnLabel = 10
)

// SemiAfterSalesRefundParams 全额退款条件
type SemiAfterSalesRefundParams struct {
	ParentOrderSn      string `json:"parentOrderSn"`
	ParentAfterSalesSn string `json:"parentAfterSalesSn"`
	OpenApiRefundType  int    `json:"openApiRefundType"`
}

// Normalize 校验退款条件
func (p *SemiAfterSalesRefundParams) Normalize() error {
	if strings.TrimSpace(p.ParentOrderSn) == "" || strings.TrimSpace(p.ParentAfterSalesSn) == "" || p.OpenApiRefundType != SemiAfterSalesFullRefund {
		return fmt.Errorf("父订单号、父售后单号及全额退款类型不能为空")
	}
	return nil
}

// IssueRefund 提交全额退款
func (s semiAfterSalesService) IssueRefund(ctx context.Context, params SemiAfterSalesRefundParams) error {
	if err := params.Normalize(); err != nil {
		return invalidInput(err)
	}
	var result normal.Response
	resp, callErr := s.httpClient.R().SetContext(ctx).SetBody(params).SetResult(&result).Post("temu.aftersales.refund.issue")
	return recheckError(resp, result, callErr)
}

// SemiReturnLabel 退货物流信息
type SemiReturnLabel struct {
	CarrierId                 int64  `json:"carrierId"`
	TrackingNumber            string `json:"trackingNumber"`
	MallWarehouseId           string `json:"mallWarehouseId"`
	ReturnLabelUrl            string `json:"returnLabelUrl,omitempty"`
	PickUpCertificateImageUrl string `json:"pickUpCertificateImageUrl,omitempty"`
}

// SemiReturnLabelParams 上传退货面单参数
type SemiReturnLabelParams struct {
	ParentOrderSn          string            `json:"parentOrderSn"`
	ParentAfterSalesSn     string            `json:"parentAfterSalesSn"`
	ReturnLabelDTOList     []SemiReturnLabel `json:"returnLabelDTOList"`
	PickUpTimeScheduleMode int               `json:"pickUpTimeScheduleMode,omitempty"`
	StartTimestamp         int64             `json:"startTimestamp,omitempty"`
	EndTimestamp           int64             `json:"endTimestamp,omitempty"`
	LatestTimestamp        int64             `json:"latestTimestamp,omitempty"`
}

// SemiReturnLabelPreparation 退货面单准备信息
type SemiReturnLabelPreparation struct {
	UserPickUpTimezone           string                 `json:"userPickUpTimezone"`
	UserSelectedPickUpTimeList   []SemiReturnPickUpTime `json:"userSelectedPickUpTimeList"`
	AvailableReturnWarehouseList []SemiReturnWarehouse  `json:"availableReturnWarehouseList"`
	MerchantLatestPickUpTime     int64                  `json:"merchantLatestPickUpTime"`
	WarehouseRegionError         string                 `json:"warehouseRegionError,omitempty"`
}

// SemiReturnPickUpTime 买家选择的取件时间
type SemiReturnPickUpTime struct {
	StartTimestamp int64 `json:"startTimestamp"`
	EndTimestamp   int64 `json:"endTimestamp"`
}

// SemiReturnWarehouse 可用退货仓库
type SemiReturnWarehouse struct {
	WarehouseId   string `json:"warehouseId"`
	WarehouseName string `json:"warehouseName"`
	RegionId1     int    `json:"regionId1,omitempty"`
}

// SemiReturnCarrier 退货物流商
type SemiReturnCarrier struct {
	CarrierId   int64  `json:"carrierId"`
	CarrierName string `json:"carrierName"`
}

// PrepareReturnLabel 获取退货仓库及取件时间
func (s semiAfterSalesService) PrepareReturnLabel(ctx context.Context, params SemiParentAfterSalesDetailParams) (data SemiReturnLabelPreparation, err error) {
	if err = params.Normalize(); err != nil {
		return data, invalidInput(err)
	}
	var result struct {
		normal.Response
		Result SemiReturnLabelPreparation `json:"result"`
	}
	resp, callErr := s.httpClient.R().SetContext(ctx).SetBody(params).SetResult(&result).Post("temu.aftersales.returnlabel.prepare.get")
	if err = recheckError(resp, result.Response, callErr); err != nil {
		return
	}
	return result.Result, nil
}

// ReturnCarriers 根据退货仓库一级地区查询物流商
func (s semiAfterSalesService) ReturnCarriers(ctx context.Context, regionId int64) (items []SemiReturnCarrier, err error) {
	if regionId <= 0 {
		return nil, invalidInput(fmt.Errorf("退货仓库一级地区不能为空"))
	}
	var result struct {
		normal.Response
		Result struct {
			CarrierDTOList []SemiReturnCarrier `json:"carrierDTOList"`
		} `json:"result"`
	}
	resp, callErr := s.httpClient.R().SetContext(ctx).SetBody(map[string]any{"returnWarehouseRegionId1": regionId}).SetResult(&result).Post("temu.aftersales.carrier.get")
	if err = recheckError(resp, result.Response, callErr); err != nil {
		return
	}
	return result.Result.CarrierDTOList, nil
}

// ReturnUploadSignature 获取售后文件上传签名
func (s semiAfterSalesService) ReturnUploadSignature(ctx context.Context) (signature string, err error) {
	var result struct {
		normal.Response
		Result struct {
			Signature string `json:"signature"`
		} `json:"result"`
	}
	resp, callErr := s.httpClient.R().SetContext(ctx).SetResult(&result).Post("temu.aftersales.signature.get")
	if err = recheckError(resp, result.Response, callErr); err != nil {
		return
	}
	if strings.TrimSpace(result.Result.Signature) == "" {
		return "", fmt.Errorf("平台未返回上传签名")
	}
	return result.Result.Signature, nil
}

// UploadReturnFile 将面单或取件凭证上传到 Temu 文件接口
func (s semiAfterSalesService) UploadReturnFile(ctx context.Context, filename string, content []byte) (string, error) {
	filename = filepath.Base(strings.TrimSpace(filename))
	if filename == "." || filename == "" || len(content) == 0 || len(content) > SemiAfterSalesMaxUploadBytes {
		return "", invalidInput(fmt.Errorf("文件不能为空且不能超过 20 MB"))
	}
	signature, err := s.ReturnUploadSignature(ctx)
	if err != nil {
		return "", err
	}
	env := strings.ToLower(s.config.Env)
	if env == "" {
		env = prodEnv
	} else if env != prodEnv {
		env = testEnv
	}
	u, err := url.Parse(baseUrl("temu.aftersales.signature.get", parseRegion(s.config.Region), env, s.config.Proxies))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return "", fmt.Errorf("无效的 Temu 上传地址")
	}
	u.Path = "/api/galerie/general_file"
	u.RawQuery = ""
	u.Fragment = ""
	httpClient := *s.httpClient.GetClient()
	httpClient.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	client := resty.NewWithClient(&httpClient)
	var result struct {
		URL       string `json:"url"`
		ErrorCode int    `json:"error_code"`
		ErrorMsg  string `json:"error_msg"`
	}
	resp, err := client.R().SetContext(ctx).SetFormData(map[string]string{"sign": signature}).SetFileReader("file", filename, bytes.NewReader(content)).SetResult(&result).Post(u.String())
	if err != nil {
		return "", err
	}
	if resp.IsError() || resp.StatusCode() < 200 || resp.StatusCode() >= 300 || result.ErrorCode != 0 || strings.TrimSpace(result.URL) == "" {
		return "", fmt.Errorf("Temu 文件上传失败 (HTTP %d, code %d): %s", resp.StatusCode(), result.ErrorCode, result.ErrorMsg)
	}
	return result.URL, nil
}

// Normalize 校验退货面单参数
func (p *SemiReturnLabelParams) Normalize() error {
	if strings.TrimSpace(p.ParentOrderSn) == "" || strings.TrimSpace(p.ParentAfterSalesSn) == "" || len(p.ReturnLabelDTOList) == 0 {
		return fmt.Errorf("父订单号、父售后单号和退货面单不能为空")
	}
	if p.PickUpTimeScheduleMode < 0 || p.PickUpTimeScheduleMode > 3 {
		return fmt.Errorf("无效的上门取件时间模式")
	}
	if (p.PickUpTimeScheduleMode == 1 || p.PickUpTimeScheduleMode == 2) && (p.StartTimestamp <= 0 || p.EndTimestamp <= p.StartTimestamp) {
		return fmt.Errorf("无效的取件时间范围")
	}
	if p.PickUpTimeScheduleMode == 3 && p.LatestTimestamp <= 0 {
		return fmt.Errorf("缺少最晚取件时间")
	}
	for _, label := range p.ReturnLabelDTOList {
		if label.CarrierId <= 0 || strings.TrimSpace(label.TrackingNumber) == "" || strings.TrimSpace(label.MallWarehouseId) == "" {
			return fmt.Errorf("物流商、运单号和退货仓库不能为空")
		}
		if p.PickUpTimeScheduleMode == 0 && (strings.TrimSpace(label.ReturnLabelUrl) == "" || label.PickUpCertificateImageUrl != "") {
			return fmt.Errorf("寄送退货须提供面单且不能提供取件凭证")
		}
		if p.PickUpTimeScheduleMode != 0 && label.ReturnLabelUrl != "" {
			return fmt.Errorf("上门取件不能提供退货面单")
		}
	}
	return nil
}

// UploadReturnLabel 上传退货面单
func (s semiAfterSalesService) UploadReturnLabel(ctx context.Context, params SemiReturnLabelParams) error {
	if err := params.Normalize(); err != nil {
		return invalidInput(err)
	}
	var result normal.Response
	resp, callErr := s.httpClient.R().SetContext(ctx).SetBody(params).SetResult(&result).Post("temu.aftersales.upload.returnlabel")
	return recheckError(resp, result, callErr)
}

// Normalize 校验父订单号和父售后单号
func (p *SemiParentAfterSalesDetailParams) Normalize() error {
	if strings.TrimSpace(p.ParentOrderSn) == "" || strings.TrimSpace(p.ParentAfterSalesSn) == "" {
		return fmt.Errorf("父订单号和父售后单号不能为空")
	}
	return nil
}

// Detail 查询父售后单详情
func (s semiAfterSalesService) Detail(ctx context.Context, params SemiParentAfterSalesDetailParams) (detail entity.SemiParentAfterSalesDetail, err error) {
	if err = params.Normalize(); err != nil {
		return detail, invalidInput(err)
	}
	var result struct {
		normal.Response
		Result entity.SemiParentAfterSalesDetail `json:"result"`
	}
	resp, callErr := s.httpClient.R().SetContext(ctx).SetBody(params).SetResult(&result).Post("temu.aftersales.parentaftersales.detail.get")
	if err = recheckError(resp, result.Response, callErr); err != nil {
		return
	}
	return result.Result, nil
}

// Normalize 校验父售后单号并补充分页默认值
func (p *SemiAfterSalesQueryParams) Normalize() error {
	if err := normalizeAfterSalesPage(&p.PageNo, &p.PageSize); err != nil {
		return err
	}
	if len(p.ParentAfterSalesSnList) == 0 {
		return fmt.Errorf("父售后单号不能为空")
	}
	return validateAfterSalesNumbers(p.ParentAfterSalesSnList)
}

func normalizeAfterSalesPage(page, size *int) error {
	if *page == 0 {
		*page = 1
	}
	if *size == 0 {
		*size = 10
	}
	if *page < 1 || *size < 1 || *size > 200 {
		return fmt.Errorf("页码必须为正整数，每页数量必须在 1 至 200 之间")
	}
	return nil
}

func validateAfterSalesRange(start, end int64) error {
	if start == 0 && end == 0 {
		return nil
	}
	if start <= 0 || end <= 0 || start > end {
		return fmt.Errorf("必须同时提供有效的开始和结束时间")
	}
	return nil
}

func validateAfterSalesNumbers(numbers []string) error {
	for _, number := range numbers {
		if strings.TrimSpace(number) == "" {
			return fmt.Errorf("单号不能为空")
		}
	}
	return nil
}

// ParentQuery 查询父售后单列表
// 平台返回的总数可能是当前页记录数，因此总数和总页数返回 -1
// 满页时可能还有下一页，最终页恰好满页时需要继续查询才能确认
func (s semiAfterSalesService) ParentQuery(ctx context.Context, params SemiParentAfterSalesQueryParams) (items []entity.SemiParentAfterSales, total, totalPages int, isLastPage bool, err error) {
	if err = params.Normalize(); err != nil {
		err = invalidInput(err)
		return
	}
	var result struct {
		normal.Response
		Result struct {
			Total int                           `json:"total"`
			Data  []entity.SemiParentAfterSales `json:"data"`
		} `json:"result"`
	}
	resp, callErr := s.httpClient.R().SetContext(ctx).SetBody(params).SetResult(&result).Post("bg.aftersales.parentaftersales.list.get")
	if err = recheckError(resp, result.Response, callErr); err != nil {
		return
	}
	items = result.Result.Data
	total, totalPages, isLastPage = -1, -1, len(items) < params.PageSize
	return
}

// Query 查询售后明细列表
func (s semiAfterSalesService) Query(ctx context.Context, params SemiAfterSalesQueryParams) (items []entity.SemiAfterSales, total, totalPages int, isLastPage bool, err error) {
	if err = params.Normalize(); err != nil {
		err = invalidInput(err)
		return
	}
	var result struct {
		normal.Response
		Result struct {
			Total int                     `json:"total"`
			Data  []entity.SemiAfterSales `json:"data"`
		} `json:"result"`
	}
	resp, callErr := s.httpClient.R().SetContext(ctx).SetBody(params).SetResult(&result).Post("bg.aftersales.aftersales.list.get")
	if err = recheckError(resp, result.Response, callErr); err != nil {
		return
	}
	items = result.Result.Data
	total, totalPages, isLastPage = parseResponseTotal(params.PageNo, params.PageSize, result.Result.Total)
	return
}
