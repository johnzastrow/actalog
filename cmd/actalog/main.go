// Package main is the entry point for ActaLog application
//
// @title           ActaLog API
// @version         0.22.0
// @description     ActaLog is a mobile-first CrossFit workout tracker API. It provides endpoints for user authentication, workout logging, movement tracking, personal records, and administrative functions.
// @termsOfService  https://actalog.com/terms/
//
// @contact.name   ActaLog Support
// @contact.url    https://github.com/johnzastrow/actalog/issues
// @contact.email  support@actalog.com
//
// @license.name  MIT
// @license.url   https://opensource.org/licenses/MIT
//
// @host      localhost:8080
// @BasePath  /api
//
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description JWT Bearer token. Format: "Bearer {token}"
//
// @tag.name auth
// @tag.description Authentication and authorization endpoints
//
// @tag.name users
// @tag.description User profile and settings management
//
// @tag.name workouts
// @tag.description Workout logging and history
//
// @tag.name movements
// @tag.description Movement/exercise definitions and management
//
// @tag.name wods
// @tag.description Workout of the Day management
//
// @tag.name templates
// @tag.description Workout template management
//
// @tag.name performance
// @tag.description Performance analytics and statistics
//
// @tag.name prs
// @tag.description Personal records tracking
//
// @tag.name notifications
// @tag.description User notifications and announcements
//
// @tag.name sessions
// @tag.description Session management
//
// @tag.name subscriptions
// @tag.description Subscription and billing management
//
// @tag.name organizations
// @tag.description Organization management
//
// @tag.name admin
// @tag.description Administrative operations (admin only)
//
// @tag.name import-export
// @tag.description Data import and export operations
//
// @tag.name backups
// @tag.description System backup and restore (admin only)
//
// @tag.name audit
// @tag.description Audit log operations
//
// @tag.name benchmark
// @tag.description System performance benchmarking
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/johnzastrow/actalog/configs"
	_ "github.com/johnzastrow/actalog/docs" // Swagger docs
	"github.com/johnzastrow/actalog/internal/protectedusers"
	"github.com/johnzastrow/actalog/internal/repository"
	"github.com/johnzastrow/actalog/internal/server"
	"github.com/johnzastrow/actalog/internal/service"
	"github.com/johnzastrow/actalog/pkg/logger"
	"github.com/johnzastrow/actalog/pkg/middleware"
	"github.com/johnzastrow/actalog/pkg/version"
	"github.com/joho/godotenv"

	// Database drivers
	_ "github.com/go-sql-driver/mysql" // MySQL/MariaDB
	_ "github.com/lib/pq"              // PostgreSQL
	_ "github.com/mattn/go-sqlite3"    // SQLite
)

