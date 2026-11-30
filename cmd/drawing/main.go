package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/Flikest/PingVi_backend/internal/config"
	"github.com/Flikest/PingVi_backend/internal/database/postgres"
	deliveryhttp "github.com/Flikest/PingVi_backend/internal/delivery/http"
	"github.com/Flikest/PingVi_backend/internal/repository"
	servicehttp "github.com/Flikest/PingVi_backend/internal/services/http"
	"github.com/Flikest/PingVi_backend/pkg/logger"
	"github.com/joho/godotenv"
	rkboot "github.com/rookie-ninja/rk-boot/v2"
	rkgin "github.com/rookie-ninja/rk-gin/v2/boot"
)

func main() {
	env := flag.String("env", "local", "enviroment variable")

	log := logger.NewLogger(*env)

	_, err := config.ParseConfig(log, *env, "./configs/drawing/drawing.yaml")
	if err != nil {
		panic(fmt.Errorf("not parse config: %w", err))
	}

	if err := godotenv.Load("./drawing.local.env"); err != nil {
		log.Error("error with loading enviroments: ", "error", err)
		panic("Failed to load enviroment 😭😭😭")
	}

	boot := rkboot.NewBoot(rkboot.WithBootConfigPath("./configs/drawing/drawing.yaml", nil))

	ctx := context.Background()

	entry := rkgin.GetGinEntry("drawing")

	db := postgres.MustPostgresDBOpen(&postgres.PostgresConig{
		Ctx:      ctx,
		ConnPath: os.Getenv("POSTGRES_CONNECTION_PATH"),
	})

	repository := repository.NewReposytoryDrawing(&repository.ReposytoryDrawing{
		Log: log,
		DB:  db,
	})

	service := servicehttp.NewDrawingService(&servicehttp.ServiceDrawing{
		Log:        log,
		Repository: repository,
	})

	deliveryhttp.RegisterDrawingRouter(&deliveryhttp.HanderDrawing{
		Router:  entry.Router,
		Service: service,
	})

	boot.Bootstrap(ctx)

	boot.AddShutdownHookFunc("close-db-connection", func() {
		log.Info("Closing database connection")
		db.Close()
	})

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-ctx.Done():
		log.Info("Context cancelled")
	case sig := <-sigChan:
		log.Info("Received signal", "signal", sig)
	}

	log.Info("Shutting down application...")
	boot.WaitForShutdownSig(ctx)
	log.Info("Application stopped")
}
