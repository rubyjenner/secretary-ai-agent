package server

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/jackc/pgx/v5/pgxpool"

	"secretary-ai-agent/backend/internal/config"
)

type Server struct {
	cfg config.Config
	db  *pgxpool.Pool
}

func New(cfg config.Config, pool *pgxpool.Pool) *fiber.App {
	s := &Server{cfg: cfg, db: pool}

	app := fiber.New(fiber.Config{BodyLimit: 4 * 1024 * 1024})
	app.Use(recover.New(), logger.New())

	app.Get("/healthz", s.health)

	// LINE webhooks. One URL per LINE OA; the tenant is resolved from the
	// channel, never from anything the end user sends.
	app.Post("/webhook/:channelId", s.lineWebhook)

	// Storefront (public, no login, rate limited): packages, request the service, track a request.
	public := app.Group("/api/public", limiter.New(limiter.Config{Max: 30, Expiration: time.Minute}))
	public.Get("/packages", s.listPackages)
	public.Post("/requests", s.createRequest)
	public.Get("/requests/:code", s.requestStatus)

	// Dev-only: simulates the payment gateway confirming a payment.
	app.Post("/api/dev/requests/:code/pay", s.devPay)

	// Client-facing API (client admin + member). Every query is scoped by client_id.
	client := app.Group("/api/client", s.requireClient)
	client.Get("/qa", s.listQA)
	client.Post("/qa", s.createQA)
	client.Get("/qa/unanswered", s.listUnanswered)
	client.Get("/members", s.listMembers)

	// Platform admin API (us / partner). Sees all clients.
	platform := app.Group("/api/platform", s.requirePlatform)
	platform.Get("/requests", s.listRequests)
	platform.Get("/clients", s.listClients)
	platform.Post("/clients/:id/channel", s.attachChannel)

	return app
}

func (s *Server) health(c *fiber.Ctx) error {
	if err := s.db.Ping(c.Context()); err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, "database unavailable")
	}
	return c.JSON(fiber.Map{"status": "ok"})
}
