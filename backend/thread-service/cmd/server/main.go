package main

import (
	"context"
	"log/slog"
	"net"
	"os"

	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/vaniakarlita/ay-com/backend/thread-service/communitypb"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/config"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/db"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/logger"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/notifier"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/thread-service/internal/service"
	"github.com/vaniakarlita/ay-com/backend/thread-service/threadpb"
)

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	log := logger.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(log)

	if err := cfg.Validate(); err != nil {
		log.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	ctx := context.Background()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("connected to thread postgres")

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		log.Error("listen failed", "error", err)
		os.Exit(1)
	}

	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Warn("redis ping failed, continuing without cache", "error", err)
		} else {
			log.Info("connected to redis")
		}
	}

	commConn, err := grpc.NewClient(cfg.CommunityAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Warn("failed to connect to community-service", "error", err)
	} else {
		defer commConn.Close()
	}
	var commClient communitypb.CommunityServiceClient
	if commConn != nil {
		commClient = communitypb.NewCommunityServiceClient(commConn)
	}

	repo := repository.NewThreadRepository(pool)
	notifPub := notifier.NewPublisher(cfg.RabbitURL, log)
	threadSvc := service.NewThreadService(repo, rdb, log, notifPub)
	if commClient != nil {
		threadSvc.SetCommunityClient(commClient)
	}

	server := grpc.NewServer()
	threadpb.RegisterThreadServiceServer(server, threadSvc)

	log.Info("thread-service listening", "port", cfg.GRPCPort, "log_level", cfg.LogLevel)

	if err := server.Serve(lis); err != nil {
		log.Error("grpc server stopped", "error", err)
		os.Exit(1)
	}
}
