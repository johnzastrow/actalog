// Package server wires the repositories, services, background jobs and HTTP routes
// of the application. It is separate from package main so that tests can drive the
// routes and access rules that production uses.
package server

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	httpSwagger "github.com/swaggo/http-swagger"

	"github.com/johnzastrow/actalog/configs"
	"github.com/johnzastrow/actalog/internal/handler"
	"github.com/johnzastrow/actalog/internal/repository"
	"github.com/johnzastrow/actalog/internal/service"
	"github.com/johnzastrow/actalog/pkg/email"
	"github.com/johnzastrow/actalog/pkg/logger"
	"github.com/johnzastrow/actalog/pkg/middleware"
	"github.com/johnzastrow/actalog/pkg/scheduler"
	"github.com/johnzastrow/actalog/pkg/version"
)

// Options holds what the application needs from its environment
type Options struct {
	Config         *configs.Config
	DB             *sql.DB
	Logger         *logger.Logger
	TrustedProxies []netip.Prefix
	// DegradedCause is set when the protected-user check failed and the operator
	// chose to start anyway; admin user writes are then refused.
	DegradedCause error
}

// Server is the wired application
type Server struct {
	Handler *chi.Mux
	// Scheduler is running, or nil when background jobs are disabled
	Scheduler *scheduler.Scheduler
}

