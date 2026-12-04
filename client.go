package temu

import (
	"context"
	"crypto/md5"
	"crypto/tls"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"
	validation "github.com/go-ozzo/ozzo-validation/v4"
	"github.com/go-resty/resty/v2"
	"github.com/goccy/go-json"
	"github.com/hiscaler/gox/stringx"
	restyslog "github.com/hiscaler/resty-slog"
	"github.com/hiscaler/temu-go/config"
	"github.com/hiscaler/temu-go/entity"
	"github.com/hiscaler/temu-go/internal/httplog"
	"github.com/hiscaler/temu-go/normal"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

const (
	Version   = "0.0.1"
	UserAgent = "Temu API Client-Golang/" + Version
)

const (
	devEnv  = "dev"  // 开发环境
	testEnv = "test" // 测试环境
	prodEnv = "prod" // 生产环境
)

const (
	BadRequestError              = 400     // 错误的请求
	UnauthorizedError            = 401     // 身份验证或权限错误
	NotFoundError                = 404     // 访问资源不存在
	InternalServerError          = 500     // 服务器内部错误
	MethodNotImplementedError    = 501     // 方法未实现
	SystemExceptionError         = 200000  // 系统异常
	InvalidSignError             = 7000015 // 签名无效
	NoAppKeyError                = 7000002 // 未设置 App Key
	NoAccessTokenError           = 7000003 // 未设置 Access Token
	InvalidAccessTokenError      = 7000018 // 无效的 Access Token
	AccessTokenKeyUnmatchedError = 7000006 // Access Token 和 Key 不匹配
	TypeIsNotExistsError         = 3000003 // 接口不存在
)

var ErrNotFound = validation.ErrorObject{}.SetCode("NotFound").SetMessage("数据不存在")
var ErrInvalidSign = validation.ErrorObject{}.SetCode("InvalidSign").SetMessage("无效的签名")
var ErrInvalidParameters = validation.ErrorObject{}.SetCode("InvalidParameters").SetMessage("无效的参数")

type service struct {
	debug      bool          // Is debug mode
	logger     *slog.Logger  // Logger
	config     config.Config // Config
	language   *string       // Message language
	httpClient *resty.Client // HTTP client
}

type services struct {
	PurchaseOrder        purchaseOrderService
	ShipOrder            shipOrderService
	Logistics            logisticsService
	Goods                goodsService
	Mall                 mallService
	Jit                  jitService
	SemiManaged          semiManagedService
	Local                localService
	Picture              pictureService
	BestSellerInvitation bestSellerInvitationService
	Ad                   adService
	MarketingActivity    marketingActivityService
}

type Client struct {
	language     string         // 消息语种
	Env          string         // 环境
	Debug        bool           // 是否为 Debug 模式
	Region       string         // 接口所在区域
	Logger       *slog.Logger   // Log
	Services     services       // API services
	TimeLocation *time.Location // 时区
}

// baseUrl 获取方法对应的 URL
func baseUrl(typ, region, env string, proxies config.RegionEnvUrls) string {
	// key 为 type 值，value 为对应的区域，为空表示根据 region 确定 baseUrl，
	// 不为空的情况下表示无论传入的 region 为何值，均取 value 作为 region 值去获取 baseUrl
	//
	// 注意：以下列出的 type 均为半托请求，非半托请求不要添加进来
	semiTypes := map[string]string{
		"bg.logistics.shippingservices.get":           "",
		"bg.logistics.shipment.document.get":          "",
		"bg.logistics.shipment.create":                "",
		"bg.logistics.shipment.result.get":            "",
		"bg.logistics.shipment.update":                "",
		"bg.logistics.shipment.shippingtype.update":   "",
		"bg.logistics.warehouse.list.get":             "",
		"bg.logistics.shipped.package.confirm":        "",
		"bg.order.unshipped.package.get":              "",
		"bg.order.list.v2.get":                        "",
		"bg.aftersales.parentaftersales.list.get":     "",
		"bg.aftersales.aftersales.list.get":           "",
		"temu.aftersales.parentaftersales.detail.get": "",
		"temu.aftersales.refund.issue":                "",
		"temu.aftersales.upload.returnlabel":          "",
		"temu.aftersales.returnlabel.prepare.get":     "",
		"temu.aftersales.carrier.get":                 "",
		"temu.aftersales.signature.get":               "",
		"bg.order.amount.query":                       "",
		"bg.logistics.shipment.v2.get":                entity.AmericanRegion,
		"temu.track.trackinginfo.get":                 entity.AmericanRegion,
		"bg.btg.goods.stock.quantity.get":             entity.Partner,
		"bg.btg.goods.stock.quantity.update":          entity.Partner,
		"bg.logistics.companies.get":                  "",
		"bg.order.shippinginfo.v2.get":                "",
		"bg.logistics.shipment.v2.confirm":            entity.AmericanRegion,
		"bg.order.customization.get":                  "",
		"bg.promotion.activity.candidate.goods.query": "",
		"bg.promotion.activity.query":                 "",
		"bg.arbok.open.product.cert.query":            entity.GlobalRegion,
		"bg.local.goods.cats.get":                     entity.GlobalRegion,
		"bg.open.accesstoken.info.get.global":         entity.Partner,
		"bg.marketing.activity.list.get.global":       entity.Partner,
		"bg.marketing.activity.product.get.global":    entity.Partner,
		"temu.logistics.scanform.create":              entity.AmericanRegion,
		"temu.logistics.scanform.document.get":        entity.AmericanRegion,
		"bg.local.goods.list.query":                   entity.GlobalRegion,
		"temu.local.goods.image.v2.upload":            entity.AmericanRegion,
		"temu.searchrec.ad.detail.query":              entity.AmericanRegion,
		"bg.btg.goods.stock.warehouse.list.get":       entity.Partner,
		"bg.semi.price.review.page.query.order":       entity.Partner,
		"bg.semi.price.review.confirm.order":          entity.Partner,
		"bg.semi.price.review.reject.order":           entity.Partner,
		"bg.goods.image.upload.global":                entity.Partner,
		"temu.picturecompression.get":                 entity.Partner,
		"temu.goods.add":                              entity.Partner,
		"temu.goods.list.get":                         entity.Partner,
		"temu.goods.detail.get":                       entity.Partner,
		"temu.goods.migrate":                          entity.Partner,
		"temu.goods.topselling.soldout.get":           entity.Partner,
		"temu.goods.custom.label.get":                 entity.Partner,
		"temu.goods.labelv2.get":                      entity.Partner,
		"temu.goods.edit.sensitive.attr":              entity.Partner,
		"temu.goods.update":                           entity.Partner,
		"temu.goods.edit.property":                    entity.Partner,
		"temu.logistics.template.get":                 entity.Partner,
		"bg.glo.logistics.template.get":               entity.Partner,
		"temu.goods.price.list.get":                   entity.Partner,
		"temu.jitmode.activate":                       entity.Partner,
		"bg.glo.product.search":                       entity.Partner,
		"bg.glo.goods.parentspec.get":                 entity.Partner,
		"bg.glo.goods.spec.create":                    entity.Partner,
		"bg.qtg.stock.virtualinventoryjit.get":        entity.Partner,
		"bg.qtg.stock.virtualinventoryjit.edit":       entity.Partner,
		"bg.glo.goods.brand.get":                      entity.Partner,
	}
	if v, ok := semiTypes[typ]; ok {
		if v != "" {
			region = v
		}
	} else {
		region = entity.ChinaRegion
	}

	urls := config.RegionEnvUrls{
		entity.ChinaRegion: {
			Prod: "https://openapi.kuajingmaihuo.com/openapi/router",
			Test: "https://openapi.kuajingmaihuo.com/openapi/router",
		},
		entity.AmericanRegion: {
			Prod: "https://openapi-b-us.temu.com/openapi/router",
			Test: "http://openapi-b-us.temudemo.com/openapi/router",
		},
		entity.EuropeanUnionRegion: {
			Prod: "https://openapi-b-eu.temu.com/openapi/router",
			Test: "http://openapi-b-eu.temudemo.com/openapi/router", // Exists?
		},
		entity.GlobalRegion: {
			Prod: "https://openapi-b-global.temu.com/openapi/router",
			Test: "https://openapi-b-global.temudemo.com/openapi/router", // Exists?
		},
		entity.Partner: {
			Prod: "https://openapi-b-partner.temu.com/openapi/router",
			Test: "https://openapi-b-partner.temudemo.com/openapi/router", // Exists?
		},
	}
	// 如果有设置请求代理的话，则使用代理的地址替换 Temu 平台地址
	if proxies != nil {
		for k, proxy := range proxies {
			v, ok := urls[k]
			if !ok || (v.Prod == "" && v.Test == "") {
				continue
			}

			if proxy.Prod != "" {
				v.Prod = proxy.Prod
			}
			if proxy.Test != "" {
				v.Test = proxy.Test
			}
			urls[k] = v
		}
	}

	envUrl, _ := urls[region]
	if env == prodEnv {
		return envUrl.Prod
	} else {
		return envUrl.Test
	}
}

// generate sign string
func generateSign(values map[string]any, appSecret string) map[string]any {
	delete(values, "sign")
	values["timestamp"] = time.Now().Unix()
	size := len(values)
	keys := make([]string, size)
	for k := range values {
		size--
		keys[size] = k
	}
	sort.Strings(keys)
	sb := strings.Builder{}
	sb.WriteString(appSecret)
	for _, key := range keys {
		value := strings.TrimSpace(stringx.String(values[key]))
		if value == "" {
			delete(values, key)
			continue
		}
		sb.WriteString(key)
		sb.WriteString(value)
	}
	sb.WriteString(appSecret)
	values["sign"] = strings.ToUpper(fmt.Sprintf("%x", md5.Sum([]byte(sb.String()))))
	return values
}

var loc *time.Location
var lang *string
var i18nBundle *i18n.Bundle
var i18nLocalizer *i18n.Localizer
var versionPattern = regexp.MustCompile(`.*(v[1-9]+)\.`)

//go:embed locales/*.toml
var localeFS embed.FS

func init() {
	var err error
	loc, err = time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	time.Local = loc

	i18nBundle = i18n.NewBundle(language.SimplifiedChinese)
	i18nBundle.RegisterUnmarshalFunc("toml", toml.Unmarshal)
	l := language.SimplifiedChinese.String()
	lang = &l
	_, _ = i18nBundle.LoadMessageFileFS(localeFS, fmt.Sprintf("locales/%s.toml", l))
	i18nLocalizer = i18n.NewLocalizer(i18nBundle, l)
}

type simpleResponse struct {
	Success   bool   `json:"success"`
	ErrorCode int    `json:"errorCode"`
	ErrorMsg  string `json:"errorMsg"`
}

// retry 请求是否可重试
func (r simpleResponse) retry() bool {
	return !r.Success && r.ErrorCode == 4000000 && strings.ToLower(r.ErrorMsg) == "system_exception"
}

// 默认中国区
func parseRegion(region string) string {
	region = strings.ToUpper(region)
	if !slices.Contains([]string{entity.ChinaRegion, entity.AmericanRegion, entity.EuropeanUnionRegion, entity.GlobalRegion}, region) {
		region = entity.ChinaRegion
	}
	return region
}

// getVersion 从 typ 中获取 API 版本
func getVersion(typ string) string {
	vs := versionPattern.FindStringSubmatch(typ)
	if len(vs) <= 1 {
		return "V1"
	}

	return strings.ToUpper(vs[1])
}

func NewClient(cfg config.Config) *Client {
	level := strings.ToLower(strings.TrimSpace(cfg.LogLevel))
	if level == "" && cfg.Debug {
		level = "debug"
	}
	debug := level == "debug"
	l := httplog.ScopedLogger(cfg.Logger, level, false)

	env := strings.ToLower(cfg.Env)
	if env == "" {
		env = prodEnv
	} else if env != prodEnv {
		env = testEnv
	}
	timeout := time.Duration(cfg.Timeout) * time.Second
	region := parseRegion(cfg.Region)
	client := &Client{
		language:     *lang,
		Env:          env,
		Debug:        debug,
		Region:       region,
		Logger:       l,
		TimeLocation: loc,
	}
	httpClient := resty.New().
		EnableTrace().
		SetHeaders(map[string]string{
			"Content-Type": "application/json",
			"Accept":       "application/json",
			"User-Agent":   UserAgent,
		}).
		SetAllowGetMethodPayload(true).
		SetTimeout(timeout).
		SetTransport(&http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !cfg.VerifySSL},
			DialContext: (&net.Dialer{
				Timeout: timeout,
			}).DialContext,
		}).
		OnBeforeRequest(func(c *resty.Client, request *resty.Request) error {
			values := make(map[string]any)
			if request.Body != nil {
				b, e := json.Marshal(request.Body)
				if e != nil {
					return e
				}

				e = json.Unmarshal(b, &values)
				if e != nil {
					return e
				}
			}
			values["app_key"] = cfg.AppKey
			values["access_token"] = cfg.AccessToken
			values["data_type"] = "JSON"
			values["timestamp"] = time.Now().Unix()
			typ := request.URL
			values["version"] = getVersion(typ)
			values["type"] = typ
			request.URL = ""
			request.SetBody(generateSign(values, cfg.AppSecret))
			c.SetBaseURL(baseUrl(typ, client.Region, client.Env, cfg.Proxies))
			return nil
		}).
		OnAfterResponse(func(client *resty.Client, response *resty.Response) error {
			{
				params := response.Request.Body
				endpoint := ""
				if v, ok := params.(map[string]any); ok {
					var vv any
					if vv, ok = v["type"]; ok {
						endpoint = vv.(string)
					}
				}
				args := []any{
					"endpoint", endpoint,
					"status", response.StatusCode(),
					"duration", fmt.Sprintf("%d ms", response.Time().Milliseconds()),
				}
				var result simpleResponse
				decoded := json.Unmarshal(response.Body(), &result) == nil
				if response.IsError() || (decoded && !result.Success) {
					args = append(args, "error_code", result.ErrorCode)
					l.Error("call", args...)
				} else {
					l.Info("call", args...)
				}
			}
			return nil
		}).
		OnError(func(request *resty.Request, err error) {
			reason := "request failed"
			if errors.Is(err, syscall.ECONNREFUSED) {
				reason = "connection refused"
			} else if errors.Is(err, context.DeadlineExceeded) {
				reason = "deadline exceeded"
			} else if errors.Is(err, context.Canceled) {
				reason = "request canceled"
			}
			l.Error("transport error", "reason", reason, "error_type", fmt.Sprintf("%T", err))
		}).
		SetRetryCount(3).
		SetRetryWaitTime(time.Duration(500) * time.Millisecond).
		SetRetryMaxWaitTime(time.Duration(1) * time.Second).
		AddRetryCondition(func(response *resty.Response, err error) bool {
			if response == nil {
				return false
			}

			retry := response.StatusCode() == http.StatusTooManyRequests
			if !retry {
				var r simpleResponse
				retry = json.Unmarshal(response.Body(), &r) == nil && r.retry()
			}
			if retry {
				body := response.Request.Body
				endpoint := ""
				if body != nil {
					var values map[string]any
					var b []byte
					var e error
					if b, e = json.Marshal(body); e == nil {
						if e = json.Unmarshal(b, &values); e == nil {
							if v, ok := values["type"]; ok {
								endpoint = v.(string)
							}
							response.Request.SetBody(generateSign(values, cfg.AppSecret))
						}
					}
					retry = e == nil
				}
				if retry {
					args := []any{
						"endpoint", endpoint,
						"status", response.StatusCode(),
					}
					l.Warn("retry", args...)
				}
			}
			return retry
		}).
		SetRetryAfter(func(client *resty.Client, response *resty.Response) (time.Duration, error) {
			var milliseconds int64 = 0
			if response != nil {
				retry := response.StatusCode() == http.StatusTooManyRequests
				if !retry {
					var r simpleResponse
					retry = json.Unmarshal(response.Body(), &r) == nil && r.retry()
				}
				if retry {
					milliseconds = 1000 - time.Now().UnixMilli()%1000 // 最多等待下一秒钟到目前的毫秒数
				}
			}
			if milliseconds == 0 {
				return 0, nil
			}
			l.Debug("retry", "waiting", milliseconds)
			return time.Duration(milliseconds) * time.Millisecond, nil
		})
	if err := restyslog.Configure(httpClient, restyslog.Options{Logger: l, Level: level, LogMask: cfg.LogMask}); err != nil {
		// NewClient has no error return; disable HTTP debug logs if the policy is invalid.
		l.Error("invalid HTTP logging configuration", "error", err)
		httpClient.SetDebug(false).SetLogger(httplog.NewLogger(cfg))
		client.Debug = false
		debug = false
	}
	if cfg.ProxyURL != "" {
		httpClient.SetProxy(cfg.ProxyURL)
	}
	httpClient.JSONMarshal = json.Marshal
	httpClient.JSONUnmarshal = json.Unmarshal
	xService := service{
		debug:      debug,
		logger:     l,
		httpClient: httpClient,
		language:   lang,
		config:     cfg,
	}
	client.Services = services{
		PurchaseOrder: (purchaseOrderService)(xService),
		ShipOrder: shipOrderService{
			service:        xService,
			Package:        (shipOrderPackageService)(xService),
			Packing:        (shipOrderPackingService)(xService),
			ReceiveAddress: (shipOrderReceiveAddressService)(xService),
			Staging:        (shipOrderStagingService)(xService),
			Logistics:      (shipOrderLogisticsService)(xService),
		},
		Logistics: (logisticsService)(xService),
		Goods: goodsService{
			service: xService,
			Barcode: (goodsBarcodeService)(xService),
			Brand:   (goodsBrandService)(xService),
			Category: goodsCategoryService{
				service:   xService,
				Attribute: (goodsCategoryAttributeService)(xService),
			},
			Certification:       (goodsCertificationService)(xService),
			LifeCycle:           (goodsLifeCycleService)(xService),
			Sales:               (goodsSalesService)(xService),
			SizeChartClass:      (goodsSizeChartClassService)(xService),
			SizeChart:           (goodsSizeChartService)(xService),
			SizeChartSetting:    (goodsSizeChartSettingService)(xService),
			SizeChartTemplate:   (goodsSizeChartTemplateService)(xService),
			TopSelling:          (goodsTopSellingService)(xService),
			Warehouse:           (goodsWarehouseService)(xService),
			Quantity:            (goodsQuantityService)(xService),
			ParentSpecification: (goodsParentSpecificationService)(xService),
			Specification:       (goodsSpecificationService)(xService),
			Price: goodsPriceService{
				service:        xService,
				Review:         (goodsPriceReviewService)(xService),
				FullAdjustment: (goodsPriceFullAdjustmentService)(xService),
			},
		},
		Mall: mallService{
			service:         xService,
			DeliveryAddress: (mallDeliveryAddressService)(xService),
		},
		Jit: jitService{
			service:          xService,
			PresaleRule:      (jitPresaleRuleService)(xService),
			VirtualInventory: (jitVirtualInventoryService)(xService),
		},
		SemiManaged: semiManagedService{
			Order:      (semiOrderService)(xService),
			AfterSales: (semiAfterSalesService)(xService),
			OnlineOrder: semiOnlineOrderService{
				Logistics: semiOnlineOrderLogisticsService{
					ServiceProvider: (semiOnlineOrderLogisticsServiceProviderService)(xService),
					Shipment:        (semiOnlineOrderLogisticsShipmentService)(xService),
					Warehouse:       (semiOnlineOrderLogisticsWarehouseService)(xService),
				},
				Package: semiOnlineOrderPackageService{
					Unshipped: (semiOnlineOrderUnshippedPackageService)(xService),
					Shipped:   (semiOnlineOrderShippedPackageService)(xService),
				},
			},
			VirtualInventory:       (semiVirtualInventoryService)(xService),
			OrderLogisticsShipment: (semiOrderLogisticsShipmentService)(xService),
			OrderLogisticsScanForm: (semiOrderLogisticsScanFormService)(xService),
			FreightTemplate:        (semiFreightTemplateService)(xService),
			Logistics:              (semiLogisticsService)(xService),
			Ad:                     (semiAdService)(xService),
			Activity:               (semiActivityService)(xService),
		},
		Local: localService{
			Category: (localCategoryService)(xService),
			Goods: localGoodsService{
				service: xService,
				Image:   (localGoodsImageService)(xService),
			},
		},
		Picture:              (pictureService)(xService),
		BestSellerInvitation: (bestSellerInvitationService)(xService),
		Ad:                   (adService)(xService),
		MarketingActivity:    (marketingActivityService)(xService),
	}

	return client
}

