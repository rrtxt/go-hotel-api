package main

import (
	"log"

	"rrtxt/go-hotel-api/internal/config"

	"github.com/gin-gonic/gin"
)

func main() {
	conf := config.InitConfig()

	db, err := config.Connect(*conf.DB)
	if err != nil {
		log.Fatal("Failed connect to database: ", err)
	}

	router := gin.Default()
	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "Hello world",
		})
	})

	router.Run()
}
