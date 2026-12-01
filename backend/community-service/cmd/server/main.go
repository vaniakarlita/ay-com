package main

import (
	"context"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"

	"github.com/vaniakarlita/ay-com/backend/community-service/communitypb"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/config"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/db"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/logger"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/notifier"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/community-service/internal/service"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	log := logger.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("connect to community postgres failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("connected to community postgres")

	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Warn("redis ping failed, continuing without cache", "error", err)
		} else {
			log.Info("connected to redis")
		}
	}

	notifPub := notifier.NewPublisher(cfg.RabbitURL, log)
	repo := repository.NewCommunityRepository(pool)
	commSvc := service.NewCommunityService(repo, rdb, notifPub, log)

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		log.Error("listen failed", "error", err)
		os.Exit(1)
	}

	grpcServer := grpc.NewServer()
	communitypb.RegisterCommunityServiceServer(grpcServer, commSvc)

	go func() {
		log.Info("community-service gRPC listening", "port", cfg.GRPCPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Error("grpc serve failed", "error", err)
		}
	}()

	<-ctx.Done()
	grpcServer.GracefulStop()
	log.Info("community-service stopped")
}