func (c *Client) SetRegion(region string) *Client {
	c.Region = parseRegion(region)
	return c
}

// SetLanguage 设置返回消息语种
// 设置有误的情况下（比如语种文件不存在等）默认为英文
func (c *Client) SetLanguage(l language.Tag) *Client {
	if l == language.Chinese {
		l = language.SimplifiedChinese
	}
	langString := l.String()
	if c.language == langString {
		return c
	}

	for _, v := range []language.Tag{l, language.English} {
		_, err := i18nBundle.LoadMessageFileFS(localeFS, fmt.Sprintf("locales/%s.toml", v.String()))
		if err == nil {
			i18nLocalizer = i18n.NewLocalizer(i18nBundle, v.String())
			break
		}
		slog.Error(fmt.Sprintf(`SetLanguage("%s") error: %s`, v.String(), err.Error()), slog.String("lang", v.String()))
	}
	c.language = langString
	lang = &langString
	return c
}

func parseResponseTotal(currentPage, pageSize, total int) (n, totalPages int, isLastPage bool) {
	if currentPage == 0 {
		currentPage = 1
	}

	totalPages = (total + pageSize - 1) / pageSize
	return total, totalPages, currentPage >= totalPages
}

func invalidInput(e error) error {
	var errs validation.Errors
	if !errors.As(e, &errs) {
		return e
	}

	if len(errs) == 0 {
		return nil
	}

	fields := make([]string, 0)
	messages := make([]string, 0)
	for field := range errs {
		fields = append(fields, field)
	}
	sort.Strings(fields)

	localizeConfig := &i18n.LocalizeConfig{}
	for _, field := range fields {
		e1 := errs[field]
		if e1 == nil {
			continue
		}

		var errObj validation.ErrorObject
		if errors.As(e1, &errObj) {
			e1 = errors.New(errObj.Code())
			localizeConfig.MessageID = errObj.Code()
			localizeConfig.TemplateData = errObj.Params()
			msg, err := i18nLocalizer.Localize(localizeConfig)
			if err != nil {
				e1 = errObj
			} else {
				e1 = errors.New(msg)
			}
		} else {
			var errs1 validation.Errors
			if errors.As(e1, &errs1) {
				e1 = invalidInput(errs1)
				if e1 == nil {
					continue
				}
			}
		}

		messages = append(messages, e1.Error())
	}
	return errors.New(strings.Join(messages, "; "))
}

