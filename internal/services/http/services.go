package servicehttp

import (
	"log/slog"

	pbMessenger "github.com/Flikest/PingVi_backend/gen/go/messenger"
	pbUserInfo "github.com/Flikest/PingVi_backend/gen/go/user_info"
	"github.com/Flikest/PingVi_backend/internal/infisical"
	rabbitmq "github.com/Flikest/PingVi_backend/internal/rabbit_mq"
	"github.com/Flikest/PingVi_backend/internal/repository"
)

type ServiceSSO struct {
	Log        *slog.Logger
	Repository *repository.RepositorySSO
	Client     pbMessenger.MessengerClient
	Producer   *rabbitmq.Producer
}

type ServiceMessenger struct {
	Log          *slog.Logger
	MessengerHub *MessengerHub
	Client       pbUserInfo.UserInfoClient
	Repository   *repository.RepositoryMessenger
}

type ServiceSFU struct {
	Log        *slog.Logger
	GrpcClient pbMessenger.MessengerClient
}

type ServiceFileStorage struct {
	Log        *slog.Logger
	Repository *repository.RepositoryFileStorage
}

type ServiceBots struct {
	BotMessengerHub *BotMessengerHub
	Log             *slog.Logger
	Repository      *repository.RepositoryBots
}

type ServiceWallet struct {
	Log        *slog.Logger
	Repository *repository.RepositoryWallet
	Hub        *ExchangeHub
	KMS        *infisical.KMSClient
}

type ServiceDrawing struct {
	Log        *slog.Logger
	Repository *repository.RepositoryDrawing
}

func NewSSOService(s *ServiceSSO) *ServiceSSO {
	return &ServiceSSO{
		Log:        s.Log,
		Repository: s.Repository,
		Client:     s.Client,
		Producer:   s.Producer,
	}
}

func NewMessengerService(s *ServiceMessenger) *ServiceMessenger {
	return &ServiceMessenger{
		Log:          s.Log,
		MessengerHub: s.MessengerHub,
		Repository:   s.Repository,
		Client:       s.Client,
	}
}

func NewSFUService(s *ServiceSFU) *ServiceSFU {
	return &ServiceSFU{
		Log:        s.Log,
		GrpcClient: s.GrpcClient,
	}
}

func NewFileStorageService(s *ServiceFileStorage) *ServiceFileStorage {
	return &ServiceFileStorage{
		Log:        s.Log,
		Repository: s.Repository,
	}
}

func NewBotsService(s *ServiceBots) *ServiceBots {
	return &ServiceBots{
		BotMessengerHub: s.BotMessengerHub,
		Log:             s.Log,
		Repository:      s.Repository,
	}
}

func NewWalletService(s *ServiceWallet) *ServiceWallet {
	return &ServiceWallet{
		Log:        s.Log,
		Repository: s.Repository,
		Hub:        s.Hub,
		KMS:        s.KMS,
	}
}

func NewDrawingService(s *ServiceDrawing) *ServiceDrawing {
	return &ServiceDrawing{
		Log:        s.Log,
		Repository: s.Repository,
	}
}
