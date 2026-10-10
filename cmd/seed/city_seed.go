package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"rrtxt/go-hotel-api/internal/config"
	"rrtxt/go-hotel-api/internal/repository"
)

type ProvinceResponse struct {
	Data []Province `json:"data"`
}

type Province struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type CityResponse struct {
	Data []City `json:"data"`
}

type City struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

func main() {
	ProvinceAPIURL := "https://wilayah.id/api/provinces.json"
	CityAPIURL := "https://wilayah.id/api/regencies/"

	resp, err := http.Get(ProvinceAPIURL)
	if err != nil {
		log.Fatalf("Error when fetch province data: %s", err.Error())
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatalf("Error when read province data: %s", err.Error())
	}

	var provResp ProvinceResponse
	err = json.Unmarshal(body, &provResp)
	if err != nil {
		log.Fatalf("Error when unmarshal province data: %s", err.Error())
	}

	var cityData []City
	for _, province := range provResp.Data {
		cityURL := CityAPIURL + fmt.Sprintf("%s.json", province.Code)
		resp, err := http.Get(cityURL)
		if err != nil {
			log.Fatalf("Error when fetch %s city data: %s", province.Name, err.Error())
		}
		defer resp.Body.Close()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			log.Fatalf("Error when read %s city data: %s", province.Name, err.Error())
		}

		var cityResp CityResponse
		err = json.Unmarshal(body, &cityResp)
		if err != nil {
			log.Fatalf("Error when unmarshal %s city data: %s", province.Name, err.Error())
		}

		cityData = append(cityData, cityResp.Data...)
	}

	conf := config.InitConfig()

	db, err := config.Connect(*conf.DB)
	if err != nil {
		log.Fatalf("Error when connect to database: %s", err.Error())
	}
	defer db.Close()

	ctx := context.Background()
	cityRepo := repository.NewCityRepo(db)

	existing, err := cityRepo.FindAll(ctx)
	if err != nil {
		log.Fatalf("Error when fetch existing cities: %s", err.Error())
	}

	seen := make(map[string]bool, len(existing)+len(cityData))
	for _, city := range existing {
		seen[strings.ToLower(city.Name)] = true
	}

	names := make([]string, 0, len(cityData))
	for _, city := range cityData {
		name := strings.TrimSpace(city.Name)
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			continue
		}
		seen[key] = true
		names = append(names, name)
	}

	if len(names) == 0 {
		log.Printf("Fetched %d cities, all already exist. Nothing to insert.", len(cityData))
		return
	}

	inserted, err := cityRepo.BulkCreate(ctx, names)
	if err != nil {
		log.Fatalf("Error when insert cities: %s", err.Error())
	}

	log.Printf("Fetched %d cities, inserted %d, skipped %d.", len(cityData), len(inserted), len(cityData)-len(inserted))
}
