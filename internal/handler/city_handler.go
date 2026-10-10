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
}

func (h *CityHandler) Get(ctx *gin.Context) {
	result, err := h.service.Get(ctx)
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

	result, err := h.service.GetByID(ctx, param.ID)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.OK(ctx, result)
}
