package handler

import (
	"rrtxt/go-hotel-api/internal/apperror"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/response"
	"rrtxt/go-hotel-api/internal/service"

	"github.com/gin-gonic/gin"
)

type SearchHandler struct {
	service service.SearchService
}

func NewSearchHandler(service service.SearchService) SearchHandler {
	return SearchHandler{service: service}
}

func (h *SearchHandler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.GET("search", h.SearchHotels)
}

func (h *SearchHandler) SearchHotels(ctx *gin.Context) {
	var query models.SearchHotelsQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		response.Error(ctx, apperror.Validation(err))
		return
	}

	result, total, err := h.service.SearchHotels(ctx.Request.Context(), query)
	if err != nil {
		response.Error(ctx, err)
		return
	}

	response.Paginated(ctx, result, response.NewMeta(query.Page, query.Limit, total))
}
