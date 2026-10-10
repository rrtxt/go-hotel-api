package handler

import (
	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/response"
	"rrtxt/go-hotel-api/internal/service"

	"github.com/gin-gonic/gin"
)

type HotelPriceHandler struct {
	service service.HotelPriceService
}

func NewHotelPriceHandler(service service.HotelPriceService) HotelPriceHandler {
	return HotelPriceHandler{service: service}
}

func (h *HotelPriceHandler) RegisterRoutes(rg *gin.RouterGroup) {
	routes := rg.Group("hotels/:id/prices")
	routes.GET("", h.Get)
	routes.PUT("", h.BulkUpsert)
	routes.GET(":date", h.GetByDate)
	routes.PUT(":date", h.Upsert)
	routes.DELETE(":date", h.Delete)
}

func (h *HotelPriceHandler) Get(ctx *gin.Context) {
	var param models.HotelIDParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	var query models.ListHotelPricesQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, err := h.service.Get(ctx.Request.Context(), param.ID, query)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.OK(ctx, result)
}

func (h *HotelPriceHandler) BulkUpsert(ctx *gin.Context) {
	var param models.HotelIDParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	var req models.BulkUpsertHotelPriceRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, err := h.service.BulkUpsert(ctx.Request.Context(), param.ID, req)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.OK(ctx, result)
}

func (h *HotelPriceHandler) GetByDate(ctx *gin.Context) {
	var param models.HotelPriceDateParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, err := h.service.GetByDate(ctx.Request.Context(), param.ID, param.Date)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.OK(ctx, result)
}

func (h *HotelPriceHandler) Upsert(ctx *gin.Context) {
	var param models.HotelPriceDateParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	var req models.UpsertHotelPriceRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, err := h.service.Upsert(ctx.Request.Context(), param.ID, param.Date, req)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.OK(ctx, result)
}

func (h *HotelPriceHandler) Delete(ctx *gin.Context) {
	var param models.HotelPriceDateParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	if err := h.service.Delete(ctx.Request.Context(), param.ID, param.Date); err != nil {
		response.Error(ctx, err)
		return
	}

	response.NoContent(ctx)
}
