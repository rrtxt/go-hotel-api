package main

import (
	"errors"
	"log"
	"net/http"

	"rrtxt/go-hotel-api/internal/config"
	"rrtxt/go-hotel-api/internal/handler"
	"rrtxt/go-hotel-api/internal/repository"
	"rrtxt/go-hotel-api/internal/service"

	"github.com/gin-gonic/gin"
)

func main() {
	conf := config.InitConfig()

	db, err := config.Connect(*conf.DB)
	if err != nil {
		log.Fatal("Failed connect to database: ", err)
	}

	gin.SetMode(conf.Server.Mode)
	router := gin.Default()

	// City
	cityRepo := repository.NewCityRepo(db)
	cityService := service.NewCityService(cityRepo)
	cityHandler := handler.NewCityHandler(cityService)
	cityHandler.RegisterRoutes(&router.RouterGroup)

	// Hotel
	hotelRepo := repository.NewHotelRepo(db)
	hotelService := service.NewHotelService(hotelRepo, cityRepo)
	hotelHandler := handler.NewHotelHandler(hotelService)
	hotelHandler.RegisterRoutes(&router.RouterGroup)

	// Hotel daily price
	hotelPriceRepo := repository.NewHotelPriceRepo(db)
	hotelPriceService := service.NewHotelPriceService(hotelPriceRepo, hotelRepo)
	hotelPriceHandler := handler.NewHotelPriceHandler(hotelPriceService)
	hotelPriceHandler.RegisterRoutes(&router.RouterGroup)

	// Search
	searchService := service.NewSearchService(hotelRepo)
	searchHandler := handler.NewSearchHandler(searchService)
	searchHandler.RegisterRoutes(&router.RouterGroup)

	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "Hello world",
		})
	})

	server := &http.Server{
		Addr:         conf.Server.Addr(),
		Handler:      router,
		ReadTimeout:  conf.Server.ReadTimeout,
		WriteTimeout: conf.Server.WriteTimeout,
		IdleTimeout:  conf.Server.IdleTimeout,
	}

	log.Printf("Server listening on %s (mode=%s)", server.Addr, conf.Server.Mode)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("Server failed: ", err)
	}
}
