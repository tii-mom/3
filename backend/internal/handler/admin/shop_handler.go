package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type ShopHandler struct {
	shopService *service.ShopService
}

func NewShopHandler(shopService *service.ShopService) *ShopHandler {
	return &ShopHandler{shopService: shopService}
}

type shopProductRequest struct {
	Name                  string   `json:"name"`
	Description           string   `json:"description"`
	ImageURL              string   `json:"image_url"`
	ProductType           string   `json:"product_type"`
	PriceCNYMinor         int64    `json:"price_cny_minor"`
	OriginalPriceCNYMinor int64    `json:"original_price_cny_minor"`
	PriceA9OverrideRaw    *int64   `json:"price_a9_override_raw"`
	GrantUSDAmount        string   `json:"grant_usd_amount"`
	StockQuantity         *int64   `json:"stock_quantity"`
	CommissionBPS         int      `json:"commission_bps"`
	Status                string   `json:"status"`
	SortOrder             int      `json:"sort_order"`
	FulfillmentMode       string   `json:"fulfillment_mode"`
	DeliveryFormHint      string   `json:"delivery_form_hint"`
	BadgeText             string   `json:"badge_text"`
	SpecLabel             string   `json:"spec_label"`
	Highlight             bool     `json:"highlight"`
	Category              string   `json:"category"`
	Gallery               []string `json:"gallery"`
}

type shopBannerRequest struct {
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	ImageURL   string `json:"image_url"`
	ButtonText string `json:"button_text"`
	ProductID  *int64 `json:"product_id"`
	Enabled    bool   `json:"enabled"`
	SortOrder  int    `json:"sort_order"`
}

type shopFulfillOrderRequest struct {
	FulfillmentNote string `json:"fulfillment_note"`
}

func (h *ShopHandler) ListProducts(c *gin.Context) {
	items, err := h.shopService.AdminListProducts(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}

func (h *ShopHandler) CreateProduct(c *gin.Context) {
	var req shopProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.shopService.CreateProduct(c.Request.Context(), req.toServiceInput())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *ShopHandler) UpdateProduct(c *gin.Context) {
	id, ok := parseAdminShopIDParam(c)
	if !ok {
		return
	}
	var req shopProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.shopService.UpdateProduct(c.Request.Context(), id, req.toServiceInput())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *ShopHandler) DeleteProduct(c *gin.Context) {
	id, ok := parseAdminShopIDParam(c)
	if !ok {
		return
	}
	if err := h.shopService.DeleteProduct(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "product archived"})
}

func (h *ShopHandler) ListBanners(c *gin.Context) {
	items, err := h.shopService.AdminListBanners(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}

func (h *ShopHandler) CreateBanner(c *gin.Context) {
	var req shopBannerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.shopService.CreateBanner(c.Request.Context(), req.toServiceInput())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *ShopHandler) UpdateBanner(c *gin.Context) {
	id, ok := parseAdminShopIDParam(c)
	if !ok {
		return
	}
	var req shopBannerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.shopService.UpdateBanner(c.Request.Context(), id, req.toServiceInput())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *ShopHandler) GetA9PaymentSettings(c *gin.Context) {
	settings, err := h.shopService.GetA9PaymentSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *ShopHandler) UpdateA9PaymentSettings(c *gin.Context) {
	var req service.UpdateA9PaymentSettingsInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	adminID := getAdminIDFromContext(c)
	settings, err := h.shopService.UpdateA9PaymentSettings(c.Request.Context(), adminID, req)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *ShopHandler) DeleteBanner(c *gin.Context) {
	id, ok := parseAdminShopIDParam(c)
	if !ok {
		return
	}
	if err := h.shopService.DeleteBanner(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "banner removed"})
}

func (h *ShopHandler) ListOrders(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	items, total, err := h.shopService.AdminListOrders(c.Request.Context(), page, pageSize, c.Query("keyword"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *ShopHandler) FulfillOrder(c *gin.Context) {
	id, ok := parseAdminShopIDParam(c)
	if !ok {
		return
	}
	var req shopFulfillOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	if err := h.shopService.AdminFulfillOrder(c.Request.Context(), id, req.FulfillmentNote); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "order fulfilled"})
}

