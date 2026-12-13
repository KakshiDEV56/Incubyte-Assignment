package main

import (
	"context"
	"log"

	"eventbooking/internal/config"
	"eventbooking/internal/httpapi"
	"eventbooking/internal/repository/postgres"
	"eventbooking/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	ctx := context.Background()
	store, err := postgres.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()

	svc := service.New(store.Users(), store.Events(), store.Bookings(), cfg.JWTSecret, nil)
	if err := svc.EnsureAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword, cfg.AdminName); err != nil {
		log.Fatal(err)
	}

	router := httpapi.New(svc, cfg)
	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatal(err)
	}
}