// New wires the application and starts its background jobs if they are enabled
func New(opts Options) *Server {
	cfg, db, appLogger, trustedProxies := opts.Config, opts.DB, opts.Logger, opts.TrustedProxies
	degraded := opts.DegradedCause != nil

	// Initialize repositories
	userRepo := repository.NewSQLiteUserRepository(db)
	refreshTokenRepo := repository.NewSQLiteRefreshTokenRepository(db)
	auditLogRepo := repository.NewAuditLogRepository(db, cfg.Database.Driver)
	movementRepo := repository.NewMovementRepository(db)
	workoutRepo := repository.NewWorkoutRepository(db)
	workoutMovementRepo := repository.NewWorkoutMovementRepository(db)
	wodRepo := repository.NewWODRepository(db)
	userWorkoutRepo := repository.NewUserWorkoutRepository(db)
	workoutWODRepo := repository.NewWorkoutWODRepository(db)
	userSettingsRepo := repository.NewSQLiteUserSettingsRepository(db)
	userWorkoutMovementRepo := repository.NewUserWorkoutMovementRepository(db)
	userWorkoutWODRepo := repository.NewUserWorkoutWODRepository(db)
	dataChangeLogRepo := repository.NewDataChangeLogRepository(db, cfg.Database.Driver)
	orgRepo := repository.NewOrganizationRepository(db)
	notificationRepo := repository.NewNotificationRepository(db)
	notificationLikeRepo := repository.NewNotificationLikeRepository(db)
	accountTokenRepo := repository.NewAccountTokenRepository(db)
	emailLogRepo := repository.NewEmailLogRepository(db, cfg.Database.Driver)

	// Subscription repositories
	userSubscriptionRepo := repository.NewSQLiteUserSubscriptionRepository(db)
	orgSubscriptionRepo := repository.NewSQLiteOrganizationSubscriptionRepository(db)
	subscriptionAccessRepo := repository.NewSubscriptionAccessRepository(userSubscriptionRepo, orgSubscriptionRepo, orgRepo)

	// Benchmark repository
	benchmarkRepo := repository.NewBenchmarkRepository(db, cfg.Database.Driver)

	// Scheduling repositories
	gymLocationRepo := repository.NewGymLocationRepository(db)
	classTemplateRepo := repository.NewClassTemplateRepository(db)
	scheduleSlotRepo := repository.NewScheduleSlotRepository(db)
	classSessionRepo := repository.NewClassSessionRepository(db)
	sessionCoachRepo := repository.NewSessionCoachRepository(db)
	templateCoachRepo := repository.NewTemplateCoachRepository(db)
	reservationRepo := repository.NewReservationRepository(db)
	bookingRepo := repository.NewBookingRepository(db)
	coachAssignmentRepo := repository.NewCoachAssignmentRepository(db)

	// Phase 4 repositories (documents, credits, waitlist, notifications)
	documentRepo := repository.NewDocumentRepository(db)
	userDocumentRepo := repository.NewUserDocumentRepository(db)
	classPackageRepo := repository.NewClassPackageRepository(db)
	userCreditsRepo := repository.NewUserClassCreditsRepository(db)
	waitlistRepo := repository.NewWaitlistRepository(db)
	classNotificationRepo := repository.NewClassNotificationRepository(db)

	// Initialize email service
	var emailService *email.Service
	if cfg.Email.Enabled && cfg.Email.SMTPHost != "" {
		// Create a standard logger that writes to our custom logger
		stdLogger := log.New(appLogger.Writer(), "", 0)

		emailService = email.NewService(email.Config{
			SMTPHost:     cfg.Email.SMTPHost,
			SMTPPort:     cfg.Email.SMTPPort,
			SMTPUser:     cfg.Email.SMTPUser,
			SMTPPassword: cfg.Email.SMTPPassword,
			FromAddress:  cfg.Email.FromAddress,
			FromName:     cfg.Email.FromName,
		}, stdLogger)
		appLogger.Info("Email service: enabled (SMTP: %s:%d)", cfg.Email.SMTPHost, cfg.Email.SMTPPort)
	} else {
		appLogger.Info("Email service: disabled (password reset emails will not be sent)")
	}

	// Determine app URL for password reset links
	appURL := os.Getenv("APP_URL")
	if appURL == "" {
		if cfg.App.Environment == "production" {
			appURL = "https://actalog.example.com" // Replace with your production URL
		} else {
			appURL = fmt.Sprintf("http://localhost:%d", cfg.Server.Port)
		}
	}

	if emailService != nil {
		if os.Getenv("APP_URL") == "" {
			appLogger.Warn("APP_URL is not set: links in emails will point to %s and will not work for users", appURL)
		} else {
			appLogger.Info("Links in emails point to %s", appURL)
		}
	}

	// Initialize services
	auditLogService := service.NewAuditLogService(auditLogRepo)
	dataChangeLogService := service.NewDataChangeLogService(dataChangeLogRepo)
	emailLogService := service.NewEmailLogService(emailLogRepo)

	// Write degraded-boot audit event now that auditLogService is ready.
	if degraded {
		details := map[string]interface{}{
			"reason": opts.DegradedCause.Error(),
		}
		if err := auditLogService.LogEvent("protected_invariant_degraded", nil, nil, nil, nil, details); err != nil {
			appLogger.Error("failed to write degraded-boot audit event: %v", err)
		}
	}

	userService := service.NewUserService(
		userRepo,
		refreshTokenRepo,
		userSubscriptionRepo,
		auditLogService,
		cfg.JWT.SecretKey,
		cfg.JWT.ExpirationTime,
		cfg.JWT.RefreshTokenDuration,
		cfg.App.AllowRegistration,
		emailService,
		appURL,
		cfg.Email.RequireVerification,
		cfg.Security.MaxLoginAttempts,
		cfg.Security.AccountLockoutDuration,
	)

	userService.SetAccountTokenRepository(accountTokenRepo)

	// Create admin notification service for user event emails and in-app notifications
	stdLogger := log.New(appLogger.Writer(), "[AdminNotify] ", 0)
	// Pass nil explicitly for email service interface to avoid typed-nil issue
	// (a typed nil *email.Service assigned to interface is not nil)
	var adminEmailSvc email.EmailService
	if emailService != nil {
		adminEmailSvc = emailService
	}
	adminNotificationService := service.NewAdminNotificationService(
		userRepo,
		userSettingsRepo,
		notificationRepo,
		adminEmailSvc,
		emailLogService,
		appURL,
		stdLogger,
	)
	userService.SetAdminNotificationService(adminNotificationService)
	appLogger.Info("Admin notification service: enabled (email: %v, in-app: true)", emailService != nil)

	notificationService := service.NewNotificationService(
		notificationRepo,
		orgRepo,
		userRepo,
		userSettingsRepo,
		emailService,
	)
	userService.SetNotificationService(notificationService)
	appLogger.Info("Welcome notification service: enabled")

	notificationLikeService := service.NewNotificationLikeService(
		notificationLikeRepo,
		notificationRepo,
	)

	userWorkoutService := service.NewUserWorkoutService(
		userWorkoutRepo,
		workoutRepo,
		workoutMovementRepo,
		userWorkoutMovementRepo,
		userWorkoutWODRepo,
		wodRepo,
		auditLogRepo,
		movementRepo,
		notificationService,
		userRepo,
		orgRepo,
	)

	workoutTemplateService := service.NewWorkoutTemplateService(
		workoutRepo,
		workoutMovementRepo,
		workoutWODRepo,
		auditLogRepo,
	)

	wodService := service.NewWODService(wodRepo, dataChangeLogService, auditLogRepo)

	movementService := service.NewMovementService(movementRepo, dataChangeLogService, auditLogRepo)

	workoutWODService := service.NewWorkoutWODService(
		workoutWODRepo,
		workoutRepo,
		wodRepo,
	)

	userSettingsService := service.NewUserSettingsService(userSettingsRepo, auditLogRepo)

	orgService := service.NewOrganizationService(orgRepo, userRepo, auditLogRepo)

	subscriptionService := service.NewSubscriptionService(
		userSubscriptionRepo,
		orgSubscriptionRepo,
		subscriptionAccessRepo,
		auditLogRepo,
		userRepo,
		orgRepo,
	)

	exportService := service.NewExportService(wodRepo, movementRepo, userRepo, userWorkoutRepo)
	importService := service.NewImportService(wodRepo, movementRepo, userRepo, userWorkoutRepo, userWorkoutMovementRepo, userWorkoutWODRepo)
	wodifyImportService := service.NewWodifyImportService(userRepo, movementRepo, wodRepo, userWorkoutRepo, userWorkoutMovementRepo, userWorkoutWODRepo)

	// Determine backups and uploads directories
	workDir, _ := os.Getwd()
	backupDir := filepath.Join(workDir, "backups")
	uploadsPath := filepath.Join(workDir, "uploads")

	backupService := service.NewBackupService(
		db,
		cfg.Database.Driver,
		cfg.Database.Database,
		backupDir,
		uploadsPath,
		userRepo,
		auditLogRepo,
	)

	// Benchmark service
	benchmarkService := service.NewBenchmarkService(benchmarkRepo)

	// Admin metrics service
	adminMetricsService := service.NewAdminMetricsService(
		userRepo,
		userWorkoutRepo,
		movementRepo,
		wodRepo,
		workoutRepo,
		userSubscriptionRepo,
		auditLogRepo,
		emailLogService,
		appLogger,
	)

	// User import service
	userImportService := service.NewUserImportService(
		userRepo,
		userSubscriptionRepo,
		emailService,
		appURL,
	)
	userImportService.SetAuditLogRepo(auditLogRepo)
	userImportService.SetAccountTokenRepository(accountTokenRepo)

	// Data quality service (for duplicate detection and data quality scanning)
	dataQualityService := service.NewDataQualityService(db, cfg.Database.Driver, auditLogService)

	// Scheduling service
	schedulingService := service.NewSchedulingService(
		gymLocationRepo,
		classTemplateRepo,
		templateCoachRepo,
		scheduleSlotRepo,
		classSessionRepo,
		sessionCoachRepo,
		reservationRepo,
		coachAssignmentRepo,
		orgRepo,
		auditLogRepo,
		workoutRepo,
	)
	// Set optional repositories for bulk delete operations
	schedulingService.SetWaitlistRepo(waitlistRepo)
	schedulingService.SetNotificationRepo(classNotificationRepo)
	schedulingService.SetBookingRepo(bookingRepo)

	// Phase 4 service (documents, credits, waitlist, notifications)
	phase4Service := service.NewPhase4Service(
		documentRepo,
		userDocumentRepo,
		classPackageRepo,
		userCreditsRepo,
		waitlistRepo,
		classNotificationRepo,
		bookingRepo,
		orgRepo,
		auditLogRepo,
	)

	// Initialize handlers
	authHandler := handler.NewAuthHandler(userService, appLogger)
	userHandler := handler.NewUserHandler(userService, schedulingService, appLogger)
	movementHandler := handler.NewMovementHandler(movementRepo, movementService, appLogger)
	workoutTemplateHandler := handler.NewWorkoutTemplateHandler(workoutTemplateService)
	userWorkoutHandler := handler.NewUserWorkoutHandler(userWorkoutService, appLogger)
	wodHandler := handler.NewWODHandler(wodService)
	workoutWODHandler := handler.NewWorkoutWODHandler(workoutWODService)
	settingsHandler := handler.NewSettingsHandler(userSettingsService, appLogger)
	prHandler := handler.NewPRHandler(db, appLogger)
	performanceHandler := handler.NewPerformanceHandler(movementRepo, wodRepo, userWorkoutMovementRepo, userWorkoutWODRepo, appLogger)
	leaderboardRepo := repository.NewLeaderboardRepository(db)
	leaderboardService := service.NewLeaderboardService(leaderboardRepo, orgRepo, movementRepo, wodRepo, userSettingsRepo)
	leaderboardHandler := handler.NewLeaderboardHandler(leaderboardService, appLogger)
	consistencyRepo := repository.NewConsistencyRepository(db)
	consistencyService := service.NewConsistencyService(consistencyRepo, notificationRepo, userRepo, orgRepo)
	consistencyHandler := handler.NewConsistencyHandler(consistencyService, appLogger)
	adminHandler := handler.NewAdminHandler(db, userWorkoutWODRepo, wodRepo, movementRepo, workoutRepo, userRepo, wodService, movementService, workoutTemplateService, appLogger)
	auditLogHandler := handler.NewAuditLogHandler(auditLogService, appLogger)
	dataChangeLogHandler := handler.NewDataChangeLogHandler(dataChangeLogService, appLogger)
	adminUserService := service.NewAdminUserService(
		userRepo,
		refreshTokenRepo,
		emailService,
		auditLogService,
		appLogger,
		appURL,
	)
	adminUserService.SetAccountTokenRepository(accountTokenRepo)
	adminUserHandler := handler.NewAdminUserHandler(userService, adminUserService, appLogger)
	sessionHandler := handler.NewSessionHandler(userService, appLogger)
	exportHandler := handler.NewExportHandler(exportService)
	importHandler := handler.NewImportHandler(importService)
	wodifyImportHandler := handler.NewWodifyImportHandler(wodifyImportService)
	backupHandler := handler.NewBackupHandler(backupService, auditLogRepo)
	orgHandler := handler.NewOrganizationHandler(orgService, appLogger)
	subscriptionHandler := handler.NewSubscriptionHandler(subscriptionService, appLogger)
	notificationHandler := handler.NewNotificationHandler(notificationService, appLogger)
	notificationLikeHandler := handler.NewNotificationLikeHandler(notificationLikeService)
	emailHandler := handler.NewEmailHandler(emailService, emailLogService, appLogger)
	emailLogHandler := handler.NewEmailLogHandler(emailLogService, appLogger)
	benchmarkHandler := handler.NewBenchmarkHandler(benchmarkService, appLogger)
	adminMetricsHandler := handler.NewAdminMetricsHandler(adminMetricsService, appLogger)
	userImportHandler := handler.NewUserImportHandler(userImportService, appLogger)
	dataQualityHandler := handler.NewDataQualityHandler(dataQualityService, appLogger)
	schedulingHandler := handler.NewSchedulingHandler(schedulingService, appLogger)
	phase4Handler := handler.NewPhase4Handler(phase4Service, appLogger)

	// Initialize session materializer (always created for on-demand materialization)
	appLogger.Info("Initializing session materializer (enabled=%t, interval=%v, days_ahead=%d)",
		cfg.Scheduler.Enabled, cfg.Scheduler.Interval, cfg.Scheduler.DaysAhead)

	materializerConfig := scheduler.MaterializerConfig{
		DaysAhead: cfg.Scheduler.DaysAhead,
	}
	materializer := scheduler.NewMaterializer(
		classTemplateRepo,
		scheduleSlotRepo,
		classSessionRepo,
		appLogger,
		materializerConfig,
	)

	// Set coach repositories to enable copying default coaches during materialization
	materializer.SetCoachRepositories(templateCoachRepo, sessionCoachRepo)

	// Set up on-demand materialization callback for the scheduling service
	// This triggers session creation when schedule slots are saved
	schedulingService.SetMaterializeFunc(func(templateID int64) error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_, err := materializer.MaterializeForTemplate(ctx, templateID)
		return err
	})

	// Initialize background scheduler if enabled
	var appScheduler *scheduler.Scheduler
	if cfg.Scheduler.Enabled {
		appScheduler = scheduler.NewScheduler(appLogger)
		appScheduler.AddJob(materializer.CreateMaterializerJob(cfg.Scheduler.Interval))
		appScheduler.AddJob(&scheduler.Job{
			Name:     "consistency-checker",
			Interval: 24 * time.Hour,
			RunFunc: func(ctx context.Context) error {
				return consistencyService.CheckAllUsers(ctx)
			},
		})

		// Run immediately on startup if configured
		if cfg.Scheduler.RunOnStartup {
			appLogger.Info("Running initial session materialization...")
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
				defer cancel()
				result, err := materializer.MaterializeAll(ctx)
				if err != nil {
					appLogger.Error("Initial materialization failed: %v", err)
				} else {
					appLogger.Info("Initial materialization complete: %d sessions created, %d skipped",
						result.SessionsCreated, result.SessionsSkipped)
				}
			}()
		}

		// Start the scheduler
		appScheduler.Start()
	}

	// Set up router
	r := chi.NewRouter()

	// Initialize rate limiters
	// Login/Register: 5 attempts per 15 minutes per IP
	authRateLimiter := middleware.NewRateLimiter(5, 15*time.Minute)
	// Requests for a reset or verification email: 3 per hour per IP
	passwordResetLimiter := middleware.NewRateLimiter(3, 1*time.Hour)
	// Using an emailed link: 10 per 15 minutes per IP. Separate from the limit
	// above, so a mistyped new password does not lock a user out of the reset.
	emailLinkLimiter := middleware.NewRateLimiter(10, 15*time.Minute)

	// Believe forwarding headers only from the configured proxies
	authRateLimiter.TrustProxies(trustedProxies)
	passwordResetLimiter.TrustProxies(trustedProxies)
	emailLinkLimiter.TrustProxies(trustedProxies)

	if len(cfg.JWT.SecretKey) < configs.MinJWTSecretLength {
		appLogger.Warn("JWT_SECRET is shorter than %d characters; generate a longer one with: openssl rand -hex 32", configs.MinJWTSecretLength)
	}

	// Wire audit logging for rate limit events
	rateLimitAuditHook := func(ip string) {
		if err := auditLogService.LogEvent("rate_limit_exceeded", nil, nil, &ip, nil, nil); err != nil {
			appLogger.Error("failed to audit a rate limit event: %v", err)
		}
	}
	authRateLimiter.OnExceeded(rateLimitAuditHook)
	passwordResetLimiter.OnExceeded(rateLimitAuditHook)
	emailLinkLimiter.OnExceeded(rateLimitAuditHook)

	// Middleware
	r.Use(middleware.LoggingMiddleware(appLogger))
	r.Use(middleware.CORS(cfg.App.CORSOrigins))
	r.Use(middleware.SecurityHeaders)
	r.Use(middleware.BodyLimit(middleware.BodyLimits{
		Default:   2 << 20,  // 2 MB
		Multipart: 12 << 20, // the largest upload handlers accept 10 MB files
		Paths: map[string]int64{
			"/api/admin/backups/upload": 2 << 30, // backups include uploaded images
		},
	}))

	// Health check endpoint
	r.Get("/health", func(w http.ResponseWriter, r *http.Request) {
		status := "healthy"
		httpCode := http.StatusOK
		if degraded {
			status = "degraded"
			httpCode = http.StatusServiceUnavailable
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(httpCode)
		writeJSON(w, `{"status":"%s","version":"%s"}`, status, version.Version())
	})

	// Get frontend directory from environment or use default
	frontendDir := os.Getenv("FRONTEND_DIR")
	if frontendDir == "" {
		frontendDir = filepath.Join(workDir, "web", "dist")
	}

	// Check if frontend directory exists
	frontendExists := false
	if _, err := os.Stat(frontendDir); err == nil { //nolint:gosec // G703: set by the operator
		frontendExists = true
		appLogger.Info("Serving frontend from: %s", frontendDir)
	} else {
		appLogger.Info("Frontend directory not found: %s (API-only mode)", frontendDir)
	}

	// Root endpoint - only serve API JSON if no frontend available
	if !frontendExists {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			writeJSON(w, `{"message":"Welcome to ActaLog API","version":"%s"}`, version.Version())
		})
	}

	// Static file serving for uploads (avatars, etc.)
	uploadsDir := http.Dir(uploadsPath)
	FileServer(r, "/uploads", uploadsDir)

	// API routes
	r.Route("/api", func(r chi.Router) {
		// Version endpoint (public)
		r.Get("/version", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			writeJSON(w, `{"version":"%s","build":%d,"fullVersion":"%s","app":"%s","scheduling_enabled":%t,"logo_variant":"%s"}`,
				version.Version(), version.BuildNumber(), version.FullVersion(), cfg.App.Name, cfg.Scheduler.Enabled, cfg.App.LogoVariant)
		})

		// Swagger documentation UI (public)
		r.Get("/docs/*", httpSwagger.Handler(
			httpSwagger.URL("/api/docs/doc.json"), // The url pointing to API definition
		))

		// Auth routes (public with rate limiting)
		r.With(middleware.RateLimit(authRateLimiter)).Post("/auth/register", authHandler.Register)
		r.With(middleware.RateLimit(authRateLimiter)).Post("/auth/login", authHandler.Login)
		r.With(middleware.RateLimit(passwordResetLimiter)).Post("/auth/forgot-password", authHandler.ForgotPassword)
		r.With(middleware.RateLimit(emailLinkLimiter)).Post("/auth/reset-password", authHandler.ResetPassword)
		r.With(middleware.RateLimit(emailLinkLimiter)).Post("/auth/verify-email", authHandler.VerifyEmail)
		r.With(middleware.RateLimit(passwordResetLimiter)).Post("/auth/resend-verification", authHandler.ResendVerification)
		r.Post("/auth/refresh", authHandler.RefreshToken)
		r.Post("/auth/revoke", authHandler.RevokeToken)

		// Movement routes (public for browsing)
		r.Get("/movements", movementHandler.ListAll)
		r.Get("/movements/search", movementHandler.Search)
		r.Get("/movements/{id}", movementHandler.GetByID)

		// Standard items are public; custom ones are shown only to their creator
		// and admins, so these routes identify the user when a token is sent.
		identify := chi.Middlewares{
			middleware.OptionalAuth(cfg.JWT.SecretKey),
			middleware.CurrentUserState(userService.UserState),
		}

		// WOD routes (public for browsing standard WODs)
		r.Get("/wods", wodHandler.ListWODs)
		r.Get("/wods/standard", wodHandler.ListStandardWODs)
		r.With(identify...).Get("/wods/search", wodHandler.SearchWODs)
		r.With(identify...).Get("/wods/{id}", wodHandler.GetWOD)

		// Template routes (public for browsing standard templates)
		r.Get("/templates", workoutTemplateHandler.ListStandardTemplates)
		r.With(identify...).Get("/templates/{id}", workoutTemplateHandler.GetTemplate)

		// Protected routes (require authentication)
		r.Group(func(r chi.Router) {
			r.Use(middleware.Auth(cfg.JWT.SecretKey))
			r.Use(middleware.CurrentUserState(userService.UserState))

			// ============================================================
			// ACCOUNT ROUTES - No subscription required
			// Profile, settings, sessions, and account management
			// ============================================================

			// User profile routes (always allowed - no subscription required)
			r.Get("/users/profile", userHandler.GetProfile)
			r.Put("/users/profile", userHandler.UpdateProfile)
			r.Post("/users/avatar", userHandler.UploadAvatar)
			r.Delete("/users/avatar", userHandler.DeleteAvatar)

			// User settings routes (always allowed - no subscription required)
			r.Get("/users/settings", settingsHandler.GetSettings)
			r.Put("/users/settings", settingsHandler.UpdateSettings)
			r.Put("/users/password", userHandler.ChangePassword)

			// User audit log routes (always allowed - own logs only)
			r.Get("/users/me/audit-logs", auditLogHandler.GetMyAuditLogs)

			// Session management routes (always allowed - security critical)
			r.Get("/sessions", sessionHandler.ListSessions)
			r.Delete("/sessions/{id}", sessionHandler.RevokeSession)
			r.Post("/sessions/revoke-all", sessionHandler.RevokeAllSessions)

			// Subscription status (always allowed - users need to check their status)
			r.Get("/subscriptions/status", subscriptionHandler.GetMySubscriptionStatus)

			// User's upcoming reservations (always allowed)
			r.Get("/users/me/reservations/upcoming", schedulingHandler.GetUserUpcomingReservations)

			// User's documents, waitlist, and notifications (always allowed - own data)
			r.Get("/users/me/documents", phase4Handler.GetUserDocuments)
			r.Get("/users/me/waitlist", phase4Handler.GetUserWaitlistEntries)
			r.Get("/users/me/notifications", phase4Handler.GetUserNotifications)

			// Coach routes (requires coach or admin role)
			r.Route("/coaches", func(r chi.Router) {
				r.Use(middleware.CoachOrAdmin)
				r.Get("/me/sessions", schedulingHandler.GetCoachSessions)
				r.Get("/sessions/{session_id}/roster", schedulingHandler.CoachGetSessionRoster)
				r.Post("/sessions/{session_id}/check-in/{reservation_id}", schedulingHandler.CoachCheckInReservation)
				r.Post("/sessions/{session_id}/no-show/{reservation_id}", schedulingHandler.CoachMarkNoShow)
				r.Post("/sessions/{session_id}/complete", schedulingHandler.CoachCompleteSession)
			})

			// Notification read operations (always allowed)
			r.Get("/notifications", notificationHandler.ListNotifications)
			r.Get("/notifications/unread", notificationHandler.ListUnreadNotifications)
			r.Get("/notifications/count", notificationHandler.GetUnreadCount)
			r.Put("/notifications/{id}/read", notificationHandler.MarkAsRead)
			r.Put("/notifications/read-all", notificationHandler.MarkAllAsRead)
			r.Delete("/notifications/{id}", notificationHandler.DeleteNotification)
			r.Get("/notifications/{id}/likes", notificationLikeHandler.GetNotificationLikes)

			// ============================================================
			// FEATURE ROUTES - Subscription required for write operations
			// Middleware allows read (GET) but blocks write (POST/PUT/DELETE)
			// for users without active subscription. Admins bypass all checks.
			// ============================================================
			r.Group(func(r chi.Router) {
				r.Use(middleware.RequireActiveSubscription(subscriptionService))

				// Movement management
				r.Post("/movements", movementHandler.Create)
				r.Put("/movements/{id}", movementHandler.Update)
				r.Delete("/movements/{id}", movementHandler.Delete)

				// Notification interactions (likes require subscription)
				r.Post("/notifications/{id}/like", notificationLikeHandler.LikeNotification)
				r.Delete("/notifications/{id}/like", notificationLikeHandler.UnlikeNotification)

				// Workout Template routes
				r.Post("/templates", workoutTemplateHandler.CreateTemplate)
				r.Get("/workouts/my-templates", workoutTemplateHandler.ListMyTemplates)
				r.Put("/templates/{id}", workoutTemplateHandler.UpdateTemplate)
				r.Delete("/templates/{id}", workoutTemplateHandler.DeleteTemplate)

				// User Workout routes (logging workouts)
				r.Post("/workouts", userWorkoutHandler.LogWorkout)
				r.Get("/workouts", userWorkoutHandler.ListLoggedWorkouts)
				r.Get("/workouts/standard", workoutTemplateHandler.ListStandardTemplates)
				r.Get("/workouts/{id}", userWorkoutHandler.GetLoggedWorkout)
				r.Put("/workouts/{id}", userWorkoutHandler.UpdateLoggedWorkout)
				r.Delete("/workouts/{id}", userWorkoutHandler.DeleteLoggedWorkout)
				r.Get("/workouts/stats/monthly", userWorkoutHandler.GetMonthlyStats)
				r.Get("/workouts/personal-records", userWorkoutHandler.GetPersonalRecords)
				r.Post("/workouts/retroactive-flag-prs", userWorkoutHandler.RetroactiveFlagPRs)

				// WOD management
				r.Get("/wods/my-wods", wodHandler.ListMyWODs)
				r.Post("/wods", wodHandler.CreateWOD)
				r.Put("/wods/{id}", wodHandler.UpdateWOD)
				r.Delete("/wods/{id}", wodHandler.DeleteWOD)

				// Workout WOD linking
				r.Post("/templates/{workout_id}/wods", workoutWODHandler.AddWODToWorkout)
				r.Get("/templates/{workout_id}/wods", workoutWODHandler.ListWODsForWorkout)
				r.Put("/templates/wods/{workout_wod_id}", workoutWODHandler.UpdateWorkoutWOD)
				r.Delete("/templates/wods/{workout_wod_id}", workoutWODHandler.RemoveWODFromWorkout)
				r.Post("/templates/wods/{workout_wod_id}/toggle-pr", workoutWODHandler.ToggleWODPR)

				// PR tracking routes
				r.Get("/prs", prHandler.GetPersonalRecords)
				r.Get("/pr-movements", prHandler.GetPRMovements)
				r.Post("/movements/toggle-pr", prHandler.ToggleMovementPR)

				// Performance tracking routes
				r.Get("/performance/search", performanceHandler.UnifiedSearch)
				r.Get("/performance/movements/{id}", performanceHandler.GetMovementPerformance)
				r.Get("/performance/wods/{id}", performanceHandler.GetWODPerformance)

				// Leaderboard routes
				r.Get("/leaderboards/movements/{id}", leaderboardHandler.GetMovementLeaderboard)
				r.Get("/leaderboards/wods/{id}", leaderboardHandler.GetWODLeaderboard)

				// Consistency stats route
				r.Get("/consistency/stats", consistencyHandler.GetConsistencyStats)

				// Statistics routes
				r.Get("/stats/active-users-this-month", userWorkoutHandler.GetActiveUsersStats)

				// Export routes (read-only, allowed without subscription)
				r.Get("/export/wods", exportHandler.ExportWODs)
				r.Get("/export/movements", exportHandler.ExportMovements)
				r.Get("/export/user-workouts", exportHandler.ExportUserWorkouts)

				// Import routes (write operations, require subscription)
				r.Post("/import/wods/preview", importHandler.PreviewWODImport)
				r.Post("/import/wods/confirm", importHandler.ConfirmWODImport)
				r.Post("/import/movements/preview", importHandler.PreviewMovementImport)
				r.Post("/import/movements/confirm", importHandler.ConfirmMovementImport)
				r.Post("/import/user-workouts/preview", importHandler.PreviewUserWorkoutImport)
				r.Post("/import/user-workouts/confirm", importHandler.ConfirmUserWorkoutImport)
				r.Post("/import/wodify/preview", wodifyImportHandler.PreviewWodifyImport)
				r.Post("/import/wodify/confirm", wodifyImportHandler.ConfirmWodifyImport)

				// Benchmark routes
				r.Post("/benchmark", benchmarkHandler.RunBenchmark)
				r.Get("/benchmark/status", benchmarkHandler.GetBenchmarkStatus)

				// Class session reservation routes (subscription required for making reservations)
				r.Post("/sessions/{session_id}/reserve", schedulingHandler.CreateReservation)
				r.Delete("/sessions/{session_id}/reserve", schedulingHandler.CancelReservation)

				// Waitlist routes (subscription required)
				r.Post("/sessions/{session_id}/waitlist", phase4Handler.JoinWaitlist)
				r.Delete("/sessions/{session_id}/waitlist", phase4Handler.LeaveWaitlist)
			}) // End of subscription-required routes

			// The waitlist holds names and emails, so only session staff see it
			r.With(schedulingHandler.SessionStaffOnly).Get("/sessions/{session_id}/waitlist", phase4Handler.GetSessionWaitlist)
			r.Get("/sessions/{session_id}/waitlist/position", phase4Handler.GetUserWaitlistPosition)

			// Class scheduling routes (read-only public, write requires subscription)
			// Session listing - available to all authenticated users
			r.Route("/gyms/{gym_id}", func(r chi.Router) {
				r.Get("/sessions", schedulingHandler.ListSessions)
				r.Get("/sessions/{id}", schedulingHandler.GetSession)
				r.Get("/locations", schedulingHandler.ListLocations)
				r.Get("/locations/{id}", schedulingHandler.GetLocation)
				r.Get("/templates", schedulingHandler.ListTemplates)

				// Phase 4 read routes for gym
				r.Get("/documents", phase4Handler.ListDocuments)
				r.Get("/documents/{id}", phase4Handler.GetDocument)
				r.Get("/packages", phase4Handler.ListClassPackages)
				r.Get("/packages/{id}", phase4Handler.GetClassPackage)
				r.Get("/users/me/documents", phase4Handler.GetUserDocumentsByOrganization)
				r.Get("/users/me/documents/pending", phase4Handler.GetPendingDocuments)
				r.Get("/users/me/credits", phase4Handler.GetUserCredits)
				r.Get("/users/me/credits/available", phase4Handler.GetAvailableCredits)
			})

			// Admin routes (authenticated + admin role check)
			r.Route("/admin", func(r chi.Router) {
				r.Use(middleware.AdminOnly)
				r.Use(degradedAdminWriteGuard(&degraded))

				// Admin metrics dashboard
				r.Get("/metrics", adminMetricsHandler.GetAdminMetrics)

				// User import/export routes (admin only)
				r.Route("/user-management", func(r chi.Router) {
					r.Post("/import/preview", userImportHandler.PreviewUserImport)
					r.Post("/import/confirm", userImportHandler.ConfirmUserImport)
					r.Get("/export", userImportHandler.ExportUsers)
					r.Get("/filter", userImportHandler.ListUsersWithFilter)
					r.Post("/batch-password-reset", userImportHandler.SendBatchPasswordResetEmails)
				})

				// Backup routes (admin only)
				r.Post("/backups", backupHandler.CreateBackup)
				r.Get("/backups", backupHandler.ListBackups)
				r.Post("/backups/upload", backupHandler.UploadBackup)
				r.Get("/backups/{filename}", backupHandler.DownloadBackup)
				r.Get("/backups/{filename}/metadata", backupHandler.GetBackupMetadata)
				r.Delete("/backups/{filename}", backupHandler.DeleteBackup)
				r.Post("/backups/{filename}/restore", backupHandler.RestoreBackup)

				// Email admin routes (admin only)
				r.Route("/email", func(r chi.Router) {
					r.Get("/config", emailHandler.GetEmailConfig)
					r.Post("/test", emailHandler.SendTestEmail)
				})

				// Email logs routes (admin only)
				r.Route("/email-logs", func(r chi.Router) {
					r.Get("/", emailLogHandler.ListEmailLogs)
					r.Get("/stats", emailLogHandler.GetEmailStats)
					r.Get("/failures", emailLogHandler.GetRecentFailures)
					r.Post("/cleanup", emailLogHandler.CleanupEmailLogs)
					r.Get("/{id}", emailLogHandler.GetEmailLog)
				})

				// Announcement routes (admin only)
				r.Post("/notifications/announce", notificationHandler.CreateAnnouncement)

				// Data cleanup routes
				r.Get("/data-cleanup/wod-mismatches", adminHandler.DetectWODScoreTypeMismatches)
				r.Delete("/data-cleanup/wod-mismatches", adminHandler.FixWODScoreTypeMismatches)
				r.Put("/data-cleanup/wod-record/{id}", adminHandler.UpdateWODRecord)

				// Data quality routes (duplicate detection and data quality scanning)
				r.Route("/data-quality", func(r chi.Router) {
					r.Get("/full-scan", dataQualityHandler.FullDataQualityScan)
					r.Get("/duplicates", dataQualityHandler.ScanAllDuplicates)
					r.Get("/duplicates/summary", dataQualityHandler.GetDuplicateSummary)
					r.Get("/duplicates/{entity}", dataQualityHandler.ScanDuplicatesByEntity)
					r.Post("/duplicates/merge/preview", dataQualityHandler.PreviewMerge)
					r.Post("/duplicates/merge/confirm", dataQualityHandler.ConfirmMerge)
					r.Get("/issues", dataQualityHandler.ScanDataQuality)
				})

				// Benchmark data cleanup (admin only)
				r.Delete("/benchmark/data", benchmarkHandler.CleanupBenchmarkData)

				// Audit log routes (admin only)
				r.Get("/audit-logs", auditLogHandler.ListAuditLogs)
				r.Get("/audit-logs/{id}", auditLogHandler.GetAuditLog)
				r.Post("/audit-logs/cleanup", auditLogHandler.CleanupOldLogs)

				// Data change log routes (admin only)
				r.Get("/data-change-logs", dataChangeLogHandler.ListDataChangeLogs)
				r.Get("/data-change-logs/{id}", dataChangeLogHandler.GetDataChangeLog)
				r.Get("/data-change-logs/entity/{entity_type}/{entity_id}", dataChangeLogHandler.GetEntityHistory)
				r.Post("/data-change-logs/cleanup", dataChangeLogHandler.CleanupOldLogs)

				// User management routes (admin only)
				// List endpoint has no {id} — lives outside the sub-router.
				r.Get("/users", adminUserHandler.ListUsers)
				r.Post("/users", adminUserHandler.CreateUser)

				// /users/{id}/* — sub-router with L1 protected-user guard.
				// degradedAdminWriteGuard is already applied on the parent /admin
				// route group (line ~922) and is inherited here automatically.
				r.Route("/users/{id}", func(r chi.Router) {
					// Middleware stack for every /users/{id} endpoint (outermost → innermost):
					//   1. LoggingMiddleware       — outermost router (line 657)
					//   2. CORS                    — outermost router (line 658)
					//   3. Auth                    — /api group (line 744)
					//   4. AdminOnly               — /admin group (line 921)
					//   5. degradedAdminWriteGuard — /admin group (line 922), inherited
					//   6. ProtectedUserGuard      — this sub-router (below)
					//
					// When adding a new middleware, decide which layer it belongs to:
					//   - request-scoped, no auth needed → outermost router
					//   - authenticated user context → /api group
					//   - admin-only enforcement → /admin group
					//   - applies only to user-by-id mutations → this sub-router
					// L1: refuse non-GET/HEAD writes against protected users.
					r.Use(middleware.ProtectedUserGuard(userRepo, auditLogService, appLogger))

					r.Get("/", adminUserHandler.GetUserDetails)
					r.Patch("/", adminUserHandler.UpdateProfile) // Task 12
					r.Delete("/", adminUserHandler.DeleteUser)
					r.Post("/unlock", adminUserHandler.UnlockUser)
					r.Post("/disable", adminUserHandler.DisableUser)
					r.Post("/enable", adminUserHandler.EnableUser)
					r.Put("/role", adminUserHandler.ChangeUserRole)
					r.Post("/toggle-email-verification", adminUserHandler.ToggleEmailVerification)
					r.Post("/force-password-reset", adminUserHandler.ForcePasswordReset) // Task 12
					r.Post("/password", adminUserHandler.SetPassword)                    // v1.3.1: admin sets password directly
				})

				// User-created content management routes (admin only)
				r.Get("/user-created/wods", adminHandler.ListUserCreatedWODs)
				r.Post("/user-created/wods/{id}/copy-to-standard", adminHandler.CopyWODToStandard)
				r.Get("/user-created/movements", adminHandler.ListUserCreatedMovements)
				r.Post("/user-created/movements/{id}/copy-to-standard", adminHandler.CopyMovementToStandard)
				r.Get("/user-created/workouts", adminHandler.ListUserCreatedWorkouts)
				r.Post("/user-created/workouts/{id}/copy-to-standard", adminHandler.CopyWorkoutToStandard)

				// Organization management routes (admin only)
				r.Post("/organizations", orgHandler.CreateOrganization)
				r.Get("/organizations", orgHandler.ListOrganizations)
				r.Get("/organizations/{id}", orgHandler.GetOrganization)
				r.Put("/organizations/{id}", orgHandler.UpdateOrganization)
				r.Delete("/organizations/{id}", orgHandler.DeleteOrganization)

				// Class scheduling management routes (admin only)
				r.Route("/gyms/{gym_id}", func(r chi.Router) {
					// Location management
					r.Post("/locations", schedulingHandler.CreateLocation)
					r.Put("/locations/{id}", schedulingHandler.UpdateLocation)
					r.Delete("/locations/{id}", schedulingHandler.DeleteLocation)

					// Class template management
					r.Post("/templates", schedulingHandler.CreateTemplate)

					// Session management
					r.Post("/sessions", schedulingHandler.CreateSession)
					r.Put("/sessions/batch-workout", schedulingHandler.BatchUpdateSessionWorkout) // Must be before {id} route
					r.Put("/sessions/{id}", schedulingHandler.UpdateSession)
					r.Post("/sessions/{id}/cancel", schedulingHandler.CancelSession)

					// Coach management
					r.Post("/coaches", schedulingHandler.AssignCoach)
					r.Get("/coaches", schedulingHandler.ListCoaches)
					r.Delete("/coaches/{id}", schedulingHandler.UnassignCoach)

					// Phase 4: Document management (admin only)
					r.Post("/documents", phase4Handler.CreateDocument)
					r.Put("/documents/{id}", phase4Handler.UpdateDocument)
					r.Delete("/documents/{id}", phase4Handler.DeleteDocument)

					// Phase 4: Class package management (admin only)
					r.Post("/packages", phase4Handler.CreateClassPackage)
					r.Put("/packages/{id}", phase4Handler.UpdateClassPackage)
					r.Delete("/packages/{id}", phase4Handler.DeleteClassPackage)

					// Phase 4: User document management (admin only)
					r.Post("/user-documents/{id}/complete", phase4Handler.MarkDocumentCompleted)
					r.Post("/users/{user_id}/documents/init", phase4Handler.InitializeUserDocuments)

					// Phase 4: Credits management (admin only)
					r.Post("/users/{user_id}/credits", phase4Handler.PurchaseCredits)
				})

				// Class template management (by ID)
				r.Get("/scheduling/templates/{id}", schedulingHandler.GetTemplate)
				r.Put("/scheduling/templates/{id}", schedulingHandler.UpdateTemplate)
				r.Delete("/scheduling/templates/{id}", schedulingHandler.DeleteTemplate)
				r.Get("/scheduling/templates/{id}/preview-schedule", schedulingHandler.PreviewSchedule)
				r.Route("/scheduling/templates/{id}/slots", func(r chi.Router) {
					r.Post("/", schedulingHandler.CreateScheduleSlot)
					r.Get("/", schedulingHandler.ListScheduleSlots)
					r.Put("/{slot_id}", schedulingHandler.UpdateScheduleSlot)
					r.Delete("/{slot_id}", schedulingHandler.DeleteScheduleSlot)
				})

				// Template coach management (admin only)
				r.Get("/scheduling/templates/{id}/coaches", schedulingHandler.GetTemplateCoaches)
				r.Post("/scheduling/templates/{id}/coaches", schedulingHandler.AddTemplateCoach)
				r.Delete("/scheduling/templates/{id}/coaches/{user_id}", schedulingHandler.RemoveTemplateCoach)

				// Session roster and check-in (admin/coach routes)
				r.Get("/sessions/{session_id}/roster", schedulingHandler.GetSessionRoster)
				r.Post("/sessions/{session_id}/check-in/{reservation_id}", schedulingHandler.CheckInReservation)
				r.Post("/sessions/{session_id}/no-show/{reservation_id}", schedulingHandler.MarkNoShow)
				r.Post("/sessions/{session_id}/complete", schedulingHandler.CompleteSession)

				// Session coach management (admin only)
				r.Get("/sessions/{session_id}/coaches", schedulingHandler.GetSessionCoaches)
				r.Post("/sessions/{session_id}/coaches", schedulingHandler.AddSessionCoach)
				r.Delete("/sessions/{session_id}/coaches/{user_id}", schedulingHandler.RemoveSessionCoach)

				// User-organization assignment (admin only)
				r.Post("/users/{id}/organization", orgHandler.AssignUserToOrganization)
				r.Delete("/users/{id}/organization/{org_id}", orgHandler.RemoveUserFromOrganization)
				r.Get("/users/{id}/organizations", orgHandler.GetUserOrganizations)
				r.Get("/organizations/{id}/users", orgHandler.GetOrganizationUsers)

				// Subscription management routes (admin only)
				r.Route("/subscriptions", func(r chi.Router) {
					// List all subscriptions (must come before parameterized routes)
					r.Get("/users", subscriptionHandler.ListAllUserSubscriptions)
					r.Get("/organizations", subscriptionHandler.ListAllOrganizationSubscriptions)

					// Expiring and expired subscriptions (must come before parameterized routes)
					r.Get("/users/expiring", subscriptionHandler.ListExpiringUserSubscriptions)
					r.Get("/users/expired", subscriptionHandler.ListExpiredUserSubscriptions)
					r.Get("/organizations/expiring", subscriptionHandler.ListExpiringOrganizationSubscriptions)
					r.Get("/organizations/expired", subscriptionHandler.ListExpiredOrganizationSubscriptions)

					// User subscriptions
					r.Post("/user", subscriptionHandler.CreateUserSubscription)
					r.Get("/user/{user_id}", subscriptionHandler.GetUserSubscriptions)
					r.Post("/user/{id}/mark-paid", subscriptionHandler.MarkUserSubscriptionAsPaid)
					r.Post("/user/{id}/cancel", subscriptionHandler.CancelUserSubscription)
					r.Post("/user/{id}/set-permanent", subscriptionHandler.SetUserSubscriptionPermanent)

					// Organization subscriptions
					r.Post("/organization", subscriptionHandler.CreateOrganizationSubscription)
					r.Get("/organization/{org_id}", subscriptionHandler.GetOrganizationSubscriptions)
					r.Post("/organization/{id}/mark-paid", subscriptionHandler.MarkOrganizationSubscriptionAsPaid)
					r.Post("/organization/{id}/cancel", subscriptionHandler.CancelOrganizationSubscription)
					r.Post("/organization/{id}/set-permanent", subscriptionHandler.SetOrganizationSubscriptionPermanent)
				})
			})
		})
	})

	// Must be after the API routes, so that they take precedence
	if frontendExists {
		serveFrontend(r, frontendDir)
	}

	return &Server{Handler: r, Scheduler: appScheduler}
}

