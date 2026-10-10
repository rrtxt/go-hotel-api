package handler

import (
	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/response"
	"rrtxt/go-hotel-api/internal/service"

	"github.com/gin-gonic/gin"
)

type CityHandler struct {
	service service.CityService
}

func NewCityHandler(service service.CityService) CityHandler {
	return CityHandler{service: service}
}

func (h *CityHandler) RegisterRoutes(rg *gin.RouterGroup) {
	routes := rg.Group("cities")
	routes.GET("", h.Get)
	routes.GET(":id", h.GetByID)
	routes.POST("", h.Create)
	routes.PUT(":id", h.Update)
	routes.DELETE(":id", h.Delete)
}

func (h *CityHandler) Get(ctx *gin.Context) {
	result, err := h.service.Get(ctx.Request.Context())
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.OK(ctx, result)
}

func (h *CityHandler) GetByID(ctx *gin.Context) {
	var param models.CityIDParam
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

func (h *CityHandler) Create(ctx *gin.Context) {
	var req models.CreateCityRequest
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

func (h *CityHandler) Update(ctx *gin.Context) {
	var param models.CityIDParam
	if err := ctx.ShouldBindUri(&param); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	var req models.UpdateCityRequest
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

func (h *CityHandler) Delete(ctx *gin.Context) {
	var param models.CityIDParam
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
