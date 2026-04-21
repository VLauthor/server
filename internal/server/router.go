package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/cors"

	"subscription-server/internal/config"
	"subscription-server/internal/handlers"
	"subscription-server/internal/middleware"
)

func NewRouter(log *slog.Logger, cfg config.Config, h *handlers.Handlers) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP())
	r.Use(middleware.Logger(log))
	r.Use(middleware.Recoverer(log))
	r.Use(middleware.Timeout(60 * time.Second))

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   cfg.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PATCH", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "X-Request-Id"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	r.Get("/readyz", h.Ready)

	r.Route("/api/v1", func(r chi.Router) {
		r.Post("/support/password-requests/public", h.CreatePasswordSupportRequestPublic)
		r.Post("/auth/login", h.Login)
		r.Post("/auth/refresh", h.Refresh)
		r.Post("/auth/logout", h.Logout)
		r.Post("/auth/password/forgot", h.ForgotPassword)

		r.Group(func(r chi.Router) {
			r.Use(middleware.RequireAccess([]byte(cfg.JWTSecret)))
			r.Get("/me", h.GetMe)
			r.Patch("/me", h.PatchMe)
			r.Get("/me/subscriptions", h.GetMySubscriptions)
			r.Get("/me/notification-settings", h.GetNotificationSettings)
			r.Put("/me/notification-settings", h.PutNotificationSettings)

			r.Get("/dashboard", h.Dashboard)

			r.Get("/subscriptions", h.ListSubscriptions)
			r.Post("/subscriptions", h.CreateSubscription)
			r.Get("/subscriptions/{id}", h.GetSubscription)
			r.Patch("/subscriptions/{id}", h.PatchSubscription)
			r.Delete("/subscriptions/{id}", h.DeleteSubscription)
			r.Post("/subscriptions/{id}/assignments", h.CreateAssignment)
			r.Delete("/subscriptions/{id}/assignments/{assignmentId}", h.RevokeAssignment)

			r.Get("/employees", h.ListEmployees)
			r.Get("/employees/{id}", h.GetEmployee)

			r.Get("/reports/summary", h.ReportsSummary)
			r.Get("/reports", h.ReportsSummary)

			r.Get("/notifications", h.ListNotifications)
			r.Patch("/notifications/{id}/read", h.MarkNotificationRead)

			r.Route("/admin", func(r chi.Router) {
				r.Use(middleware.RequireRoles("admin", "superadmin"))
				r.Get("/users", h.AdminListUsers)
				r.Get("/users/check-email", h.AdminCheckUserEmailAvailability)
				r.Post("/users", h.AdminCreateUser)
				r.Get("/users/{id}", h.AdminGetUser)
				r.Get("/users/{id}/assignments", h.AdminListUserAssignments)
				r.Patch("/users/{id}", h.AdminPatchUser)
				r.Delete("/users/{id}", h.AdminDeleteUser)
				r.Get("/assignments", h.AdminListOrganizationAssignments)

				r.Get("/roles", h.AdminListRoles)
				r.Get("/subscription-categories", h.AdminListSubscriptionCategories)
				r.Post("/subscription-categories", h.AdminCreateSubscriptionCategory)
				r.Patch("/subscription-categories/{id}", h.AdminPatchSubscriptionCategory)
				r.Delete("/subscription-categories/{id}", h.AdminDeleteSubscriptionCategory)

				r.Get("/departments", h.AdminListDepartments)
				r.Post("/departments", h.AdminCreateDepartment)
				r.Patch("/departments/{id}", h.AdminPatchDepartment)
				r.Delete("/departments/{id}", h.AdminDeleteDepartment)

				r.Get("/audit-log", h.AdminAuditLog)
				r.Get("/support/password-requests", h.AdminListPasswordSupportRequests)
				r.Patch("/support/password-requests/{id}", h.AdminPatchPasswordSupportRequest)
			})
		})
	})

	return r
}
