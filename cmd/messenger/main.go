package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/Flikest/PingVi_backend/internal/clients"
	"github.com/Flikest/PingVi_backend/internal/config"
	"github.com/Flikest/PingVi_backend/internal/database/redis"
	"github.com/Flikest/PingVi_backend/internal/database/scylla"
	deliverygrpc "github.com/Flikest/PingVi_backend/internal/delivery/grpc"
	deliveryhttp "github.com/Flikest/PingVi_backend/internal/delivery/http"
	rabbitmq "github.com/Flikest/PingVi_backend/internal/rabbit_mq"
	"github.com/Flikest/PingVi_backend/internal/repository"
	servicegrpc "github.com/Flikest/PingVi_backend/internal/services/grpc"
	servicehttp "github.com/Flikest/PingVi_backend/internal/services/http"
	"github.com/Flikest/PingVi_backend/pkg/logger"
	"github.com/bwmarrin/snowflake"
	"github.com/joho/godotenv"
	rkboot "github.com/rookie-ninja/rk-boot/v2"
	rkgin "github.com/rookie-ninja/rk-gin/v2/boot"
	rkgrpc "github.com/rookie-ninja/rk-grpc/v2/boot"
	"google.golang.org/grpc"
)

//	@title			PingVi messenger
//	@version		1.0
//	@description	This is PingVi messenger.
//	@termsOfService	http://swagger.io/terms/

//	@Host		localhost:8082
//	@BasePath	/v1

//	@securityDefinitions.basic	BasicAuth

// @externalDocs.description	OpenAPI
// @externalDocs.url			https://swagger.io/resources/open-api/
func main() {
	env := flag.String("env", "local", "enviroment variable")

	nodeNumber := flag.Int64("node-number", 1, "node number")

	flag.Parse()

	log := logger.NewLogger(*env)

	_, err := config.ParseConfig(log, *env, "./configs/messenger/messenger.yaml")
	if err != nil {
		panic(fmt.Errorf("not parse config: %w", err))
	}

	if err := godotenv.Load("./messenger.local.env"); err != nil {
		log.Error("error with loading enviroments: ", "error", err)
		panic("Failed to load enviroment 😭😭😭")
	}

	boot := rkboot.NewBoot(rkboot.WithBootConfigPath("./configs/messenger/messenger.yaml", nil))

	ctx := context.Background()

	amqpClient, err := rabbitmq.NewClient(os.Getenv("AMQP_CONNECTING_PATH"))
	if err != nil {
		panic("error with connect to rabbit 😭😭😭")
	}

	producer, err := rabbitmq.NewProducer(amqpClient, "push_message")

	entry := rkgin.GetGinEntry("messenger")
	grpcEntry := rkgrpc.GetGrpcEntry("messenger")

	scyllaSession := scylla.MustScyllaDBOpen()

	redisClient := redis.NewRedisCleint("6380")

	repository := repository.NewRepositoryMessenger(&repository.RepositoryMessenger{
		Log:     log,
		Session: scyllaSession,
	})

	node, err := snowflake.NewNode(*nodeNumber)
	if err != nil {
		fmt.Println(err)
		return
	}
	client, conn, err := clients.NewUserInfoClient(log)
	if err != nil {
		panic(fmt.Errorf("failed to connect to userinfo service: %w", err))
	}

	messengerHub := servicehttp.NewMessengerHub(&servicehttp.MessengerHub{
		Clients:             make(map[string]*servicehttp.Client),
		Redis:               redisClient,
		GrpcClient:          client,
		Producer:            producer,
		RepositoryMessenger: repository,
		Log:                 log,
		Node:                node,
	})

	service := servicehttp.NewMessengerService(&servicehttp.ServiceMessenger{
		Log:          log,
		Repository:   repository,
		Client:       client,
		MessengerHub: messengerHub,
	})

	messengerGrpcRepository := repository
	messengerGrpcService := servicegrpc.NewServiceMessenger(log, messengerGrpcRepository)

	grpcEntry.AddRegFuncGrpc(
		func(s *grpc.Server) {
			deliverygrpc.RegisterMessengerServer(s, messengerGrpcService, log)
		},
	)

	_ = deliveryhttp.RegisterMessengerRouter(&deliveryhttp.HandlerMessenger{
		Router:  entry.Router,
		Service: service,
	})

	boot.Bootstrap(ctx)

	boot.AddShutdownHookFunc("shotdown-messenger-service", func() {
		log.Info("shutdown messenger service")
		conn.Close()
		if redisClient != nil {
			redisClient.Close()
		}
	})

	boot.WaitForShutdownSig(ctx)
}
