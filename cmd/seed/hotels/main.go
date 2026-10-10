package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"sort"
	"strings"

	"rrtxt/go-hotel-api/internal/config"
	"rrtxt/go-hotel-api/internal/models"
	"rrtxt/go-hotel-api/internal/repository"
)

const insertChunkSize = 5000

// Share of the non-Jakarta hotels that goes to each remaining tier.
const (
	tierAShare = 0.50
	tierBShare = 0.25
)

// Weights for the Jakarta cities, matched by name suffix.
var jakartaWeights = map[string]float64{
	"Jakarta Pusat":   14,
	"Jakarta Selatan": 13,
	"Jakarta Barat":   10,
	"Jakarta Utara":   7,
	"Jakarta Timur":   6,
}

const defaultJakartaWeight = 6

// Major and tourist cities outside Jakarta, matched by exact name.
var majorCityWeights = map[string]float64{
	"Kabupaten Badung":          10,
	"Kota Surabaya":             9,
	"Kota Bandung":              9,
	"Kota Denpasar":             8,
	"Kota Yogyakarta":           7,
	"Kota Medan":                6,
	"Kabupaten Sleman":          5,
	"Kabupaten Gianyar":         5,
	"Kota Semarang":             5,
	"Kota Makassar":             5,
	"Kota Malang":               4,
	"Kota Batam":                4,
	"Kota Bogor":                4,
	"Kota Tangerang":            3,
	"Kota Bekasi":               3,
	"Kota Palembang":            3,
	"Kabupaten Manggarai Barat": 3,
	"Kota Surakarta":            3,
	"Kota Depok":                2,
	"Kota Balikpapan":           2,
}

var namePrefixes = []string{
	"Hotel", "Grand", "Griya", "Wisma", "Pondok", "Villa", "Homestay",
	"Losmen", "Guest House", "Residence", "Inn", "Resort",
}

var nameNouns = []string{
	"Melati", "Mawar", "Anggrek", "Kenanga", "Cempaka", "Kamboja", "Teratai",
	"Dahlia", "Flamboyan", "Bougenville", "Cendana", "Jati", "Beringin",
	"Cemara", "Kelapa", "Bambu", "Pinus", "Mahoni", "Waru", "Akasia",
	"Nusantara", "Garuda", "Rajawali", "Merpati", "Cendrawasih", "Kenari",
	"Merak", "Elang", "Kartika", "Bintang", "Surya", "Candra", "Purnama",
	"Pelangi", "Samudra", "Segara", "Bahari", "Tirta", "Telaga", "Danau",
	"Gunung", "Bukit", "Lembah", "Puncak", "Taman", "Sari", "Ratu", "Raja",
	"Mutiara", "Permata", "Intan", "Kencana", "Mustika", "Pusaka", "Wijaya",
	"Mandala", "Sentosa", "Harmoni", "Cahaya", "Gemilang",
}

var nameAdjectives = []string{
	"Indah", "Asri", "Permai", "Jaya", "Abadi", "Lestari", "Makmur", "Sejahtera",
	"Damai", "Nyaman", "Sejuk", "Elok", "Mulia", "Agung", "Baru", "Raya",
	"Utama", "Prima", "Mekar", "Megah", "Tenang", "Ceria", "Harapan", "Bahagia",
	"Sakti", "Murni", "Sentral", "Kencana", "Kirana", "Pratama", "Perkasa",
	"Mandiri", "Bersinar", "Cemerlang", "Gemilang", "Lumbung", "Wangi",
	"Hijau", "Biru", "Emas",
}

type tier struct {
	name       string
	cities     []models.City
	weights    []float64
	target     int
	minPerCity int
	counts     []int
}

