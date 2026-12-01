package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/vaniakarlita/ay-com/backend/notification-service/authpb"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/config"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/consumer"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/db"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/logger"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/repository"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/service"
	"github.com/vaniakarlita/ay-com/backend/notification-service/internal/smtpsender"
	"github.com/vaniakarlita/ay-com/backend/notification-service/notificationpb"
	"github.com/vaniakarlita/ay-com/backend/notification-service/userpb"
)

const emailQueue = "email"
const notifQueue = "notifications"

type emailMessage struct {
	Type    string `json:"type"`
	To      string `json:"to"`
	Code    string `json:"code,omitempty"`
	Subject string `json:"subject,omitempty"`
	Body    string `json:"body,omitempty"`
}

func composeEmail(m emailMessage) (string, string, error) {
	switch m.Type {
	case "verification":
		return "Your AY.com verification code",
			fmt.Sprintf("Your verification code is %s.\r\nIt expires in 5 minutes.\r\nIf you did not create an AY.com account, you can ignore this email.", m.Code),
			nil
	case "welcome":
		return "Welcome to AY.com",
			"Your registration was successful. Your account is now active and you can sign in at any time.\r\nWelcome aboard!",
			nil
	case "report_accepted":
		sub := "Update on your report"
		if m.Subject != "" {
			sub = m.Subject
		}
		body := "Thank you for helping keep AY.com safe. Following your report, our admin team reviewed the account and took appropriate action (the reported account has been suspended).\r\n\r\nAY.com Moderation Team"
		if m.Body != "" {
			body = m.Body
		}
		return sub, body, nil
	case "account_banned":
		sub := "Important Notice: Your AY.com account has been suspended"
		if m.Subject != "" {
			sub = m.Subject
		}
		body := "Your AY.com account has been suspended due to violations of our community guidelines.\r\n\r\nAY.com Moderation Team"
		if m.Body != "" {
			body = m.Body
		}
		return sub, body, nil
	case "newsletter":
		if m.Subject == "" || m.Body == "" {
			return "", "", fmt.Errorf("newsletter requires subject and body")
		}
		return m.Subject, m.Body, nil
	default:
		return "", "", fmt.Errorf("unknown message type %q", m.Type)
	}
}

func main() {
	_ = godotenv.Load()
	cfg := config.Load()
	log := logger.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DBURL)
	if err != nil {
		log.Error("database connection failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("connected to notification postgres")

	repo := repository.NewNotificationRepository(pool)

	var rdb *redis.Client
	if cfg.RedisAddr != "" {
		rdb = redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Warn("redis ping failed, continuing without pubsub", "error", err)
		} else {
			log.Info("connected to redis")
		}
	}

	sender, err := smtpsender.New(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUser, cfg.SMTPPass, cfg.From)
	if err != nil {
		log.Error("invalid smtp configuration", "error", err)
		os.Exit(1)
	}

	userConn, err := grpc.NewClient(cfg.UserAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("connect to user service failed", "error", err)
	}
	defer userConn.Close()
	userClient := userpb.NewUserServiceClient(userConn)

	authConn, err := grpc.NewClient(cfg.AuthAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Error("connect to auth service failed", "error", err)
	}
	defer authConn.Close()
	authClient := authpb.NewAuthServiceClient(authConn)

	notifConsumer := consumer.NewConsumer(repo, userClient, authClient, rdb, sender, log)

	rabbitConn, err := amqp.Dial(cfg.RabbitURL)
	if err != nil {
		log.Error("rabbitmq connection failed", "error", err)
		os.Exit(1)
	}
	defer rabbitConn.Close()

	chEmail, err := rabbitConn.Channel()
	if err != nil {
		log.Error("open email rabbitmq channel failed", "error", err)
		os.Exit(1)
	}
	defer chEmail.Close()
	_, _ = chEmail.QueueDeclare(emailQueue, true, false, false, false, nil)
	_ = chEmail.Qos(1, 0, false)

	chNotif, err := rabbitConn.Channel()
	if err != nil {
		log.Error("open notif rabbitmq channel failed", "error", err)
		os.Exit(1)
	}
	defer chNotif.Close()
	_, _ = chNotif.QueueDeclare(notifQueue, true, false, false, false, nil)
	_ = chNotif.Qos(10, 0, false)

	go func() {
		deliveries, err := chEmail.Consume(emailQueue, "", false, false, false, false, nil)
		if err != nil {
			log.Error("consume email failed", "error", err)
			return
		}
		for {
			select {
			case <-ctx.Done():
				return
			case d, ok := <-deliveries:
				if !ok {
					return
				}
				var m emailMessage
				if err := json.Unmarshal(d.Body, &m); err != nil {
					_ = d.Nack(false, false)
					continue
				}
				sub, body, err := composeEmail(m)
				if err != nil {
					_ = d.Nack(false, false)
					continue
				}
				if err := sender.Send(m.To, sub, body); err != nil {
					_ = d.Nack(false, !d.Redelivered)
					continue
				}
				_ = d.Ack(false)
			}
		}
	}()

	go func() {
		if err := notifConsumer.StartListening(ctx, chNotif); err != nil {
			log.Error("notification consumer error", "error", err)
		}
	}()

	lis, err := net.Listen("tcp", ":"+cfg.GRPCPort)
	if err != nil {
		log.Error("grpc listen failed", "error", err)
		os.Exit(1)
	}

	grpcServer := grpc.NewServer()
	notifSvc := service.NewNotificationService(repo, log)
	notificationpb.RegisterNotificationServiceServer(grpcServer, notifSvc)

	go func() {
		log.Info("notification-service gRPC listening", "port", cfg.GRPCPort)
		if err := grpcServer.Serve(lis); err != nil {
			log.Error("grpc serve failed", "error", err)
		}
	}()

	log.Info("notification-service running", "email_queue", emailQueue, "notif_queue", notifQueue)

	<-ctx.Done()
	grpcServer.GracefulStop()
	log.Info("notification-service stopped")
}
