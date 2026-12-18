package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"rrtxt/go-hotel-api/internal/cache"
	"rrtxt/go-hotel-api/internal/config"
	"rrtxt/go-hotel-api/internal/handler"
	"rrtxt/go-hotel-api/internal/metrics"
	"rrtxt/go-hotel-api/internal/middleware"
	"rrtxt/go-hotel-api/internal/repository"
	"rrtxt/go-hotel-api/internal/service"

	"github.com/gin-gonic/gin"
)

// How long city and hotel changes take to reach search.
const (
	cityCacheRefreshInterval  = time.Minute
	hotelCacheRefreshInterval = time.Minute
)

func main() {
	conf := config.InitConfig()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := config.Connect(*conf.DB)
	if err != nil {
		log.Fatal("Failed connect to database: ", err)
	}

	defer db.Close()

	redis := config.ConnectRedis(*conf.Redis)
	defer redis.Close()

	metrics.RegisterDB(db.DB, "hotel_api")

	gin.SetMode(conf.Server.Mode)
	router := gin.New()
	if conf.Server.Mode == gin.DebugMode {
		router.Use(gin.Logger())
	}
	router.Use(gin.Recovery(), metrics.Middleware(), middleware.Timeout(conf.Server.RequestTimeout))

	router.GET("/metrics", metrics.Handler())
	router.GET("/healthz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()

		if err := db.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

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
	cityCache := cache.NewCityCache(cityRepo)
	loadCtx, cancelLoad := context.WithTimeout(ctx, 10*time.Second)
	err = cityCache.Load(loadCtx)
	cancelLoad()
	if err != nil {
		log.Fatal("Failed to load city cache: ", err)
	}
	go cityCache.Refresh(ctx, cityCacheRefreshInterval)

	hotelCache := cache.NewHotelCache(hotelRepo)
	loadCtx, cancelLoad = context.WithTimeout(ctx, 10*time.Second)
	err = hotelCache.Load(loadCtx)
	cancelLoad()
	if err != nil {
		log.Fatal("Failed to load hotel cache: ", err)
	}
	go hotelCache.Refresh(ctx, hotelCacheRefreshInterval)

	nightPriceCache := cache.NewNightPriceCache(redis)
	searchService := service.NewSearchService(hotelRepo, cityCache, hotelCache, nightPriceCache, service.SearchLimits{
		Timeout:      conf.Server.SearchTimeout,
		MaxDBQueries: conf.Server.SearchMaxDBQueries,
		QueueTimeout: conf.Server.SearchQueueTimeout,
	})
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

	go func() {
		log.Printf("Server listening on %s (mode=%s)", server.Addr, conf.Server.Mode)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal("Server failed: ", err)
		}
	}()

	<-ctx.Done()
	stop()
	log.Print("Shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Print("Server forced to shut down: ", err)
		return
	}
	log.Print("Server stopped")
}