func recheckError(resp *resty.Response, result normal.Response, e error) error {
	if e != nil {
		if errors.Is(e, http.ErrHandlerTimeout) {
			return errorWrap(http.StatusRequestTimeout, e.Error())
		}
		return e
	}

	if resp.IsError() {
		var msg string
		if resp.Error() != nil {
			msg = resp.Error().(string)
		} else {
			msg = resp.Status()
		}
		return errorWrap(resp.StatusCode(), msg)
	}

	if !result.Success {
		return errorWrap(result.ErrorCode, result.ErrorMessage)
	}
	return nil
}

// errorWrap wrap an error, if status code is 200, return nil, otherwise return an error
func errorWrap(code int, message string) error {
	if code == http.StatusOK {
		return nil
	}

	if code == NotFoundError {
		return fmt.Errorf("%d: %w", code, ErrNotFound)
	}
	if code == InvalidSignError {
		return fmt.Errorf("%d: %w", code, ErrInvalidSign)
	}

	// message not found in translate file if err not equal nil
	msg, err := i18nLocalizer.Localize(&i18n.LocalizeConfig{
		MessageID: strconv.Itoa(code),
	})
	if err == nil {
		return fmt.Errorf("%d: %s", code, msg)
	}

	switch code {
	case BadRequestError:
		message = "请求错误"
	case UnauthorizedError:
		message = "认证失败，无法访问系统资源"
	case InternalServerError:
		message = "服务器内部错误"
	case MethodNotImplementedError:
		message = "请求方法未实现"
	case SystemExceptionError, 4000000:
		message = "Temu 平台异常，请稍后再试"
	case NoAppKeyError:
		message = "未设置 App Key"
	case NoAccessTokenError:
		message = "未设置 Access Token"
	case InvalidAccessTokenError, 7000020:
		message = "无效的 Access Token"
	case AccessTokenKeyUnmatchedError:
		message = "Access Token 和 Key 不匹配"
	case TypeIsNotExistsError:
		message = "接口不存在，请确认接口是否授权"
	case 7000016:
		message = "无效的请求地址"
	case 2000000, 2000090, 3000000:
	case 7000007, 3000034:
		message = "Access Token 已过期，请联系卖家重新授权并更新 Access Token"
	case 2000060:
		message = "店铺类型不符合预期，不允许查询或变更库存操作"
	case 4000004:
		message = "请求过于频繁，超过了当前的限制阈值"
	case 500000002:
		message = "获取预估体积失败，请稍后重试"
	case 5000003:
		message = "当前 IP 不在白名单中"
	case 7000022, 3000032:
		message = "访问令牌未获得此 API 的访问权限，请联系卖家在卖家中心授权此 API 再重新请求。"
		// https://partner-us.temu.com/documentation?menu_code=fb16b05f7a904765aac4af3a24b87d4a&sub_menu_code=0ef1cf008e144cbb987771ae3a8fd99d
	case 120016062:
		message = `当前包裹无法生成相同的扫描单。请再次请求 "temu.logistics.candidate.scanform.list.get" 接口，以获取可以生成相同扫描单的包裹编号列表`
	case 120018012:
		message = `USPS 标签在打印前需要先进行确认，可以通过 "bg.logistics.shipment.result.get" 中的 "shipLabelPrintableTime" 进行查看，或者使用 "temu.logistics.scanform.create" 创建提货单`
	case 120016053:
		message = "仅支持 USPS 物流服务，请查看包裹是否符合要求"
	case 120011001:
		message = "系统异常，请检查数据并重试"
	case 120011002:
		message = "无效的扫描单创建请求参数"
	default:
		message = strings.TrimSpace(message)
	}

	return fmt.Errorf("%d: %s", code, message)
}
