package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/redis/go-redis/v9"
	"github.com/vaniakarlita/ay-com/backend/gateway/authpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/communitypb"
	"github.com/vaniakarlita/ay-com/backend/gateway/messagepb"
	"github.com/vaniakarlita/ay-com/backend/gateway/notificationpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/premiumpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/threadpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/userpb"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/config"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/handler"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/logger"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/middleware"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/docs"
	"github.com/joho/godotenv"
	"github.com/vaniakarlita/ay-com/backend/gateway/internal/storage"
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

	conn, err := grpc.NewClient(cfg.AuthAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("create auth client failed", "error", err)
		os.Exit(1)
	}
	defer conn.Close()

	threadConn, err := grpc.NewClient(cfg.ThreadAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("create thread client failed", "error", err)
		os.Exit(1)
	}
	defer threadConn.Close()

	userConn, err := grpc.NewClient(cfg.UserAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("create user client failed", "error", err)
		os.Exit(1)
	}
	defer userConn.Close()

	notifConn, err := grpc.NewClient(cfg.NotificationAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("create notification client failed", "error", err)
		os.Exit(1)
	}
	defer notifConn.Close()

	commConn, err := grpc.NewClient(cfg.CommunityAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("create community client failed", "error", err)
		os.Exit(1)
	}
	defer commConn.Close()

	msgConn, err := grpc.NewClient(cfg.MessageAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("create message client failed", "error", err)
		os.Exit(1)
	}
	defer msgConn.Close()

	premConn, err := grpc.NewClient(cfg.PremiumAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("create premium client failed", "error", err)
		os.Exit(1)
	}
	defer premConn.Close()

	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		if err := rdb.Ping(context.Background()).Err(); err != nil {
			log.Warn("gateway redis ping failed", "error", err)
		} else {
			log.Info("gateway connected to redis")
		}
	}

	authClient := authpb.NewAuthServiceClient(conn)
	threadClient := threadpb.NewThreadServiceClient(threadConn)
	userClient := userpb.NewUserServiceClient(userConn)
	notifClient := notificationpb.NewNotificationServiceClient(notifConn)
	communityClient := communitypb.NewCommunityServiceClient(commConn)
	messageClient := messagepb.NewMessageServiceClient(msgConn)
	premiumClient := premiumpb.NewPremiumServiceClient(premConn)

	mux := http.NewServeMux()
	authHandler := handler.NewAuthHandler(authClient, log)
	authHandler.Routes(mux)
	authHandler.SessionRoutes(mux, middleware.Auth(cfg.JWTAccessSecret))
	authHandler.RecoveryRoutes(mux)
	authHandler.GoogleRoutes(mux)
	docs.Routes(mux)
	handler.NewUploadHandler(storage.New(cfg.SupabaseURL, cfg.SupabaseKey, cfg.SupabaseBucket), log).Routes(mux)

	threadHandler := handler.NewThreadHandler(threadClient, authClient, userClient, log)
	threadHandler.Routes(mux, middleware.Auth(cfg.JWTAccessSecret))

	exploreHandler := handler.NewExploreHandler(threadClient, authClient, userClient, threadHandler, log)
	exploreHandler.Routes(mux, middleware.Auth(cfg.JWTAccessSecret))

	userHandler := handler.NewUserHandler(userClient, authClient, log)
	userHandler.Routes(mux, middleware.Auth(cfg.JWTAccessSecret))
	userHandler.SettingsRoutes(mux, middleware.Auth(cfg.JWTAccessSecret))

	adminHandler := handler.NewAdminHandler(authClient, threadClient, userClient, communityClient, premiumClient, cfg.RabbitURL, log)
	adminHandler.Routes(mux, middleware.RequireAdmin(authClient, cfg.JWTAccessSecret))

	communityHandler := handler.NewCommunityHandler(communityClient, authClient, threadClient, cfg.JWTAccessSecret, log)
	communityHandler.Routes(mux, middleware.Auth(cfg.JWTAccessSecret))

	messageHandler := handler.NewMessageHandler(messageClient, authClient, threadClient, threadHandler, rdb, cfg.AllowedOrigin, log)
	messageHandler.Routes(mux, middleware.Auth(cfg.JWTAccessSecret))

	notifHandler := handler.NewNotificationHandler(notifClient, authClient, userClient, threadClient, rdb, log)
	notifHandler.Routes(mux, middleware.Auth(cfg.JWTAccessSecret))

	premiumHandler := handler.NewPremiumHandler(premiumClient, log)
	premiumHandler.Routes(mux, middleware.Auth(cfg.JWTAccessSecret))

	aiHandler := handler.NewAIHandler(cfg.AIServiceURL, cfg.AIInternalSecret, threadClient, communityClient, threadHandler, log)
	aiHandler.Routes(mux, middleware.Auth(cfg.JWTAccessSecret))

	topMux := http.NewServeMux()
	premiumHandler.WebhookRoute(topMux)
	aiHandler.InternalRoutes(topMux)
	topMux.Handle("/", middleware.CORS(cfg.AllowedOrigin)(mux))

	var root http.Handler = topMux
	root = middleware.Logging(log)(root)
	root = middleware.Recover(log)(root)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Info("gateway listening", "port", cfg.Port, "auth_addr", cfg.AuthAddr, "log_level", cfg.LogLevel)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Error("shutdown failed", "error", err)
	}
	log.Info("gateway stopped")
}