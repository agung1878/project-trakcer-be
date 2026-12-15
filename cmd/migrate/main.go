package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"project_tracker/internal/database"
	"project_tracker/migrations"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := database.Open(ctx, url)
	if err != nil {
		return fmt.Errorf("database connection failed (check DATABASE_URL and PostgreSQL availability)")
	}
	defer pool.Close()
	if err = migrations.Apply(ctx, pool); err != nil {
		return err
	}
	fmt.Println("Database migrations are up to date.")
	return nil
}
