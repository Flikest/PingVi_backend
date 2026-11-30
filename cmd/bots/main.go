package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/Flikest/PingVi_backend/internal/config"
	"github.com/Flikest/PingVi_backend/internal/database/postgres"
	"github.com/Flikest/PingVi_backend/internal/database/redis"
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

	_, err := config.ParseConfig(log, *env, "./configs/bots/bots.yaml")
	if err != nil {
		panic(fmt.Errorf("not parse config: %w", err))
	}

	if err := godotenv.Load("./bots.local.env"); err != nil {
		log.Error("error with loading enviroments: ", "error", err)
		panic("Failed to load enviroment 😭😭😭")
	}

	boot := rkboot.NewBoot(rkboot.WithBootConfigPath("./configs/bots/bots.yaml", nil))

	ctx := context.Background()

	entry := rkgin.GetGinEntry("bots")

	db := postgres.MustPostgresDBOpen(&postgres.PostgresConig{
		Ctx:      ctx,
		ConnPath: os.Getenv("POSTGRES_CONNECTION_PATH"),
	})

	redisClient := redis.NewRedisCleint("6383")

	repositoryBots := repository.NewRepositoryBots(&repository.RepositoryBots{
		Log: log,
		DB:  db,
		RDB: redisClient,
	})

	botMessengerHub := servicehttp.NewBotMessengerHub(&servicehttp.BotMessengerHub{
		Messages: make(map[string]chan []servicehttp.Message),
		Answers:  make(chan []servicehttp.Message),
	})

	service := servicehttp.NewBotsService(&servicehttp.ServiceBots{
		BotMessengerHub: botMessengerHub,
		Log:             log,
		Repository:      repositoryBots,
	})

	_ = deliveryhttp.RegisterBotRouter(&deliveryhttp.HandlerBot{
		Router:  entry.Router,
		Service: service,
	})

	boot.Bootstrap(ctx)

	boot.AddShutdownHookFunc("shotdown-messenger-service", func() {
		log.Info("shutdown messenger service")
		db.Close()
		if redisClient != nil {
			redisClient.Close()
		}
	})

	boot.WaitForShutdownSig(ctx)
}