func main() {
	total := flag.Int("total", 70000, "total number of hotels to create")
	jakarta := flag.Int("jakarta", 50000, "number of hotels in Jakarta cities, part of -total")
	seed := flag.Uint64("seed", 42, "random seed, the same seed produces the same data")
	reset := flag.Bool("reset", false, "delete all prices and hotels before seeding")
	dryRun := flag.Bool("dry-run", false, "print the allocation without inserting anything")
	flag.Parse()

	if *total <= 0 || *jakarta < 0 || *jakarta > *total {
		log.Fatalf("Invalid flags: need 0 <= -jakarta (%d) <= -total (%d) and -total > 0", *jakarta, *total)
	}

	conf := config.InitConfig()

	db, err := config.Connect(*conf.DB)
	if err != nil {
		log.Fatalf("Error when connect to database: %s", err.Error())
	}
	defer db.Close()

	ctx := context.Background()
	cityRepo := repository.NewCityRepo(db)
	hotelRepo := repository.NewHotelRepo(db)

	cities, err := cityRepo.FindAll(ctx)
	if err != nil {
		log.Fatalf("Error when fetch cities: %s", err.Error())
	}
	if len(cities) == 0 {
		log.Fatal("No cities found. Run the city seeder first: go run ./cmd/seed/cities")
	}
	sort.Slice(cities, func(i, j int) bool { return cities[i].ID < cities[j].ID })

	rng := rand.New(rand.NewPCG(*seed, *seed))

	tiers, err := buildTiers(cities, *total, *jakarta, rng)
	if err != nil {
		log.Fatal(err)
	}
	for _, t := range tiers {
		t.counts = allocate(t.target, t.weights, t.minPerCity)
	}

	printAllocation(tiers)

	if *dryRun {
		log.Print("Dry run, nothing inserted.")
		return
	}

	var hasHotels bool
	if err := db.GetContext(ctx, &hasHotels, `SELECT EXISTS (SELECT 1 FROM hotels)`); err != nil {
		log.Fatalf("Error when check existing hotels: %s", err.Error())
	}
	if hasHotels {
		if !*reset {
			log.Fatal("Hotels already exist. Re-run with -reset to delete all prices and hotels first.")
		}
		if _, err := db.ExecContext(ctx, `TRUNCATE hotel_daily_prices, hotels RESTART IDENTITY`); err != nil {
			log.Fatalf("Error when reset hotels: %s", err.Error())
		}
		log.Print("Deleted all existing prices and hotels.")
	}

	hotels := generateHotels(tiers, rng)
	rng.Shuffle(len(hotels), func(i, j int) { hotels[i], hotels[j] = hotels[j], hotels[i] })

	for start := 0; start < len(hotels); start += insertChunkSize {
		end := min(start+insertChunkSize, len(hotels))
		if _, err := hotelRepo.BulkCreate(ctx, hotels[start:end]); err != nil {
			log.Fatalf("Error when insert hotels %d-%d: %s (re-run with -reset)", start, end, err.Error())
		}
		log.Printf("Inserted %d/%d hotels", end, len(hotels))
	}

	log.Printf("Done. Seeded %d hotels across %d cities.", len(hotels), len(cities))
}

func buildTiers(cities []models.City, total, jakarta int, rng *rand.Rand) ([]*tier, error) {
	s := &tier{name: "S - Jakarta", target: jakarta}
	a := &tier{name: "A - Major cities"}
	b := &tier{name: "B - Other Kota"}
	c := &tier{name: "C - Kabupaten", minPerCity: 1}

	for _, city := range cities {
		switch {
		case strings.Contains(city.Name, "Jakarta"):
			s.cities = append(s.cities, city)
			s.weights = append(s.weights, jakartaWeight(city.Name))
		case majorCityWeights[city.Name] > 0:
			a.cities = append(a.cities, city)
			a.weights = append(a.weights, majorCityWeights[city.Name])
		case strings.HasPrefix(city.Name, "Kota "):
			b.cities = append(b.cities, city)
			b.weights = append(b.weights, 0.5+rng.Float64())
		default:
			c.cities = append(c.cities, city)
			c.weights = append(c.weights, 0.5+rng.Float64())
		}
	}

	if jakarta > 0 && len(s.cities) == 0 {
		return nil, fmt.Errorf("no Jakarta cities found for -jakarta=%d", jakarta)
	}

	rest := total - jakarta
	a.target = int(math.Round(float64(rest) * tierAShare))
	b.target = int(math.Round(float64(rest) * tierBShare))
	c.target = rest - a.target - b.target

	if c.target < len(c.cities) {
		return nil, fmt.Errorf(
			"not enough hotels for every Kabupaten to get one: tier C gets %d but has %d cities; raise -total or lower -jakarta",
			c.target, len(c.cities),
		)
	}

	return []*tier{s, a, b, c}, nil
}

