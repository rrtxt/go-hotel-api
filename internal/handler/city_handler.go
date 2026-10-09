package handler

import (
	"net/http"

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
}

func (h *CityHandler) Get(ctx *gin.Context) {
	result, err := h.service.Get(ctx)
	if err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"error": err})
	}

	data := gin.H{"data": result}

	ctx.JSON(http.StatusOK, data)
}
