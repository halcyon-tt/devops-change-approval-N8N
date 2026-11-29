package main

import (
	"backend/interbal/config"
	"backend/interbal/database"
	"backend/interbal/server"
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Connect Database: %v", err)
	}
	defer db.Close()
	app := server.New(ctx, cfg, db)

	log.Printf("backend running on http://localhost:%s", cfg.Port)
	if err := app.Listen(":" + cfg.Port); err != nil {
		log.Fatalf("Listen: %v", err)
	}
}
