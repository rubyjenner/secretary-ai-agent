package server

import (
	"log"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/jackc/pgx/v5/pgxpool"

	"secretary-ai-agent/backend/internal/auth"
	"secretary-ai-agent/backend/internal/config"
)

type Server struct {
	cfg    config.Config
	db     *pgxpool.Pool
	jwtKey []byte
	// employee-info OA: the Google Sheet reader (nil client = not configured)
	emp        *empStore
	empInitErr string
}

// New builds the app. masterKey is the 32-byte SECRET_KEY; the session-signing key is
// derived from it so the same bytes are never used for both encryption and signing.
func New(cfg config.Config, pool *pgxpool.Pool, masterKey []byte) *fiber.App {
	s := &Server{cfg: cfg, db: pool, jwtKey: auth.DeriveKey(masterKey, "secretary/session/v1")}

	sheet, sheetErr := newSheetsClient(cfg)
	if sheetErr != nil {
		log.Printf("employee sheet: %v", sheetErr)
		s.empInitErr = sheetErr.Error()
	}
	s.emp = newEmpStore(sheet)

	app := fiber.New(fiber.Config{BodyLimit: 4 * 1024 * 1024})
	app.Use(recover.New(), logger.New())

	app.Get("/healthz", s.health)

	// LINE webhooks. One URL per LINE OA; the tenant is resolved from the
	// channel, never from anything the end user sends.
	app.Post("/webhook/:channelId", s.lineWebhook)

	// Platform admin login (rate limited: password guessing).
	authGroup := app.Group("/api/auth")
	authGroup.Post("/login", limiter.New(limiter.Config{Max: 5, Expiration: time.Minute}), s.login)
	authGroup.Post("/logout", s.logout)
	authGroup.Get("/me", s.requirePlatform, s.me)

	// Storefront (public, no login, rate limited): packages, request the service, track a request.
	public := app.Group("/api/public", limiter.New(limiter.Config{Max: 30, Expiration: time.Minute}))
	public.Get("/packages", s.listPackages)
	public.Post("/requests", s.createRequest)
	public.Get("/requests/:code", s.requestStatus)
	public.Get("/requests/:code/payment", s.requestPayment)
	public.Get("/requests/:code/qr.png", s.requestQR)
	public.Post("/requests/:code/slip", s.submitSlip)

	// Dev-only: simulates the payment gateway confirming a payment.
	app.Post("/api/dev/requests/:code/pay", s.devPay)

	// Client web login: a single-use link from the secretary OA (see clientauth.go).
	clientAuth := app.Group("/api/client-auth")
	clientAuth.Post("/redeem", limiter.New(limiter.Config{Max: 10, Expiration: time.Minute}), s.redeemLogin)
	clientAuth.Post("/logout", s.clientLogout)

	// Client-facing API (the client's owner). Every query is scoped by client_id from the session.
	client := app.Group("/api/client", s.requireClient)
	client.Get("/me", s.clientMe)
	client.Get("/qa", s.listQA)
	client.Post("/qa", s.createQA)
	client.Get("/qa/unanswered", s.listUnanswered)
	client.Post("/qa/unanswered/:id/convert", s.convertUnanswered)
	client.Post("/qa/unanswered/:id/dismiss", s.dismissUnanswered)
	client.Put("/qa/:id", s.updateQA)
	client.Delete("/qa/:id", s.deleteQA)
	client.Get("/members", s.listMembers)
	client.Post("/members/:id/status", s.setMemberStatus)
	client.Post("/members/:id/admin", s.setMemberAdmin)
	client.Get("/documents", s.listClientDocs)
	client.Post("/documents", s.createClientDoc)
	client.Get("/documents/central", s.listCentralForClient)
	client.Post("/documents/import/:centralId", s.importCentralDoc)
	client.Delete("/documents/:id", s.deleteClientDoc)
	client.Get("/campaigns", s.listCampaigns)
	client.Post("/campaigns", s.createCampaign)
	client.Put("/campaigns/:id", s.updateCampaign)
	client.Delete("/campaigns/:id", s.deleteCampaign)
	client.Get("/training", s.listTraining)
	client.Post("/training", s.createTraining)
	client.Put("/training/:id", s.updateTraining)
	client.Delete("/training/:id", s.deleteTraining)
	client.Get("/applications", s.listApplications)
	client.Put("/applications/:id", s.updateApplication)
	client.Get("/appointments", s.listAppointments)
	client.Post("/appointments", s.createAppointment)
	client.Delete("/appointments/:id", s.deleteAppointment)
	client.Get("/appointments/:id/rsvps", s.listAppointmentRsvps)

	// Platform admin API (us / partner). Sees all clients.
	platform := app.Group("/api/platform", s.requirePlatform)
	platform.Get("/requests", s.listRequests)
	platform.Get("/activity", s.listActivity)
	platform.Get("/clients", s.listClients)
	platform.Post("/clients/:id/channel", s.attachChannel)
	platform.Post("/clients/:id/owner-code", s.createOwnerCode)
	platform.Post("/clients/:id/end", s.endClient)
	platform.Post("/clients/:id/reopen", s.reopenClient)
	platform.Post("/notify-code", s.createNotifyCode)
	platform.Get("/notify-groups", s.notifyGroupCount)
	platform.Delete("/notify-groups", s.clearNotifyGroups)
	platform.Post("/clients/:id/richmenu", s.installClientMenu)
	platform.Get("/settings/payment", s.getPaymentSettingsHandler)
	platform.Put("/settings/payment", s.putPaymentSettings)
	platform.Get("/slips/:id/image", s.slipImage)
	platform.Post("/slips/:id/reject", s.rejectSlip)
	platform.Get("/payments", s.listPayments)
	platform.Post("/payments/:clientId/confirm", s.confirmPayment)
	platform.Get("/support", s.listSupport)
	platform.Get("/support/:id/events", s.supportThread)
	platform.Post("/support/:id/reply", s.replySupport)
	platform.Post("/support/:id/resolve", s.resolveSupport)
	platform.Get("/documents", s.listCentralDocs)
	platform.Post("/documents", s.createCentralDoc)
	platform.Put("/documents/:id", s.updateCentralDoc)
	platform.Delete("/documents/:id", s.deleteCentralDoc)

	// Employee info OA (ข้อมูลพนักงาน แวนเนส พลัส): data comes from a Google Sheet; here: who may ask the bot, the OA itself.
	platform.Get("/employee-viewers", s.listEmpViewers)
	platform.Post("/employee-viewers/:id/approve", s.setEmpViewerStatus("approved"))
	platform.Post("/employee-viewers/:id/block", s.setEmpViewerStatus("blocked"))
	platform.Delete("/employee-viewers/:id", s.deleteEmpViewer)
	platform.Get("/empinfo/channel", s.getEmpChannel)
	platform.Put("/empinfo/channel", s.putEmpChannel)
	platform.Get("/empinfo/sheet", s.sheetStatus)

	return app
}

func (s *Server) health(c *fiber.Ctx) error {
	if err := s.db.Ping(c.Context()); err != nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, "database unavailable")
	}
	return c.JSON(fiber.Map{"status": "ok"})
}
