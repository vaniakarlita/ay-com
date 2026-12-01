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
	"google.golang.org/grpc/credentials/insecure"

	"github.com/vaniakarlita/ay-com/backend/message-service/internal/config"
	"github.com/vaniakarlita/ay-com/backend/message-service/internal/db"
	"github.com/vaniakarlita/ay-com/backend/message-service/internal/logger"
	"github.com/vaniakarlita/ay-com/backend/message-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/message-service/internal/service"
	"github.com/vaniakarlita/ay-com/backend/message-service/messagepb"
	"github.com/vaniakarlita/ay-com/backend/message-service/userpb"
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
		log.Error("connect to message postgres failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("connected to message postgres")

	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Warn("redis ping failed, continuing without pubsub", "error", err)
		} else {
			log.Info("connected to redis")
		}
	}

	userConn, err := grpc.NewClient(cfg.UserAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Warn("create user client failed", "error", err)
	} else {
		defer userConn.Close()
	}
	var userClient userpb.UserServiceClient
	if userConn != nil {
		userClient = userpb.NewUserServiceClient(userConn)
	}

	repo := repository.NewMessageRepository(pool)
	svc := service.NewMessageService(repo, rdb, userClient, cfg.SupabaseURL, cfg.SupabaseBucket, log)

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		log.Error("listen failed", "error", err)
		os.Exit(1)
	}

	grpcServer := grpc.NewServer()
	messagepb.RegisterMessageServiceServer(grpcServer, svc)

	go func() {
		log.Info("message-service gRPC listening", "port", cfg.GRPCPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Error("grpc serve failed", "error", err)
		}
	}()

	<-ctx.Done()
	grpcServer.GracefulStop()
	log.Info("message-service stopped")
}