func main() {
	startTime := time.Now()

	// Print startup banner with timestamp
	fmt.Println("============================================================")
	fmt.Printf("[%s] ActaLog Server Starting\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Println("============================================================")
	fmt.Println(version.String())

	// Log basic environment info for diagnostics
	hostname, _ := os.Hostname()
	fmt.Printf("[STARTUP] Hostname: %s\n", hostname)
	fmt.Printf("[STARTUP] Working Directory: %s\n", mustGetCwd())
	fmt.Printf("[STARTUP] Process ID: %d\n", os.Getpid())
	fmt.Println("[STARTUP] Loading configuration...")

	// Load .env file (ignore error if file doesn't exist)
	// In production, you should use actual environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("[STARTUP] No .env file found or error loading it, using environment variables or defaults")
	} else {
		fmt.Println("[STARTUP] ✓ .env file loaded")
	}

	// Load configuration
	cfg, err := configs.Load()
	if err != nil {
		log.Fatalf("[STARTUP] ✗ Failed to load configuration: %v", err)
	}
	fmt.Println("[STARTUP] ✓ Configuration loaded")
	if err := cfg.ValidateJWTSecret(); err != nil {
		log.Fatalf("[STARTUP] ✗ %v", err)
	}
	trustedProxies, err := middleware.ParseTrustedProxies(cfg.Server.TrustedProxies)
	if err != nil {
		log.Fatalf("[STARTUP] ✗ Invalid TRUSTED_PROXIES: %v", err)
	}

	// Initialize logger
	appLogger, err := logger.New(logger.Config{
		Level:      cfg.Logging.Level,
		Format:     cfg.Logging.Format,
		EnableFile: cfg.Logging.EnableFile,
		FilePath:   cfg.Logging.FilePath,
		MaxSizeMB:  cfg.Logging.MaxSizeMB,
		MaxBackups: cfg.Logging.MaxBackups,
	})
	if err != nil {
		log.Fatalf("[STARTUP] ✗ Failed to initialize logger: %v", err)
	}
	defer appLogger.Close()
	fmt.Println("[STARTUP] ✓ Logger initialized")

	// Log comprehensive configuration (without sensitive data)
	fmt.Println("------------------------------------------------------------")
	fmt.Println("[CONFIG] Application Settings:")
	appLogger.Info("Environment: %s", cfg.App.Environment)
	appLogger.Info("Log Level: %s", cfg.Logging.Level)
	if cfg.Logging.EnableFile {
		appLogger.Info("File logging: enabled (%s)", cfg.Logging.FilePath)
	} else {
		appLogger.Info("File logging: disabled (stdout only)")
	}

	// Database configuration (detailed for debugging)
	fmt.Println("[CONFIG] Database Settings:")
	appLogger.Info("Database Driver: %s", cfg.Database.Driver)
	if cfg.Database.Driver != "sqlite3" {
		appLogger.Info("Database Host: %s", cfg.Database.Host)
		appLogger.Info("Database Port: %d", cfg.Database.Port)
		appLogger.Info("Database Name: %s", cfg.Database.Database)
		appLogger.Info("Database User: %s", cfg.Database.User)
		if cfg.Database.Schema != "" {
			appLogger.Info("Database Schema: %s", cfg.Database.Schema)
		}
	} else {
		appLogger.Info("Database File: %s", cfg.Database.Database)
	}

	fmt.Println("[CONFIG] Server Settings:")
	appLogger.Info("Server Address: %s:%d", cfg.Server.Host, cfg.Server.Port)
	appLogger.Info("Allow Registration: %t", cfg.App.AllowRegistration)
	fmt.Println("------------------------------------------------------------")

	// Build database connection string
	dsn := repository.BuildDSN(
		cfg.Database.Driver,
		cfg.Database.Host,
		cfg.Database.Port,
		cfg.Database.User,
		cfg.Database.Password,
		cfg.Database.Database,
		cfg.Database.SSLMode,
		cfg.Database.Schema,
	)

	// Initialize database with connection pooling
	db, err := repository.InitDatabase(cfg.Database.Driver, dsn, cfg.Database)
	if err != nil {
		appLogger.Fatal("Failed to initialize database: %v", err)
	}
	defer db.Close()
	appLogger.Info("Database initialized successfully")

	// Admin subcommand dispatch — early-exit before the boot invariant check and
	// HTTP server bring-up. This intentionally runs before the boot invariant so
	// that 'verify-protected-users' and 'reapply-protected-migrations' work even
	// when the invariant would otherwise refuse to start the server.
	if len(os.Args) >= 2 && os.Args[1] == "admin" {
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: actalog admin <verify-protected-users|reapply-protected-migrations|force-edit-protected> [flags]")
			os.Exit(2)
		}
		switch os.Args[2] {
		case "verify-protected-users":
			verbose := hasFlag(os.Args[3:], "--verbose")
			os.Exit(AdminVerifyProtectedUsers(db, cfg.Database.Driver, verbose, os.Stdout))
		case "reapply-protected-migrations":
			confirm := hasFlag(os.Args[3:], "--confirm")
			if err := AdminReapplyProtectedMigrations(db, cfg.Database.Driver, confirm, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			// Write audit event. Build the minimal audit service inline — we are
			// in an early-exit path so the full service graph hasn't been wired.
			cliAuditRepo := repository.NewAuditLogRepository(db, cfg.Database.Driver)
			cliAuditSvc := service.NewAuditLogService(cliAuditRepo)
			if auditErr := cliAuditSvc.LogEvent(
				"protected_users_reapplied", nil, nil, nil, nil,
				map[string]interface{}{"source": "cli", "driver": cfg.Database.Driver},
			); auditErr != nil {
				fmt.Fprintf(os.Stderr, "warn: failed to write audit event: %v\n", auditErr)
			}
			os.Exit(0)
		case "force-edit-protected":
			// v1.3.2 break-glass CLI — operator escape hatch for editing
			// protected users. See docs/security/PROTECTED_USERS.md.
			opts := protectedusers.BreakGlassOptions{
				Stdin:   os.Stdin,
				Stdout:  os.Stderr,
				Confirm: hasFlag(os.Args[3:], "--confirm"),
				Email:   flagValue(os.Args[3:], "--email"),
				Field:   flagValue(os.Args[3:], "--field"),
				Value:   flagValue(os.Args[3:], "--value"),
			}
			if opts.Email == "" || opts.Field == "" {
				fmt.Fprintln(os.Stderr, "usage: actalog admin force-edit-protected --email <target> --field <password|email|name|role|account_disabled> [--value <v>] --confirm")
				os.Exit(2)
			}
			if err := protectedusers.AdminForceEditProtected(db, cfg.Database.Driver, opts); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			os.Exit(0)
		default:
			fmt.Fprintf(os.Stderr, "unknown admin subcommand: %s\n", os.Args[2])
			os.Exit(2)
		}
	}

	// Protected-user boot invariant. Fail-closed unless explicitly skipped
	// (which puts the binary into degraded mode — admin user-write endpoints
	// return 503, /health reports degraded, ERROR log every 60s).
	skipInvariant := os.Getenv("ACTALOG_SKIP_PROTECTED_INVARIANT") == "true"
	invariantReport, invariantErr := VerifyProtectedUserInvariant(db, cfg.Database.Driver)
	if invariantErr != nil {
		if !skipInvariant {
			appLogger.Error("protected-user invariant failed: %v", invariantErr)
			appLogger.Fatal(`Refusing to start. To recover (most → least disruptive):
  1) ./bin/actalog admin reapply-protected-migrations --confirm
  2) ./bin/actalog admin verify-protected-users --verbose
  3) scripts/recover/restore-protected-triggers.sh

Full runbook: docs/security/PROTECTED_USERS.md#recovery`)
		}
		appLogger.Error("protected-user invariant FAILED but ACTALOG_SKIP_PROTECTED_INVARIANT=true; entering degraded mode: %v", invariantErr)
		// server.New writes the audit event.
		go startDegradedHeartbeat(appLogger, invariantErr)
	} else {
		checksPassed := boolToInt(invariantReport.Check1TriggersExist) + boolToInt(invariantReport.Check2TriggersFire) + boolToInt(invariantReport.Check3ProtectedRowsExist)
		appLogger.Info("protected-user invariant: %d/3 hard checks passed (warnings: %d)", checksPassed, len(invariantReport.SoftWarnings))
		for _, w := range invariantReport.SoftWarnings {
			appLogger.Warn("protected-user invariant: %s", w)
		}
	}

	// Wire repositories, services, background jobs and routes
	app := server.New(server.Options{
		Config:         cfg,
		DB:             db,
		Logger:         appLogger,
		TrustedProxies: trustedProxies,
		DegradedCause:  invariantErr,
	})

	// Configure HTTP server
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      app.Handler,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	// Start server in a goroutine
	go func() {
		fmt.Println("============================================================")
		fmt.Printf("[%s] ✓ SERVER READY\n", time.Now().Format("2006-01-02 15:04:05"))
		fmt.Printf("[STARTUP] Total startup time: %v\n", time.Since(startTime))
		fmt.Printf("[STARTUP] Server listening on %s\n", addr)
		fmt.Println("============================================================")
		appLogger.Info("Server listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			appLogger.Fatal("Server failed to start: %v", err)
		}
	}()

	// Wait for interrupt signal to gracefully shut down the server
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	appLogger.Info("Shutting down server...")

	// Stop scheduler if running
	if app.Scheduler != nil {
		appLogger.Info("Stopping scheduler...")
		app.Scheduler.Stop()
	}

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		appLogger.Error("Server forced to shutdown: %v", err)
	}

	appLogger.Info("Server exited")
}

// mustGetCwd returns the current working directory or "unknown" if it fails
func mustGetCwd() string {
	cwd, err := os.Getwd()
	if err != nil {
		return "unknown"
	}
	return cwd
}

// boolToInt converts a bool to 0 or 1 for summing invariant check results.
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// startDegradedHeartbeat logs an ERROR every 60 seconds while the binary runs
// in protected-invariant-degraded mode, so alerting pipelines catch the state.
func startDegradedHeartbeat(l *logger.Logger, cause error) {
	ticker := time.NewTicker(60 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		l.Error("protected_invariant_degraded heartbeat: %v", cause)
	}
}

// hasFlag returns true if the given flag name appears in args as an exact
// match (e.g., "--confirm"). Does NOT support value-assignment forms
// like "--confirm=true". Sufficient for the two presence-only flags used
// by the admin subcommands; adopt a real flag library if more are added.
func hasFlag(args []string, name string) bool {
	for _, a := range args {
		if a == name {
			return true
		}
	}
	return false
}

// flagValue returns the value of --name in args, or "" if absent.
// Supports both "--name=value" and "--name value" forms.
func flagValue(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(a, name+"=") {
			return strings.TrimPrefix(a, name+"=")
		}
	}
	return ""
}
