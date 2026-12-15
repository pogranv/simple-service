package main

import (
	"log"
	"os"
	"strconv"

	"simple-service/internal/cache"
	"simple-service/internal/server"
)

func main() {
	cfg := loadConfig()
	var store cache.Store
	if cfg.redisAddr != "" {
		store = cache.NewRedis(cfg.redisAddr)
		log.Printf("redis %s", cfg.redisAddr)
	}
	srv := server.New(cfg.http, store)
	srv.Start()
	log.Printf("listen :%s window %d threshold %.2f", cfg.http.Port, cfg.http.Window, cfg.http.Threshold)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

type config struct {
	http      server.Config
	redisAddr string
}

func loadConfig() config {
	cfg := config{
		http: server.Config{
			Port:      "8080",
			Window:    50,
			Threshold: 2,
		},
	}
	if v := os.Getenv("PORT"); v != "" {
		cfg.http.Port = v
	}
	if v := os.Getenv("REDIS_ADDR"); v != "" {
		cfg.redisAddr = v
	}
	if v := os.Getenv("WINDOW"); v != "" {
		n, err := strconv.Atoi(v)
		if err == nil && n >= 2 {
			cfg.http.Window = n
		}
	}
	if v := os.Getenv("Z_THRESHOLD"); v != "" {
		n, err := strconv.ParseFloat(v, 64)
		if err == nil && n > 0 {
			cfg.http.Threshold = n
		}
	}
	return cfg
}
