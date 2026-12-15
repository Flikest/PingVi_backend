package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"github.com/Flikest/PingVi_backend/internal/database/postgres"
	"github.com/Flikest/PingVi_backend/internal/delivery/dto"
	rabbitmq "github.com/Flikest/PingVi_backend/internal/rabbit_mq"
	"github.com/Flikest/PingVi_backend/internal/repository"
	"github.com/Flikest/PingVi_backend/pkg/logger"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	rkboot "github.com/rookie-ninja/rk-boot/v2"
	"google.golang.org/api/option"
)

const fcmBatchLimit = 500

func main() {
	env := flag.String("env", "local", "environment variable")
	flag.Parse()

	log := logger.NewLogger(*env)
	boot := rkboot.NewBoot(rkboot.WithBootConfigPath("./configs/notifications/notifications.yaml", nil))
	ctx := context.Background()

	if err := godotenv.Load("./notify.local.env"); err != nil {
		panic("Failed to load enviroment 😭😭😭")
	}

	opt := option.WithAuthCredentialsFile(option.ServiceAccount, "service-account.json")

	app, err := firebase.NewApp(ctx, nil, opt)
	if err != nil {
		log.Error("ошибка инициализации Firebase", "error", err)
		os.Exit(1)
	}

	msgClient, err := app.Messaging(ctx)
	if err != nil {
		log.Error("ошибка создания клиента messaging", "error", err)
		os.Exit(1)
	}

	amqpClient, err := rabbitmq.NewClient(os.Getenv("AMQP_CONNECTING_PATH"))
	if err != nil {
		fmt.Println(err)
		panic("error with creating amqp client")
	}

	consumer, err := rabbitmq.NewConsumer(amqpClient, "push_message", "push-worker")
	if err != nil {
		panic("error with creating consumer rabbitmq")
	}

	db := postgres.MustPostgresDBOpen(&postgres.PostgresConig{
		Ctx:      ctx,
		ConnPath: os.Getenv("POSTGRES_CONNECTION_PATH"),
	})

	repositoryNotify := repository.NewRepositoryNotificaton(&repository.RepositoryNotifications{
		Log: log,
		DB:  db,
	})

	err = consumer.Start(ctx, func(ctx context.Context, rawBody []byte) error {
		var event dto.NotifyEvent
		if err := json.Unmarshal(rawBody, &event); err != nil {
			log.Error("failed to unmarshal notify event", "error", err)
			return err
		}

		switch event.Event {
		case "add_token":
			var pushToken dto.PushToken
			if err := json.Unmarshal(event.Body, &pushToken); err != nil {
				log.Error("failed to unmarshal push token", "error", err)
				return err
			}

			if err := repositoryNotify.UpsertToken(ctx, pushToken); err != nil {
				log.Error("error with upsert notify token", "error", err)
				return err
			}

		case "send":
			var payload dto.Body
			if err := json.Unmarshal(event.Body, &payload); err != nil {
				log.Error("failed to unmarshal send body", "error", err)
				return err
			}

			var tokens []string
			for _, rawUID := range event.UserIds {
				if rawUID == payload.SenderID {
					continue
				}

				userID, err := uuid.Parse(rawUID)
				if err != nil {
					log.Warn("invalid recipient user id", "user_id", rawUID, "error", err)
					continue
				}

				pushTokens, err := repositoryNotify.GetTokens(ctx, userID)
				if err != nil {
					log.Error("failed to get tokens for user", "user_id", rawUID, "error", err)
					continue
				}

				for _, t := range pushTokens {
					if t.Token != "" {
						tokens = append(tokens, t.Token)
					}
				}
			}

			if len(tokens) == 0 {
				return nil
			}

			dataPayload := map[string]string{
				"chat_id":       payload.ChatID,
				"chat_title":    payload.ChatTitle,
				"is_group":      fmt.Sprintf("%t", payload.IsGroup),
				"sender_id":     payload.SenderID,
				"sender_name":   payload.SenderName,
				"sender_avatar": payload.SenderAvatar,
				"chat_avatar":   payload.ChatAvatar,
				"text":          payload.Text,
			}

			for i := 0; i < len(tokens); i += fcmBatchLimit {
				end := i + fcmBatchLimit
				if end > len(tokens) {
					end = len(tokens)
				}
				batchTokens := tokens[i:end]

				pushMessage := &messaging.MulticastMessage{
					Tokens: batchTokens,
					Data:   dataPayload,
					Android: &messaging.AndroidConfig{
						Priority: "high",
					},
					APNS: &messaging.APNSConfig{
						Headers: map[string]string{
							"apns-priority":  "10",
							"apns-push-type": "alert",
						},
						Payload: &messaging.APNSPayload{
							Aps: &messaging.Aps{
								MutableContent: true,
							},
						},
					},
				}

				br, err := msgClient.SendEachForMulticast(ctx, pushMessage)
				if err != nil {
					log.Error("failed to send multicast push", "error", err)
					return err
				}

				log.Info("push notifications batch sent",
					"success_count", br.SuccessCount,
					"failure_count", br.FailureCount,
				)
			}
		}

		return nil
	})
	if err != nil {
		log.Error("consumer error", "error", err)
	}

	boot.AddShutdownHookFunc("shutdown-notifications-service", func() {
		fmt.Println("shutdown notifications connects")
	})

	boot.Bootstrap(ctx)
	boot.WaitForShutdownSig(ctx)
}
