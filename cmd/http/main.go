package main

import (
	"log"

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

	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "Hello world",
		})
	})

	router.Run()
}
