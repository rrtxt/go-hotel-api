package handler

import (
	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/response"
	"rrtxt/go-hotel-api/internal/service"

	"github.com/gin-gonic/gin"
)

type HotelHandler struct {
	service service.HotelService
}

func NewHotelHandler(service service.HotelService) HotelHandler {
	return HotelHandler{service: service}
}

func (h *HotelHandler) RegisterRoutes(rg *gin.RouterGroup) {
	routes := rg.Group("hotels")
	routes.GET("", h.Get)
	routes.GET(":id", h.GetByID)
	routes.POST("", h.Create)
	routes.PUT(":id", h.Update)
	routes.DELETE(":id", h.Delete)
}

func (h *HotelHandler) Get(ctx *gin.Context) {
	var query models.ListHotelsQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, total, err := h.service.Get(ctx.Request.Context(), query)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.Paginated(ctx, result, response.NewMeta(query.Page, query.Limit, total))
}

func (h *HotelHandler) GetByID(ctx *gin.Context) {
	var param models.HotelIDParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, err := h.service.GetByID(ctx.Request.Context(), param.ID)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.OK(ctx, result)
}

func (h *HotelHandler) Create(ctx *gin.Context) {
	var req models.CreateHotelRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, err := h.service.Create(ctx.Request.Context(), req)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.Created(ctx, result)
}

func (h *HotelHandler) Update(ctx *gin.Context) {
	var param models.HotelIDParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	var req models.UpdateHotelRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, err := h.service.Update(ctx.Request.Context(), param.ID, req)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.OK(ctx, result)
}

func (h *HotelHandler) Delete(ctx *gin.Context) {
	var param models.HotelIDParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	if err := h.service.Delete(ctx.Request.Context(), param.ID); err != nil {
		response.Error(ctx, err)
		return
	}

	response.NoContent(ctx)
}
