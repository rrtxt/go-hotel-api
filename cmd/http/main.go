package main

import (
	"fmt"

	"rrtxt/go-hotel-api/internal/config"

	"github.com/gin-gonic/gin"
)

func main() {
	db := config.InitConfig()
	fmt.Println(db)
	router := gin.Default()
	router.GET("/", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"message": "Hello world",
		})
	})

	router.Run()
}
