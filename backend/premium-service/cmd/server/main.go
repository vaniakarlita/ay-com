package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/vaniakarlita/ay-com/backend/premium-service/authpb"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/config"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/db"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/logger"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/notifier"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/premium-service/internal/service"
	"github.com/vaniakarlita/ay-com/backend/premium-service/premiumpb"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	log := logger.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(log)

	if err := cfg.Validate(); err != nil {
		log.Error("invalid premium-service configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("connect to premium postgres failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("connected to premium postgres")

	authConn, err := grpc.NewClient(cfg.AuthAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("create auth client failed", "error", err)
		os.Exit(1)
	}
	defer authConn.Close()
	authClient := authpb.NewAuthServiceClient(authConn)

	pub := notifier.NewPublisher(cfg.RabbitURL, log)
	repo := repository.NewPremiumRepository(pool)
	checkoutCreator := service.NewStripeCheckoutCreator(cfg.StripeSecretKey)

	svc := service.NewPremiumService(
		repo,
		authClient,
		checkoutCreator,
		pub,
		cfg.EncryptionKey,
		cfg.StripeWebhookSecret,
		cfg.SupabaseURL,
		cfg.SupabaseBucket,
		cfg.MonthlyPriceID,
		cfg.YearlyPriceID,
		log,
	)

	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				syncCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				if err := svc.RunExpiryAndSync(syncCtx); err != nil {
					log.Warn("premium expiry/sync job failed", "error", err)
				}
				cancel()
			}
		}
	}()

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		log.Error("listen failed", "error", err)
		os.Exit(1)
	}

	grpcServer := grpc.NewServer()
	premiumpb.RegisterPremiumServiceServer(grpcServer, svc)

	go func() {
		log.Info("premium-service gRPC listening", "port", cfg.GRPCPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Error("grpc serve failed", "error", err)
		}
	}()

	<-ctx.Done()
	grpcServer.GracefulStop()
	log.Info("premium-service stopped")
}