func parseAdminShopIDParam(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid ID")
		return 0, false
	}
	return id, true
}

func (r shopProductRequest) toServiceInput() service.UpsertShopProductInput {
	return service.UpsertShopProductInput{
		Name:                  r.Name,
		Description:           r.Description,
		ImageURL:              r.ImageURL,
		ProductType:           r.ProductType,
		PriceCNYMinor:         r.PriceCNYMinor,
		OriginalPriceCNYMinor: r.OriginalPriceCNYMinor,
		PriceA9OverrideRaw:    r.PriceA9OverrideRaw,
		GrantUSDAmount:        r.GrantUSDAmount,
		StockQuantity:         r.StockQuantity,
		CommissionBPS:         r.CommissionBPS,
		Status:                r.Status,
		SortOrder:             r.SortOrder,
		FulfillmentMode:       r.FulfillmentMode,
		DeliveryFormHint:      r.DeliveryFormHint,
		BadgeText:             r.BadgeText,
		SpecLabel:             r.SpecLabel,
		Highlight:             r.Highlight,
		Category:              r.Category,
		Gallery:               r.Gallery,
	}
}

func (r shopBannerRequest) toServiceInput() service.UpsertShopBannerInput {
	return service.UpsertShopBannerInput{
		Title:      r.Title,
		Subtitle:   r.Subtitle,
		ImageURL:   r.ImageURL,
		ButtonText: r.ButtonText,
		ProductID:  r.ProductID,
		Enabled:    r.Enabled,
		SortOrder:  r.SortOrder,
	}
}

// ---------------------------------------------------------------------------
// 品类管理（迁移 208）：后台可自行新增 / 修改 / 停用 / 删除品类
// ---------------------------------------------------------------------------

type shopCategoryRequest struct {
	Slug      string `json:"slug"`
	Label     string `json:"label"`
	Blurb     string `json:"blurb"`
	SortOrder int    `json:"sort_order"`
	// 用指针区分「未传」与「显式传 false」：新建时不传默认启用。
	Enabled *bool `json:"enabled"`
}

func (r shopCategoryRequest) toServiceInput() service.UpsertShopCategoryInput {
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	return service.UpsertShopCategoryInput{
		Slug:      r.Slug,
		Label:     r.Label,
		Blurb:     r.Blurb,
		SortOrder: r.SortOrder,
		Enabled:   enabled,
	}
}

func (h *ShopHandler) ListCategories(c *gin.Context) {
	items, err := h.shopService.AdminListCategories(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}

func (h *ShopHandler) CreateCategory(c *gin.Context) {
	var req shopCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.shopService.CreateCategory(c.Request.Context(), req.toServiceInput())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *ShopHandler) UpdateCategory(c *gin.Context) {
	id, ok := parseAdminShopIDParam(c)
	if !ok {
		return
	}
	var req shopCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	item, err := h.shopService.UpdateCategory(c.Request.Context(), id, req.toServiceInput())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}

func (h *ShopHandler) DeleteCategory(c *gin.Context) {
	id, ok := parseAdminShopIDParam(c)
	if !ok {
		return
	}
	if err := h.shopService.DeleteCategory(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"message": "category deleted"})
}

// SetA9Reference only updates the storefront reference. Missing/null is
// rejected so that only an explicit empty string can clear the rate.
func (h *ShopHandler) SetA9Reference(c *gin.Context) {
	var req struct {
		USDTPerA9 *string `json:"usdt_per_a9"`
	}
	if c.ShouldBindJSON(&req) != nil || req.USDTPerA9 == nil {
		response.BadRequest(c, "usdt_per_a9 must be a decimal string or an empty string")
		return
	}
	ref, err := h.shopService.SetA9Reference(c.Request.Context(), *req.USDTPerA9)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, ref)
}