// serveFrontend serves the built web app. Unknown paths get index.html, where the
// client-side router handles them.
func serveFrontend(r chi.Router, frontendDir string) {
	fs := http.FileServer(http.Dir(frontendDir))
	r.Get("/*", func(w http.ResponseWriter, req *http.Request) {
		// Build the full file path
		filePath := filepath.Join(frontendDir, path.Clean("/"+req.URL.Path)) // Clean keeps ".." inside frontendDir

		// Check if the file exists
		if _, err := os.Stat(filePath); os.IsNotExist(err) { //nolint:gosec // G703: cleaned above
			// File doesn't exist, serve index.html for SPA routing
			http.ServeFile(w, req, filepath.Join(frontendDir, "index.html"))
			return
		}

		// File exists, serve it
		fs.ServeHTTP(w, req)
	})
}

// writeJSON writes a small JSON reply. A failed write means that the client has
// gone, so there is nobody left to tell.
func writeJSON(w io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(w, format, args...)
}

// FileServer conveniently sets up a http.FileServer handler to serve
// static files from a http.FileSystem.
func FileServer(r chi.Router, path string, root http.FileSystem) {
	if strings.ContainsAny(path, "{}*") {
		panic("FileServer does not permit URL parameters.")
	}

	fs := http.StripPrefix(path, http.FileServer(root))

	if path != "/" && path[len(path)-1] != '/' {
		r.Get(path, http.RedirectHandler(path+"/", http.StatusMovedPermanently).ServeHTTP)
		path += "/"
	}
	path += "*"

	r.Get(path, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Serve files only: http.FileServer would list a directory's contents
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		fs.ServeHTTP(w, r)
	}))
}