func jakartaWeight(name string) float64 {
	for suffix, weight := range jakartaWeights {
		if strings.HasSuffix(name, suffix) {
			return weight
		}
	}
	return defaultJakartaWeight
}

// allocate splits total across weights with the largest-remainder method, so
// the result always sums to exactly total. Every slot gets at least minEach.
func allocate(total int, weights []float64, minEach int) []int {
	counts := make([]int, len(weights))
	if len(weights) == 0 {
		return counts
	}

	for i := range counts {
		counts[i] = minEach
	}
	remaining := total - minEach*len(weights)

	var sum float64
	for _, w := range weights {
		sum += w
	}

	type remainder struct {
		index int
		frac  float64
	}
	remainders := make([]remainder, len(weights))
	assigned := 0
	for i, w := range weights {
		quota := float64(remaining) * w / sum
		whole := int(quota)
		counts[i] += whole
		assigned += whole
		remainders[i] = remainder{index: i, frac: quota - float64(whole)}
	}

	sort.SliceStable(remainders, func(i, j int) bool { return remainders[i].frac > remainders[j].frac })
	for i := 0; i < remaining-assigned; i++ {
		counts[remainders[i].index]++
	}

	return counts
}

func generateHotels(tiers []*tier, rng *rand.Rand) []models.NewHotel {
	var hotels []models.NewHotel
	for _, t := range tiers {
		for i, city := range t.cities {
			area := areaName(city.Name)
			used := make(map[string]bool, t.counts[i])
			for n := 0; n < t.counts[i]; n++ {
				name := uniqueHotelName(area, used, rng)
				hotels = append(hotels, models.NewHotel{Name: name, CityID: city.ID})
			}
		}
	}
	return hotels
}

func uniqueHotelName(area string, used map[string]bool, rng *rand.Rand) string {
	for attempt := 0; attempt < 20; attempt++ {
		name := randomHotelName(area, rng)
		if !used[name] {
			used[name] = true
			return name
		}
	}

	base := randomHotelName(area, rng)
	for i := 2; ; i++ {
		name := fmt.Sprintf("%s %d", base, i)
		if !used[name] {
			used[name] = true
			return name
		}
	}
}

func randomHotelName(area string, rng *rand.Rand) string {
	prefix := namePrefixes[rng.IntN(len(namePrefixes))]
	noun := nameNouns[rng.IntN(len(nameNouns))]
	if rng.IntN(3) == 0 {
		return fmt.Sprintf("%s %s %s", prefix, noun, area)
	}
	adjective := nameAdjectives[rng.IntN(len(nameAdjectives))]
	return fmt.Sprintf("%s %s %s %s", prefix, noun, adjective, area)
}

func areaName(cityName string) string {
	for _, prefix := range []string{"Kota Administrasi ", "Kabupaten Administrasi ", "Kota ", "Kabupaten "} {
		if strings.HasPrefix(cityName, prefix) {
			return strings.TrimPrefix(cityName, prefix)
		}
	}
	return cityName
}

func printAllocation(tiers []*tier) {
	type cityCount struct {
		name  string
		count int
	}

	var all []cityCount
	grand := 0
	log.Print("Allocation by tier:")
	for _, t := range tiers {
		sum, lo, hi := 0, math.MaxInt, 0
		for i, count := range t.counts {
			sum += count
			lo = min(lo, count)
			hi = max(hi, count)
			all = append(all, cityCount{name: t.cities[i].Name, count: count})
		}
		if len(t.counts) == 0 {
			lo = 0
		}
		grand += sum
		log.Printf("  %-18s cities=%-4d hotels=%-6d min=%-5d max=%d", t.name, len(t.cities), sum, lo, hi)
	}
	log.Printf("  %-18s cities=%-4d hotels=%d", "Total", len(all), grand)

	sort.SliceStable(all, func(i, j int) bool { return all[i].count > all[j].count })
	log.Print("Top 10 cities:")
	for _, c := range all[:min(10, len(all))] {
		log.Printf("  %-35s %d", c.name, c.count)
	}
}
