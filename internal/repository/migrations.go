package repository

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Migration represents a database migration
type Migration struct {
	Version     string
	Description string
	Up          func(*sql.DB, string) error // Takes db and driver
	Down        func(*sql.DB, string) error // Takes db and driver
}

// migrations holds all database migrations in order
// NOTE: As of v0.5.0 (2025-11-19), the schema has been rebaselined with all features consolidated.
// The baseline schema includes all tables and features in database.go.
// No migrations from versions prior to 0.5.0 are supported.
var migrations = []Migration{
	{
		Version:     "0.5.0",
		Description: "Baseline schema (2025-11-19) - Complete ActaLog schema with all features",
		Up: func(db *sql.DB, driver string) error {
			// This migration is handled by createTables in database.go
			// The baseline schema includes:
			// - users (auth, email verification, account lockout, birthday)
			// - refresh_tokens (session management)
			// - password_resets (password recovery)
			// - email_verification_tokens (email verification)
			// - user_settings (preferences, units, theme)
			// - audit_logs (security audit trail with enhanced fields)
			// - movements (exercise definitions)
			// - workouts (workout templates)
			// - wods (WOD definitions with metadata)
			// - workout_movements (template movements with PR tracking)
			// - workout_wods (template WODs with scoring)
			// - user_workouts (workout instances - supports templates OR ad-hoc via workout_name)
			// - user_workout_movements (performance tracking for movements)
			// - user_workout_wods (performance tracking for WODs with PR flags)
			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			return fmt.Errorf("cannot rollback baseline migration")
		},
	},
	{
		Version:     "0.5.1",
		Description: "Add missing tables (refresh_tokens, user_settings, user_workout_movements, user_workout_wods) for existing databases",
		Up: func(db *sql.DB, driver string) error {
			// Check if refresh_tokens table exists
			hasRefreshTokens, err := checkTableExists(db, driver, "refresh_tokens")
			if err != nil {
				return fmt.Errorf("failed to check for refresh_tokens table: %w", err)
			}

			if !hasRefreshTokens {
				var createRefreshTokensSQL string
				switch driver {
				case "sqlite3":
					createRefreshTokensSQL = `
					CREATE TABLE IF NOT EXISTS refresh_tokens (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						user_id INTEGER NOT NULL,
						token TEXT UNIQUE NOT NULL,
						expires_at DATETIME NOT NULL,
						created_at DATETIME NOT NULL,
						revoked_at DATETIME,
						device_info TEXT,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					);
					CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_id ON refresh_tokens(user_id);
					CREATE INDEX IF NOT EXISTS idx_refresh_tokens_token ON refresh_tokens(token);`
				case "postgres":
					createRefreshTokensSQL = `
					CREATE TABLE IF NOT EXISTS refresh_tokens (
						id BIGSERIAL PRIMARY KEY,
						user_id BIGINT NOT NULL,
						token VARCHAR(255) UNIQUE NOT NULL,
						expires_at TIMESTAMP NOT NULL,
						created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						revoked_at TIMESTAMP,
						device_info TEXT,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					);
					CREATE INDEX IF NOT EXISTS idx_refresh_tokens_user_id ON refresh_tokens(user_id);
					CREATE INDEX IF NOT EXISTS idx_refresh_tokens_token ON refresh_tokens(token);`
				case "mysql":
					createRefreshTokensSQL = `
					CREATE TABLE IF NOT EXISTS refresh_tokens (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						user_id BIGINT NOT NULL,
						token VARCHAR(255) UNIQUE NOT NULL,
						expires_at DATETIME NOT NULL,
						created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
						revoked_at DATETIME,
						device_info TEXT,
						INDEX idx_refresh_tokens_user_id (user_id),
						INDEX idx_refresh_tokens_token (token),
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`
				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(createRefreshTokensSQL); err != nil {
					return fmt.Errorf("failed to create refresh_tokens table: %w", err)
				}
			}

			// Check if user_settings table exists
			hasUserSettings, err := checkTableExists(db, driver, "user_settings")
			if err != nil {
				return fmt.Errorf("failed to check for user_settings table: %w", err)
			}

			if !hasUserSettings {
				var createUserSettingsSQL string
				switch driver {
				case "sqlite3":
					createUserSettingsSQL = `
					CREATE TABLE IF NOT EXISTS user_settings (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						user_id INTEGER UNIQUE NOT NULL,
						notification_preferences TEXT,
						data_export_format TEXT DEFAULT 'json',
						theme TEXT DEFAULT 'light',
						weight_unit TEXT DEFAULT 'lbs',
						distance_unit TEXT DEFAULT 'meters',
						created_at DATETIME NOT NULL,
						updated_at DATETIME NOT NULL,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					);
					CREATE INDEX IF NOT EXISTS idx_user_settings_user_id ON user_settings(user_id);`
				case "postgres":
					createUserSettingsSQL = `
					CREATE TABLE IF NOT EXISTS user_settings (
						id BIGSERIAL PRIMARY KEY,
						user_id BIGINT UNIQUE NOT NULL,
						notification_preferences TEXT,
						data_export_format VARCHAR(50) DEFAULT 'json',
						theme VARCHAR(50) DEFAULT 'light',
						weight_unit VARCHAR(20) DEFAULT 'lbs',
						distance_unit VARCHAR(20) DEFAULT 'meters',
						created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					);
					CREATE INDEX IF NOT EXISTS idx_user_settings_user_id ON user_settings(user_id);`
				case "mysql":
					createUserSettingsSQL = `
					CREATE TABLE IF NOT EXISTS user_settings (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						user_id BIGINT UNIQUE NOT NULL,
						notification_preferences TEXT,
						data_export_format VARCHAR(50) DEFAULT 'json',
						theme VARCHAR(50) DEFAULT 'light',
						weight_unit VARCHAR(20) DEFAULT 'lbs',
						distance_unit VARCHAR(20) DEFAULT 'meters',
						created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
						INDEX idx_user_settings_user_id (user_id),
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`
				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(createUserSettingsSQL); err != nil {
					return fmt.Errorf("failed to create user_settings table: %w", err)
				}
			}

			// Check if user_workout_movements table exists
			hasUserWorkoutMovements, err := checkTableExists(db, driver, "user_workout_movements")
			if err != nil {
				return fmt.Errorf("failed to check for user_workout_movements table: %w", err)
			}

			if !hasUserWorkoutMovements {
				var createUserWorkoutMovementsSQL string
				switch driver {
				case "sqlite3":
					createUserWorkoutMovementsSQL = `
					CREATE TABLE IF NOT EXISTS user_workout_movements (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						user_workout_id INTEGER NOT NULL,
						movement_id INTEGER NOT NULL,
						sets INTEGER,
						reps INTEGER,
						weight REAL,
						time INTEGER,
						distance REAL,
						notes TEXT,
						order_index INTEGER NOT NULL DEFAULT 0,
						created_at DATETIME NOT NULL,
						updated_at DATETIME NOT NULL,
						is_pr INTEGER NOT NULL DEFAULT 0,
						FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE CASCADE,
						FOREIGN KEY (movement_id) REFERENCES movements(id) ON DELETE RESTRICT
					);
					CREATE INDEX IF NOT EXISTS idx_user_workout_movements_user_workout_id ON user_workout_movements(user_workout_id);
					CREATE INDEX IF NOT EXISTS idx_user_workout_movements_movement_id ON user_workout_movements(movement_id);`
				case "postgres":
					createUserWorkoutMovementsSQL = `
					CREATE TABLE IF NOT EXISTS user_workout_movements (
						id BIGSERIAL PRIMARY KEY,
						user_workout_id BIGINT NOT NULL,
						movement_id BIGINT NOT NULL,
						sets INTEGER,
						reps INTEGER,
						weight DOUBLE PRECISION,
						time INTEGER,
						distance DOUBLE PRECISION,
						notes TEXT,
						order_index INTEGER NOT NULL DEFAULT 0,
						created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						is_pr BOOLEAN NOT NULL DEFAULT FALSE,
						FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE CASCADE,
						FOREIGN KEY (movement_id) REFERENCES movements(id) ON DELETE RESTRICT
					);
					CREATE INDEX IF NOT EXISTS idx_user_workout_movements_user_workout_id ON user_workout_movements(user_workout_id);
					CREATE INDEX IF NOT EXISTS idx_user_workout_movements_movement_id ON user_workout_movements(movement_id);`
				case "mysql":
					createUserWorkoutMovementsSQL = `
					CREATE TABLE IF NOT EXISTS user_workout_movements (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						user_workout_id BIGINT NOT NULL,
						movement_id BIGINT NOT NULL,
						sets INTEGER,
						reps INTEGER,
						weight DOUBLE,
						time INTEGER,
						distance DOUBLE,
						notes TEXT,
						order_index INTEGER NOT NULL DEFAULT 0,
						created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
						is_pr BOOLEAN NOT NULL DEFAULT FALSE,
						INDEX idx_user_workout_movements_user_workout_id (user_workout_id),
						INDEX idx_user_workout_movements_movement_id (movement_id),
						FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE CASCADE,
						FOREIGN KEY (movement_id) REFERENCES movements(id) ON DELETE RESTRICT
					) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`
				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(createUserWorkoutMovementsSQL); err != nil {
					return fmt.Errorf("failed to create user_workout_movements table: %w", err)
				}
			}

			// Check if user_workout_wods table exists
			hasUserWorkoutWODs, err := checkTableExists(db, driver, "user_workout_wods")
			if err != nil {
				return fmt.Errorf("failed to check for user_workout_wods table: %w", err)
			}

			if !hasUserWorkoutWODs {
				var createUserWorkoutWODsSQL string
				switch driver {
				case "sqlite3":
					createUserWorkoutWODsSQL = `
					CREATE TABLE IF NOT EXISTS user_workout_wods (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						user_workout_id INTEGER NOT NULL,
						wod_id INTEGER NOT NULL,
						score_type TEXT,
						score_value TEXT,
						time_seconds INTEGER,
						rounds INTEGER,
						reps INTEGER,
						weight REAL,
						notes TEXT,
						order_index INTEGER NOT NULL DEFAULT 0,
						created_at DATETIME NOT NULL,
						updated_at DATETIME NOT NULL,
						is_pr INTEGER NOT NULL DEFAULT 0,
						FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE CASCADE,
						FOREIGN KEY (wod_id) REFERENCES wods(id) ON DELETE RESTRICT
					);
					CREATE INDEX IF NOT EXISTS idx_user_workout_wods_user_workout_id ON user_workout_wods(user_workout_id);
					CREATE INDEX IF NOT EXISTS idx_user_workout_wods_wod_id ON user_workout_wods(wod_id);`
				case "postgres":
					createUserWorkoutWODsSQL = `
					CREATE TABLE IF NOT EXISTS user_workout_wods (
						id BIGSERIAL PRIMARY KEY,
						user_workout_id BIGINT NOT NULL,
						wod_id BIGINT NOT NULL,
						score_type VARCHAR(50),
						score_value TEXT,
						time_seconds INTEGER,
						rounds INTEGER,
						reps INTEGER,
						weight DOUBLE PRECISION,
						notes TEXT,
						order_index INTEGER NOT NULL DEFAULT 0,
						created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						is_pr BOOLEAN NOT NULL DEFAULT FALSE,
						FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE CASCADE,
						FOREIGN KEY (wod_id) REFERENCES wods(id) ON DELETE RESTRICT
					);
					CREATE INDEX IF NOT EXISTS idx_user_workout_wods_user_workout_id ON user_workout_wods(user_workout_id);
					CREATE INDEX IF NOT EXISTS idx_user_workout_wods_wod_id ON user_workout_wods(wod_id);`
				case "mysql":
					createUserWorkoutWODsSQL = `
					CREATE TABLE IF NOT EXISTS user_workout_wods (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						user_workout_id BIGINT NOT NULL,
						wod_id BIGINT NOT NULL,
						score_type VARCHAR(50),
						score_value TEXT,
						time_seconds INTEGER,
						rounds INTEGER,
						reps INTEGER,
						weight DOUBLE,
						notes TEXT,
						order_index INTEGER NOT NULL DEFAULT 0,
						created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
						is_pr BOOLEAN NOT NULL DEFAULT FALSE,
						INDEX idx_user_workout_wods_user_workout_id (user_workout_id),
						INDEX idx_user_workout_wods_wod_id (wod_id),
						FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE CASCADE,
						FOREIGN KEY (wod_id) REFERENCES wods(id) ON DELETE RESTRICT
					) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`
				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(createUserWorkoutWODsSQL); err != nil {
					return fmt.Errorf("failed to create user_workout_wods table: %w", err)
				}
			}

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			if _, err := db.Exec("DROP TABLE IF EXISTS user_workout_wods"); err != nil {
				return err
			}
			if _, err := db.Exec("DROP TABLE IF EXISTS user_workout_movements"); err != nil {
				return err
			}
			if _, err := db.Exec("DROP TABLE IF EXISTS user_settings"); err != nil {
				return err
			}
			if _, err := db.Exec("DROP TABLE IF EXISTS refresh_tokens"); err != nil {
				return err
			}
			return nil
		},
	},
	{
		Version:     "0.5.2",
		Description: "Add data_change_logs table for audit trail of edits and deletes",
		Up: func(db *sql.DB, driver string) error {
			// Check if data_change_logs table exists
			hasDataChangeLogs, err := checkTableExists(db, driver, "data_change_logs")
			if err != nil {
				return fmt.Errorf("failed to check for data_change_logs table: %w", err)
			}

			if !hasDataChangeLogs {
				var createDataChangeLogsSQL string
				switch driver {
				case "sqlite3":
					createDataChangeLogsSQL = `
					CREATE TABLE IF NOT EXISTS data_change_logs (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						entity_type TEXT NOT NULL,
						entity_id INTEGER NOT NULL,
						entity_name TEXT NOT NULL,
						operation TEXT NOT NULL,
						user_id INTEGER NOT NULL,
						user_email TEXT NOT NULL,
						before_values TEXT,
						after_values TEXT,
						ip_address TEXT,
						user_agent TEXT,
						created_at DATETIME NOT NULL
					);
					CREATE INDEX IF NOT EXISTS idx_data_change_logs_entity ON data_change_logs(entity_type, entity_id);
					CREATE INDEX IF NOT EXISTS idx_data_change_logs_user_id ON data_change_logs(user_id);
					CREATE INDEX IF NOT EXISTS idx_data_change_logs_created_at ON data_change_logs(created_at);
					CREATE INDEX IF NOT EXISTS idx_data_change_logs_operation ON data_change_logs(operation);`
				case "postgres":
					createDataChangeLogsSQL = `
					CREATE TABLE IF NOT EXISTS data_change_logs (
						id BIGSERIAL PRIMARY KEY,
						entity_type VARCHAR(50) NOT NULL,
						entity_id BIGINT NOT NULL,
						entity_name VARCHAR(255) NOT NULL,
						operation VARCHAR(20) NOT NULL,
						user_id BIGINT NOT NULL,
						user_email VARCHAR(255) NOT NULL,
						before_values TEXT,
						after_values TEXT,
						ip_address VARCHAR(45),
						user_agent TEXT,
						created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
					);
					CREATE INDEX IF NOT EXISTS idx_data_change_logs_entity ON data_change_logs(entity_type, entity_id);
					CREATE INDEX IF NOT EXISTS idx_data_change_logs_user_id ON data_change_logs(user_id);
					CREATE INDEX IF NOT EXISTS idx_data_change_logs_created_at ON data_change_logs(created_at);
					CREATE INDEX IF NOT EXISTS idx_data_change_logs_operation ON data_change_logs(operation);`
				case "mysql":
					createDataChangeLogsSQL = `
					CREATE TABLE IF NOT EXISTS data_change_logs (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						entity_type VARCHAR(50) NOT NULL,
						entity_id BIGINT NOT NULL,
						entity_name VARCHAR(255) NOT NULL,
						operation VARCHAR(20) NOT NULL,
						user_id BIGINT NOT NULL,
						user_email VARCHAR(255) NOT NULL,
						before_values TEXT,
						after_values TEXT,
						ip_address VARCHAR(45),
						user_agent TEXT,
						created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
						INDEX idx_data_change_logs_entity (entity_type, entity_id),
						INDEX idx_data_change_logs_user_id (user_id),
						INDEX idx_data_change_logs_created_at (created_at),
						INDEX idx_data_change_logs_operation (operation)
					) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`
				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(createDataChangeLogsSQL); err != nil {
					return fmt.Errorf("failed to create data_change_logs table: %w", err)
				}
			}

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			if _, err := db.Exec("DROP TABLE IF EXISTS data_change_logs"); err != nil {
				return err
			}
			return nil
		},
	},
	{
		Version:     "0.6.0",
		Description: "Add organizations table and organization_id to users",
		Up: func(db *sql.DB, driver string) error {
			var createOrgSQL string
			var alterUsersSQL string

			switch driver {
			case "sqlite3":
				createOrgSQL = `
				CREATE TABLE IF NOT EXISTS organizations (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					name TEXT UNIQUE NOT NULL,
					description TEXT,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL
				);
				CREATE INDEX IF NOT EXISTS idx_organizations_name ON organizations(name);`

				alterUsersSQL = `ALTER TABLE users ADD COLUMN organization_id INTEGER REFERENCES organizations(id) ON DELETE SET NULL;`

			case "postgres":
				createOrgSQL = `
				CREATE TABLE IF NOT EXISTS organizations (
					id BIGSERIAL PRIMARY KEY,
					name VARCHAR(255) UNIQUE NOT NULL,
					description TEXT,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
				);
				CREATE INDEX IF NOT EXISTS idx_organizations_name ON organizations(name);`

				alterUsersSQL = `ALTER TABLE users ADD COLUMN organization_id BIGINT REFERENCES organizations(id) ON DELETE SET NULL;`

			case "mysql":
				createOrgSQL = `
				CREATE TABLE IF NOT EXISTS organizations (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					name VARCHAR(255) UNIQUE NOT NULL,
					description TEXT,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_organizations_name (name)
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`

				alterUsersSQL = `ALTER TABLE users ADD COLUMN organization_id BIGINT,
								ADD FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE SET NULL;`

			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			// Create organizations table
			if _, err := db.Exec(createOrgSQL); err != nil {
				return fmt.Errorf("failed to create organizations table: %w", err)
			}

			// Check if column already exists before adding
			hasColumn, err := checkColumnExists(db, driver, "users", "organization_id")
			if err != nil {
				return fmt.Errorf("failed to check for organization_id column: %w", err)
			}

			if !hasColumn {
				if _, err := db.Exec(alterUsersSQL); err != nil {
					return fmt.Errorf("failed to add organization_id to users: %w", err)
				}
			}

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// Drop organization_id column from users
			var dropColumnSQL string
			switch driver {
			case "sqlite3":
				return fmt.Errorf("SQLite does not support dropping columns easily")
			case "postgres", "mysql":
				dropColumnSQL = "ALTER TABLE users DROP COLUMN organization_id"
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(dropColumnSQL); err != nil {
				return err
			}

			// Drop organizations table
			if _, err := db.Exec("DROP TABLE IF EXISTS organizations"); err != nil {
				return err
			}

			return nil
		},
	},
	{
		Version:     "0.13.0",
		Description: "Migrate user-organization relationship from one-to-many to many-to-many",
		Up: func(db *sql.DB, driver string) error {
			// Check if user_organizations table already exists
			hasJunctionTable, err := checkTableExists(db, driver, "user_organizations")
			if err != nil {
				return fmt.Errorf("failed to check for user_organizations table: %w", err)
			}

			if hasJunctionTable {
				// Table already exists, check if we need to drop old column
				hasOldColumn, err := checkColumnExists(db, driver, "users", "organization_id")
				if err != nil {
					return fmt.Errorf("failed to check for organization_id column: %w", err)
				}

				if !hasOldColumn {
					// Migration already complete
					return nil
				}
				// Fall through to drop column
			} else {
				// Step 1: Create user_organizations junction table
				var createJunctionSQL string
				switch driver {
				case "sqlite3":
					createJunctionSQL = `
					CREATE TABLE IF NOT EXISTS user_organizations (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						user_id INTEGER NOT NULL,
						organization_id INTEGER NOT NULL,
						role TEXT DEFAULT 'member',
						joined_at DATETIME NOT NULL,
						created_at DATETIME NOT NULL,
						updated_at DATETIME NOT NULL,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
						FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE RESTRICT,
						UNIQUE(user_id, organization_id)
					);
					CREATE INDEX IF NOT EXISTS idx_user_orgs_user_id ON user_organizations(user_id);
					CREATE INDEX IF NOT EXISTS idx_user_orgs_org_id ON user_organizations(organization_id);
					CREATE INDEX IF NOT EXISTS idx_user_orgs_lookup ON user_organizations(user_id, organization_id);`

				case "postgres":
					createJunctionSQL = `
					CREATE TABLE IF NOT EXISTS user_organizations (
						id BIGSERIAL PRIMARY KEY,
						user_id BIGINT NOT NULL,
						organization_id BIGINT NOT NULL,
						role VARCHAR(50) DEFAULT 'member',
						joined_at TIMESTAMP NOT NULL,
						created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
						FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE RESTRICT,
						UNIQUE(user_id, organization_id)
					);
					CREATE INDEX IF NOT EXISTS idx_user_orgs_user_id ON user_organizations(user_id);
					CREATE INDEX IF NOT EXISTS idx_user_orgs_org_id ON user_organizations(organization_id);
					CREATE INDEX IF NOT EXISTS idx_user_orgs_lookup ON user_organizations(user_id, organization_id);`

				case "mysql":
					createJunctionSQL = `
					CREATE TABLE IF NOT EXISTS user_organizations (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						user_id BIGINT NOT NULL,
						organization_id BIGINT NOT NULL,
						role VARCHAR(50) DEFAULT 'member',
						joined_at DATETIME NOT NULL,
						created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
						INDEX idx_user_orgs_user_id (user_id),
						INDEX idx_user_orgs_org_id (organization_id),
						INDEX idx_user_orgs_lookup (user_id, organization_id),
						UNIQUE KEY unique_user_org (user_id, organization_id),
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
						FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE RESTRICT
					) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;`

				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(createJunctionSQL); err != nil {
					return fmt.Errorf("failed to create user_organizations table: %w", err)
				}

				// Step 2: Migrate existing data from users.organization_id to junction table
				var migrateQuery string
				now := time.Now()

				switch driver {
				case "sqlite3", "mysql":
					migrateQuery = `
					INSERT INTO user_organizations (user_id, organization_id, role, joined_at, created_at, updated_at)
					SELECT id, organization_id, 'member', created_at, ?, ?
					FROM users
					WHERE organization_id IS NOT NULL`
					_, err = db.Exec(migrateQuery, now, now)

				case "postgres":
					migrateQuery = `
					INSERT INTO user_organizations (user_id, organization_id, role, joined_at, created_at, updated_at)
					SELECT id, organization_id, 'member', created_at, $1, $2
					FROM users
					WHERE organization_id IS NOT NULL`
					_, err = db.Exec(migrateQuery, now, now)

				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if err != nil {
					return fmt.Errorf("failed to migrate organization data: %w", err)
				}

				// Step 3: Verify migration
				var countUsers, countJunction int64
				var countQuery string

				switch driver {
				case "sqlite3", "mysql":
					countQuery = "SELECT COUNT(*) FROM users WHERE organization_id IS NOT NULL"
				case "postgres":
					countQuery = "SELECT COUNT(*) FROM users WHERE organization_id IS NOT NULL"
				}

				if err := db.QueryRow(countQuery).Scan(&countUsers); err != nil {
					return fmt.Errorf("failed to count users with organizations: %w", err)
				}

				if err := db.QueryRow("SELECT COUNT(*) FROM user_organizations").Scan(&countJunction); err != nil {
					return fmt.Errorf("failed to count junction records: %w", err)
				}

				if countUsers != countJunction {
					return fmt.Errorf("migration verification failed: expected %d records, got %d", countUsers, countJunction)
				}

				fmt.Printf("✓ Migrated %d organization assignments to junction table\n", countJunction)
			}

			// Step 4: Drop organization_id column from users table
			hasOldColumn, err := checkColumnExists(db, driver, "users", "organization_id")
			if err != nil {
				return fmt.Errorf("failed to check for organization_id column: %w", err)
			}

			if hasOldColumn {
				switch driver {
				case "sqlite3":
					// SQLite doesn't support DROP COLUMN, need to rebuild table
					// Get all columns except organization_id
					rows, err := db.Query("PRAGMA table_info(users)")
					if err != nil {
						return fmt.Errorf("failed to get users table info: %w", err)
					}

					var columns []string
					for rows.Next() {
						var cid int
						var name, colType string
						var notnull, pk int
						var dfltValue sql.NullString

						if err := rows.Scan(&cid, &name, &colType, &notnull, &dfltValue, &pk); err != nil {
							rows.Close()
							return fmt.Errorf("failed to scan column info: %w", err)
						}

						if name != "organization_id" {
							columns = append(columns, name)
						}
					}
					rows.Close()

					// Build column list for new table
					columnList := ""
					for i, col := range columns {
						if i > 0 {
							columnList += ", "
						}
						columnList += col
					}

					// Rebuild table without organization_id
					rebuildSQL := fmt.Sprintf(`
						BEGIN TRANSACTION;

						CREATE TABLE users_new (
							id INTEGER PRIMARY KEY AUTOINCREMENT,
							email TEXT UNIQUE NOT NULL,
							password_hash TEXT NOT NULL,
							name TEXT NOT NULL,
							profile_image TEXT,
							birthday DATE,
							role TEXT NOT NULL DEFAULT 'user',
							email_verified INTEGER NOT NULL DEFAULT 0,
							email_verified_at DATETIME,
							verification_token TEXT,
							verification_token_expires_at DATETIME,
							reset_token TEXT,
							reset_token_expires_at DATETIME,
							failed_login_attempts INTEGER NOT NULL DEFAULT 0,
							locked_at DATETIME,
							locked_until DATETIME,
							account_disabled INTEGER NOT NULL DEFAULT 0,
							disabled_at DATETIME,
							disabled_by_user_id INTEGER,
							disable_reason TEXT,
							created_at DATETIME NOT NULL,
							updated_at DATETIME NOT NULL,
							last_login_at DATETIME,
							FOREIGN KEY (disabled_by_user_id) REFERENCES users(id) ON DELETE SET NULL
						);

						INSERT INTO users_new (%s)
						SELECT %s FROM users;

						DROP TABLE users;

						ALTER TABLE users_new RENAME TO users;

						CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users(email);
						CREATE INDEX IF NOT EXISTS idx_users_role ON users(role);

						COMMIT;
					`, columnList, columnList)

					if _, err := db.Exec(rebuildSQL); err != nil {
						return fmt.Errorf("failed to rebuild users table: %w", err)
					}

				case "postgres":
					dropColumnSQL := "ALTER TABLE users DROP COLUMN organization_id"
					if _, err := db.Exec(dropColumnSQL); err != nil {
						return fmt.Errorf("failed to drop organization_id column: %w", err)
					}

				case "mysql":
					// MySQL requires dropping the foreign key constraint first
					// Find the foreign key constraint name
					var constraintName sql.NullString
					err := db.QueryRow(`
						SELECT CONSTRAINT_NAME
						FROM information_schema.KEY_COLUMN_USAGE
						WHERE TABLE_SCHEMA = DATABASE()
						AND TABLE_NAME = 'users'
						AND COLUMN_NAME = 'organization_id'
						AND REFERENCED_TABLE_NAME IS NOT NULL
					`).Scan(&constraintName)

					if err != nil && err != sql.ErrNoRows {
						return fmt.Errorf("failed to find foreign key constraint: %w", err)
					}

					// Drop foreign key if it exists
					if constraintName.Valid {
						dropFKSQL := fmt.Sprintf("ALTER TABLE users DROP FOREIGN KEY %s", constraintName.String)
						if _, err := db.Exec(dropFKSQL); err != nil {
							return fmt.Errorf("failed to drop foreign key constraint: %w", err)
						}
					}

					// Now drop the column
					dropColumnSQL := "ALTER TABLE users DROP COLUMN organization_id"
					if _, err := db.Exec(dropColumnSQL); err != nil {
						return fmt.Errorf("failed to drop organization_id column: %w", err)
					}

				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				fmt.Println("✓ Dropped organization_id column from users table")
			}

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// Step 1: Re-add organization_id column to users
			hasColumn, err := checkColumnExists(db, driver, "users", "organization_id")
			if err != nil {
				return fmt.Errorf("failed to check for organization_id column: %w", err)
			}

			if !hasColumn {
				var addColumnSQL string
				switch driver {
				case "sqlite3":
					addColumnSQL = `ALTER TABLE users ADD COLUMN organization_id INTEGER REFERENCES organizations(id) ON DELETE SET NULL`
				case "postgres":
					addColumnSQL = `ALTER TABLE users ADD COLUMN organization_id BIGINT REFERENCES organizations(id) ON DELETE SET NULL`
				case "mysql":
					addColumnSQL = `ALTER TABLE users ADD COLUMN organization_id BIGINT,
									ADD FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE SET NULL`
				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(addColumnSQL); err != nil {
					return fmt.Errorf("failed to add organization_id column: %w", err)
				}
			}

			// Step 2: Copy data back (takes first organization only)
			// WARNING: This loses data for users in multiple organizations
			var copyDataSQL string
			switch driver {
			case "sqlite3", "mysql":
				copyDataSQL = `
					UPDATE users SET organization_id = (
						SELECT organization_id FROM user_organizations
						WHERE user_organizations.user_id = users.id
						LIMIT 1
					)`
			case "postgres":
				copyDataSQL = `
					UPDATE users SET organization_id = (
						SELECT organization_id FROM user_organizations
						WHERE user_organizations.user_id = users.id
						LIMIT 1
					)`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(copyDataSQL); err != nil {
				return fmt.Errorf("failed to copy organization data back: %w", err)
			}

			// Step 3: Drop junction table
			if _, err := db.Exec("DROP TABLE IF EXISTS user_organizations"); err != nil {
				return fmt.Errorf("failed to drop user_organizations table: %w", err)
			}

			fmt.Println("⚠️  WARNING: Rollback complete but data loss occurred for users in multiple organizations")
			return nil
		},
	},
	{
		Version:     "0.14.0",
		Description: "Add subscription billing system with user and organization subscriptions",
		Up: func(db *sql.DB, driver string) error {
			// Check if tables already exist
			hasUserSubs, err := checkTableExists(db, driver, "user_subscriptions")
			if err != nil {
				return fmt.Errorf("failed to check for user_subscriptions table: %w", err)
			}
			if hasUserSubs {
				fmt.Println("✓ user_subscriptions table already exists, skipping creation")
			}

			hasOrgSubs, err := checkTableExists(db, driver, "organization_subscriptions")
			if err != nil {
				return fmt.Errorf("failed to check for organization_subscriptions table: %w", err)
			}
			if hasOrgSubs {
				fmt.Println("✓ organization_subscriptions table already exists, skipping creation")
			}

			// Step 1: Create user_subscriptions table
			if !hasUserSubs {
				var createUserSubsSQL string
				switch driver {
				case "sqlite3":
					createUserSubsSQL = `
					CREATE TABLE user_subscriptions (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						user_id INTEGER NOT NULL,
						subscription_type TEXT NOT NULL CHECK(subscription_type IN ('free', 'monthly', 'annual')),
						status TEXT NOT NULL CHECK(status IN ('active', 'expired', 'cancelled')),
						is_permanent_free INTEGER NOT NULL DEFAULT 0,
						start_date DATETIME NOT NULL,
						end_date DATETIME,
						last_payment_date DATETIME,
						next_billing_date DATETIME,
						cancelled_at DATETIME,
						cancelled_reason TEXT,
						notes TEXT,
						created_at DATETIME NOT NULL,
						updated_at DATETIME NOT NULL,
						created_by_user_id INTEGER,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
						FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL
					);
					CREATE INDEX idx_user_subscriptions_user_id ON user_subscriptions(user_id);
					CREATE INDEX idx_user_subscriptions_status ON user_subscriptions(status);
					CREATE INDEX idx_user_subscriptions_next_billing ON user_subscriptions(next_billing_date);
					`
				case "postgres":
					createUserSubsSQL = `
					CREATE TABLE user_subscriptions (
						id BIGSERIAL PRIMARY KEY,
						user_id BIGINT NOT NULL,
						subscription_type VARCHAR(20) NOT NULL CHECK(subscription_type IN ('free', 'monthly', 'annual')),
						status VARCHAR(20) NOT NULL CHECK(status IN ('active', 'expired', 'cancelled')),
						is_permanent_free BOOLEAN NOT NULL DEFAULT FALSE,
						start_date TIMESTAMP NOT NULL,
						end_date TIMESTAMP,
						last_payment_date TIMESTAMP,
						next_billing_date TIMESTAMP,
						cancelled_at TIMESTAMP,
						cancelled_reason TEXT,
						notes TEXT,
						created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						created_by_user_id BIGINT,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
						FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL
					);
					CREATE INDEX idx_user_subscriptions_user_id ON user_subscriptions(user_id);
					CREATE INDEX idx_user_subscriptions_status ON user_subscriptions(status);
					CREATE INDEX idx_user_subscriptions_next_billing ON user_subscriptions(next_billing_date);
					`
				case "mysql":
					createUserSubsSQL = `
					CREATE TABLE user_subscriptions (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						user_id BIGINT NOT NULL,
						subscription_type VARCHAR(20) NOT NULL,
						status VARCHAR(20) NOT NULL,
						is_permanent_free BOOLEAN NOT NULL DEFAULT FALSE,
						start_date DATETIME NOT NULL,
						end_date DATETIME,
						last_payment_date DATETIME,
						next_billing_date DATETIME,
						cancelled_at DATETIME,
						cancelled_reason TEXT,
						notes TEXT,
						created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
						created_by_user_id BIGINT,
						INDEX idx_user_subscriptions_user_id (user_id),
						INDEX idx_user_subscriptions_status (status),
						INDEX idx_user_subscriptions_next_billing (next_billing_date),
						CONSTRAINT chk_user_sub_type CHECK (subscription_type IN ('free', 'monthly', 'annual')),
						CONSTRAINT chk_user_status CHECK (status IN ('active', 'expired', 'cancelled')),
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
						FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL
					) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
					`
				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(createUserSubsSQL); err != nil {
					return fmt.Errorf("failed to create user_subscriptions table: %w", err)
				}
				fmt.Println("✓ Created user_subscriptions table")
			}

			// Step 2: Create organization_subscriptions table
			if !hasOrgSubs {
				var createOrgSubsSQL string
				switch driver {
				case "sqlite3":
					createOrgSubsSQL = `
					CREATE TABLE organization_subscriptions (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						organization_id INTEGER NOT NULL,
						subscription_type TEXT NOT NULL CHECK(subscription_type IN ('free', 'monthly', 'annual')),
						status TEXT NOT NULL CHECK(status IN ('active', 'expired', 'cancelled')),
						is_permanent_free INTEGER NOT NULL DEFAULT 0,
						start_date DATETIME NOT NULL,
						end_date DATETIME,
						last_payment_date DATETIME,
						next_billing_date DATETIME,
						cancelled_at DATETIME,
						cancelled_reason TEXT,
						notes TEXT,
						created_at DATETIME NOT NULL,
						updated_at DATETIME NOT NULL,
						created_by_user_id INTEGER,
						FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
						FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL
					);
					CREATE INDEX idx_org_subscriptions_org_id ON organization_subscriptions(organization_id);
					CREATE INDEX idx_org_subscriptions_status ON organization_subscriptions(status);
					CREATE INDEX idx_org_subscriptions_next_billing ON organization_subscriptions(next_billing_date);
					`
				case "postgres":
					createOrgSubsSQL = `
					CREATE TABLE organization_subscriptions (
						id BIGSERIAL PRIMARY KEY,
						organization_id BIGINT NOT NULL,
						subscription_type VARCHAR(20) NOT NULL CHECK(subscription_type IN ('free', 'monthly', 'annual')),
						status VARCHAR(20) NOT NULL CHECK(status IN ('active', 'expired', 'cancelled')),
						is_permanent_free BOOLEAN NOT NULL DEFAULT FALSE,
						start_date TIMESTAMP NOT NULL,
						end_date TIMESTAMP,
						last_payment_date TIMESTAMP,
						next_billing_date TIMESTAMP,
						cancelled_at TIMESTAMP,
						cancelled_reason TEXT,
						notes TEXT,
						created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
						created_by_user_id BIGINT,
						FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
						FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL
					);
					CREATE INDEX idx_org_subscriptions_org_id ON organization_subscriptions(organization_id);
					CREATE INDEX idx_org_subscriptions_status ON organization_subscriptions(status);
					CREATE INDEX idx_org_subscriptions_next_billing ON organization_subscriptions(next_billing_date);
					`
				case "mysql":
					createOrgSubsSQL = `
					CREATE TABLE organization_subscriptions (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						organization_id BIGINT NOT NULL,
						subscription_type VARCHAR(20) NOT NULL,
						status VARCHAR(20) NOT NULL,
						is_permanent_free BOOLEAN NOT NULL DEFAULT FALSE,
						start_date DATETIME NOT NULL,
						end_date DATETIME,
						last_payment_date DATETIME,
						next_billing_date DATETIME,
						cancelled_at DATETIME,
						cancelled_reason TEXT,
						notes TEXT,
						created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
						updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
						created_by_user_id BIGINT,
						INDEX idx_org_subscriptions_org_id (organization_id),
						INDEX idx_org_subscriptions_status (status),
						INDEX idx_org_subscriptions_next_billing (next_billing_date),
						CONSTRAINT chk_org_sub_type CHECK (subscription_type IN ('free', 'monthly', 'annual')),
						CONSTRAINT chk_org_status CHECK (status IN ('active', 'expired', 'cancelled')),
						FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
						FOREIGN KEY (created_by_user_id) REFERENCES users(id) ON DELETE SET NULL
					) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
					`
				default:
					return fmt.Errorf("unsupported database driver: %s", driver)
				}

				if _, err := db.Exec(createOrgSubsSQL); err != nil {
					return fmt.Errorf("failed to create organization_subscriptions table: %w", err)
				}
				fmt.Println("✓ Created organization_subscriptions table")
			}

			// Step 3: Seed existing users with permanent free subscriptions (backward compatibility)
			// This ensures all existing users maintain full access
			var seedQuery string
			now := time.Now()

			switch driver {
			case "sqlite3":
				seedQuery = rebindQuery(`
					INSERT INTO user_subscriptions (user_id, subscription_type, status, is_permanent_free, start_date, created_at, updated_at)
					SELECT id, 'free', 'active', 1, ?, ?, ?
					FROM users
					WHERE NOT EXISTS (
						SELECT 1 FROM user_subscriptions WHERE user_subscriptions.user_id = users.id
					)
				`)
			case "postgres":
				seedQuery = `
					INSERT INTO user_subscriptions (user_id, subscription_type, status, is_permanent_free, start_date, created_at, updated_at)
					SELECT id, 'free', 'active', TRUE, $1, $2, $3
					FROM users
					WHERE NOT EXISTS (
						SELECT 1 FROM user_subscriptions WHERE user_subscriptions.user_id = users.id
					)
				`
			case "mysql":
				seedQuery = rebindQuery(`
					INSERT INTO user_subscriptions (user_id, subscription_type, status, is_permanent_free, start_date, created_at, updated_at)
					SELECT id, 'free', 'active', TRUE, ?, ?, ?
					FROM users
					WHERE NOT EXISTS (
						SELECT 1 FROM user_subscriptions WHERE user_subscriptions.user_id = users.id
					)
				`)
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			result, err := db.Exec(seedQuery, now, now, now)
			if err != nil {
				return fmt.Errorf("failed to seed user subscriptions: %w", err)
			}

			rowsAffected, err := result.RowsAffected()
			if err != nil {
				return fmt.Errorf("failed to get rows affected: %w", err)
			}

			fmt.Printf("✓ Seeded %d existing users with permanent free subscriptions\n", rowsAffected)

			// Step 4: Verify seeding
			var userCount, subCount int64
			if err := db.QueryRow("SELECT COUNT(*) FROM users").Scan(&userCount); err != nil {
				return fmt.Errorf("failed to count users: %w", err)
			}
			if err := db.QueryRow("SELECT COUNT(*) FROM user_subscriptions").Scan(&subCount); err != nil {
				return fmt.Errorf("failed to count subscriptions: %w", err)
			}

			fmt.Printf("✓ Verification: %d users, %d subscriptions\n", userCount, subCount)

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// Drop subscription tables (WARNING: Data loss)
			if _, err := db.Exec("DROP TABLE IF EXISTS organization_subscriptions"); err != nil {
				return fmt.Errorf("failed to drop organization_subscriptions: %w", err)
			}
			if _, err := db.Exec("DROP TABLE IF EXISTS user_subscriptions"); err != nil {
				return fmt.Errorf("failed to drop user_subscriptions: %w", err)
			}

			fmt.Println("⚠️  WARNING: Subscription data has been deleted")
			return nil
		},
	},
	{
		Version:     "0.15.0",
		Description: "Add notifications table for gym-wide notification system",
		Up: func(db *sql.DB, driver string) error {
			// Check if notifications table already exists
			hasNotifications, err := checkTableExists(db, driver, "notifications")
			if err != nil {
				return fmt.Errorf("failed to check for notifications table: %w", err)
			}
			if hasNotifications {
				fmt.Println("✓ notifications table already exists, skipping creation")
				return nil
			}

			// Create notifications table
			var createNotificationsSQL string
			switch driver {
			case "sqlite3":
				createNotificationsSQL = `
				CREATE TABLE notifications (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL,
					organization_id INTEGER,
					type TEXT NOT NULL,
					title TEXT NOT NULL,
					message TEXT NOT NULL,
					data TEXT,
					read_at DATETIME,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				);
				CREATE INDEX idx_notifications_user_id ON notifications(user_id);
				CREATE INDEX idx_notifications_user_read ON notifications(user_id, read_at);
				CREATE INDEX idx_notifications_created_at ON notifications(created_at DESC);
				CREATE INDEX idx_notifications_type ON notifications(type);
				`
			case "postgres":
				createNotificationsSQL = `
				CREATE TABLE notifications (
					id BIGSERIAL PRIMARY KEY,
					user_id BIGINT NOT NULL,
					organization_id BIGINT,
					type VARCHAR(50) NOT NULL,
					title VARCHAR(255) NOT NULL,
					message TEXT NOT NULL,
					data JSONB,
					read_at TIMESTAMP,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				);
				CREATE INDEX idx_notifications_user_id ON notifications(user_id);
				CREATE INDEX idx_notifications_user_read ON notifications(user_id, read_at);
				CREATE INDEX idx_notifications_created_at ON notifications(created_at DESC);
				CREATE INDEX idx_notifications_type ON notifications(type);
				`
			case "mysql":
				createNotificationsSQL = `
				CREATE TABLE notifications (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					user_id BIGINT NOT NULL,
					organization_id BIGINT,
					type VARCHAR(50) NOT NULL,
					title VARCHAR(255) NOT NULL,
					message TEXT NOT NULL,
					data JSON,
					read_at DATETIME,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_notifications_user_id (user_id),
					INDEX idx_notifications_user_read (user_id, read_at),
					INDEX idx_notifications_created_at (created_at DESC),
					INDEX idx_notifications_type (type),
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createNotificationsSQL); err != nil {
				return fmt.Errorf("failed to create notifications table: %w", err)
			}
			fmt.Println("✓ Created notifications table")

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			if _, err := db.Exec("DROP TABLE IF EXISTS notifications"); err != nil {
				return fmt.Errorf("failed to drop notifications table: %w", err)
			}
			fmt.Println("⚠️  WARNING: Notifications data has been deleted")
			return nil
		},
	},
	{
		Version:     "0.16.0",
		Description: "Add notification_likes table for liking notifications",
		Up: func(db *sql.DB, driver string) error {
			// Check if notification_likes table already exists
			hasNotificationLikes, err := checkTableExists(db, driver, "notification_likes")
			if err != nil {
				return fmt.Errorf("failed to check for notification_likes table: %w", err)
			}
			if hasNotificationLikes {
				fmt.Println("✓ notification_likes table already exists, skipping creation")
				return nil
			}

			// Create notification_likes table
			var createNotificationLikesSQL string
			switch driver {
			case "sqlite3":
				createNotificationLikesSQL = `
				CREATE TABLE notification_likes (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					notification_id INTEGER NOT NULL,
					user_id INTEGER NOT NULL,
					created_at DATETIME NOT NULL,
					FOREIGN KEY (notification_id) REFERENCES notifications(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					UNIQUE (notification_id, user_id)
				);
				CREATE INDEX idx_notification_likes_notification_id ON notification_likes(notification_id);
				CREATE INDEX idx_notification_likes_user_id ON notification_likes(user_id);
				`
			case "postgres":
				createNotificationLikesSQL = `
				CREATE TABLE notification_likes (
					id BIGSERIAL PRIMARY KEY,
					notification_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (notification_id) REFERENCES notifications(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					UNIQUE (notification_id, user_id)
				);
				CREATE INDEX idx_notification_likes_notification_id ON notification_likes(notification_id);
				CREATE INDEX idx_notification_likes_user_id ON notification_likes(user_id);
				`
			case "mysql":
				createNotificationLikesSQL = `
				CREATE TABLE notification_likes (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					notification_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					INDEX idx_notification_likes_notification_id (notification_id),
					INDEX idx_notification_likes_user_id (user_id),
					UNIQUE KEY unique_user_notification_like (notification_id, user_id),
					FOREIGN KEY (notification_id) REFERENCES notifications(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createNotificationLikesSQL); err != nil {
				return fmt.Errorf("failed to create notification_likes table: %w", err)
			}
			fmt.Println("✓ Created notification_likes table")

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			if _, err := db.Exec("DROP TABLE IF EXISTS notification_likes"); err != nil {
				return fmt.Errorf("failed to drop notification_likes table: %w", err)
			}
			fmt.Println("⚠️  WARNING: Notification likes data has been deleted")
			return nil
		},
	},
	{
		Version:     "0.17.0",
		Description: "Add missing indexes to audit_logs table for query optimization",
		Up: func(db *sql.DB, driver string) error {
			// Add index on target_user_id for queries filtering by affected user
			var createTargetUserIDIndex string
			switch driver {
			case "sqlite3":
				createTargetUserIDIndex = `CREATE INDEX IF NOT EXISTS idx_audit_logs_target_user_id ON audit_logs(target_user_id)`
			case "postgres":
				createTargetUserIDIndex = `CREATE INDEX IF NOT EXISTS idx_audit_logs_target_user_id ON audit_logs(target_user_id)`
			case "mysql":
				// MySQL doesn't support IF NOT EXISTS for indexes, need to check first
				var count int
				err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.statistics
					WHERE table_schema = DATABASE() AND table_name = 'audit_logs' AND index_name = 'idx_audit_logs_target_user_id'`).Scan(&count)
				if err != nil {
					return fmt.Errorf("failed to check for existing index: %w", err)
				}
				if count == 0 {
					createTargetUserIDIndex = `CREATE INDEX idx_audit_logs_target_user_id ON audit_logs(target_user_id)`
				}
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if createTargetUserIDIndex != "" {
				if _, err := db.Exec(createTargetUserIDIndex); err != nil {
					return fmt.Errorf("failed to create idx_audit_logs_target_user_id: %w", err)
				}
				fmt.Println("✓ Created idx_audit_logs_target_user_id index")
			}

			// Add composite index for common query pattern (user_id, event_type, created_at)
			var createCompositeIndex string
			switch driver {
			case "sqlite3":
				createCompositeIndex = `CREATE INDEX IF NOT EXISTS idx_audit_logs_user_event ON audit_logs(user_id, event_type, created_at)`
			case "postgres":
				createCompositeIndex = `CREATE INDEX IF NOT EXISTS idx_audit_logs_user_event ON audit_logs(user_id, event_type, created_at)`
			case "mysql":
				var count int
				err := db.QueryRow(`SELECT COUNT(*) FROM information_schema.statistics
					WHERE table_schema = DATABASE() AND table_name = 'audit_logs' AND index_name = 'idx_audit_logs_user_event'`).Scan(&count)
				if err != nil {
					return fmt.Errorf("failed to check for existing index: %w", err)
				}
				if count == 0 {
					createCompositeIndex = `CREATE INDEX idx_audit_logs_user_event ON audit_logs(user_id, event_type, created_at)`
				}
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if createCompositeIndex != "" {
				if _, err := db.Exec(createCompositeIndex); err != nil {
					return fmt.Errorf("failed to create idx_audit_logs_user_event: %w", err)
				}
				fmt.Println("✓ Created idx_audit_logs_user_event composite index")
			}

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			if _, err := db.Exec("DROP INDEX IF EXISTS idx_audit_logs_target_user_id"); err != nil {
				// MySQL syntax differs
				if driver == "mysql" {
					if _, err := db.Exec("DROP INDEX idx_audit_logs_target_user_id ON audit_logs"); err != nil {
						fmt.Printf("⚠️  Warning: could not drop idx_audit_logs_target_user_id: %v\n", err)
					}
				} else {
					fmt.Printf("⚠️  Warning: could not drop idx_audit_logs_target_user_id: %v\n", err)
				}
			}
			if _, err := db.Exec("DROP INDEX IF EXISTS idx_audit_logs_user_event"); err != nil {
				if driver == "mysql" {
					if _, err := db.Exec("DROP INDEX idx_audit_logs_user_event ON audit_logs"); err != nil {
						fmt.Printf("⚠️  Warning: could not drop idx_audit_logs_user_event: %v\n", err)
					}
				} else {
					fmt.Printf("⚠️  Warning: could not drop idx_audit_logs_user_event: %v\n", err)
				}
			}
			fmt.Println("⚠️  Removed audit_logs optimization indexes")
			return nil
		},
	},
	{
		Version:     "0.18.0",
		Description: "Add email_logs table for email audit trail",
		Up: func(db *sql.DB, driver string) error {
			// Check if email_logs table already exists
			hasEmailLogs, err := checkTableExists(db, driver, "email_logs")
			if err != nil {
				return fmt.Errorf("failed to check for email_logs table: %w", err)
			}
			if hasEmailLogs {
				fmt.Println("✓ email_logs table already exists, skipping creation")
				return nil
			}

			// Create email_logs table
			var createEmailLogsSQL string
			switch driver {
			case "sqlite3":
				createEmailLogsSQL = `
				CREATE TABLE email_logs (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					recipient_email TEXT NOT NULL,
					email_type TEXT NOT NULL,
					subject TEXT NOT NULL,
					success INTEGER NOT NULL DEFAULT 0,
					error_message TEXT,
					debug_info TEXT,
					sent_by_user_id INTEGER,
					created_at DATETIME NOT NULL,
					FOREIGN KEY (sent_by_user_id) REFERENCES users(id) ON DELETE SET NULL
				);
				CREATE INDEX idx_email_logs_type ON email_logs(email_type);
				CREATE INDEX idx_email_logs_recipient ON email_logs(recipient_email);
				CREATE INDEX idx_email_logs_created_at ON email_logs(created_at DESC);
				CREATE INDEX idx_email_logs_success ON email_logs(success);
				`
			case "postgres":
				createEmailLogsSQL = `
				CREATE TABLE email_logs (
					id BIGSERIAL PRIMARY KEY,
					recipient_email VARCHAR(255) NOT NULL,
					email_type VARCHAR(50) NOT NULL,
					subject VARCHAR(500) NOT NULL,
					success BOOLEAN NOT NULL DEFAULT FALSE,
					error_message TEXT,
					debug_info TEXT,
					sent_by_user_id BIGINT,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (sent_by_user_id) REFERENCES users(id) ON DELETE SET NULL
				);
				CREATE INDEX idx_email_logs_type ON email_logs(email_type);
				CREATE INDEX idx_email_logs_recipient ON email_logs(recipient_email);
				CREATE INDEX idx_email_logs_created_at ON email_logs(created_at DESC);
				CREATE INDEX idx_email_logs_success ON email_logs(success);
				`
			case "mysql":
				createEmailLogsSQL = `
				CREATE TABLE email_logs (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					recipient_email VARCHAR(255) NOT NULL,
					email_type VARCHAR(50) NOT NULL,
					subject VARCHAR(500) NOT NULL,
					success BOOLEAN NOT NULL DEFAULT FALSE,
					error_message TEXT,
					debug_info TEXT,
					sent_by_user_id BIGINT,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					INDEX idx_email_logs_type (email_type),
					INDEX idx_email_logs_recipient (recipient_email),
					INDEX idx_email_logs_created_at (created_at DESC),
					INDEX idx_email_logs_success (success),
					FOREIGN KEY (sent_by_user_id) REFERENCES users(id) ON DELETE SET NULL
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createEmailLogsSQL); err != nil {
				return fmt.Errorf("failed to create email_logs table: %w", err)
			}
			fmt.Println("✓ Created email_logs table")

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			if _, err := db.Exec("DROP TABLE IF EXISTS email_logs"); err != nil {
				return fmt.Errorf("failed to drop email_logs table: %w", err)
			}
			fmt.Println("⚠️  WARNING: Email logs data has been deleted")
			return nil
		},
	},
	{
		Version:     "0.19.0",
		Description: "Add timezone column to user_settings table",
		Up: func(db *sql.DB, driver string) error {
			// Check if timezone column already exists
			hasTimezone, err := checkColumnExists(db, driver, "user_settings", "timezone")
			if err != nil {
				return fmt.Errorf("failed to check for timezone column: %w", err)
			}
			if hasTimezone {
				fmt.Println("✓ timezone column already exists in user_settings, skipping")
				return nil
			}

			// Add timezone column with default value
			var alterSQL string
			switch driver {
			case "sqlite3":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN timezone TEXT DEFAULT 'America/New_York'`
			case "postgres":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN timezone VARCHAR(50) DEFAULT 'America/New_York'`
			case "mysql":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN timezone VARCHAR(50) DEFAULT 'America/New_York'`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(alterSQL); err != nil {
				return fmt.Errorf("failed to add timezone column: %w", err)
			}
			fmt.Println("✓ Added timezone column to user_settings table")

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// SQLite doesn't support DROP COLUMN easily, so we skip it
			switch driver {
			case "postgres", "mysql":
				if _, err := db.Exec("ALTER TABLE user_settings DROP COLUMN timezone"); err != nil {
					return fmt.Errorf("failed to drop timezone column: %w", err)
				}
				fmt.Println("✓ Dropped timezone column from user_settings")
			case "sqlite3":
				fmt.Println("⚠️  SQLite does not support DROP COLUMN, timezone column remains")
			}
			return nil
		},
	},
	{
		Version:     "0.20.0",
		Description: "Add admin_user_event_notifications column to user_settings for admin email preferences",
		Up: func(db *sql.DB, driver string) error {
			// Check if column already exists
			hasColumn, err := checkColumnExists(db, driver, "user_settings", "admin_user_event_notifications")
			if err != nil {
				return fmt.Errorf("failed to check for admin_user_event_notifications column: %w", err)
			}
			if hasColumn {
				fmt.Println("✓ admin_user_event_notifications column already exists in user_settings, skipping")
				return nil
			}

			// Add column with default value TRUE (admins receive notifications by default)
			var alterSQL string
			switch driver {
			case "sqlite3":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN admin_user_event_notifications INTEGER NOT NULL DEFAULT 1`
			case "postgres":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN admin_user_event_notifications BOOLEAN NOT NULL DEFAULT TRUE`
			case "mysql":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN admin_user_event_notifications BOOLEAN NOT NULL DEFAULT TRUE`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(alterSQL); err != nil {
				return fmt.Errorf("failed to add admin_user_event_notifications column: %w", err)
			}
			fmt.Println("✓ Added admin_user_event_notifications column to user_settings table")

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			switch driver {
			case "postgres", "mysql":
				if _, err := db.Exec("ALTER TABLE user_settings DROP COLUMN admin_user_event_notifications"); err != nil {
					return fmt.Errorf("failed to drop admin_user_event_notifications column: %w", err)
				}
				fmt.Println("✓ Dropped admin_user_event_notifications column from user_settings")
			case "sqlite3":
				fmt.Println("⚠️  SQLite does not support DROP COLUMN, admin_user_event_notifications column remains")
			}
			return nil
		},
	},
	{
		Version:     "0.21.0",
		Description: "Add font_family column to user_settings for customizable fonts",
		Up: func(db *sql.DB, driver string) error {
			// Check if column already exists
			hasColumn, err := checkColumnExists(db, driver, "user_settings", "font_family")
			if err != nil {
				return fmt.Errorf("failed to check for font_family column: %w", err)
			}
			if hasColumn {
				fmt.Println("✓ font_family column already exists in user_settings, skipping")
				return nil
			}

			// Add column with default value 'system' (uses native OS fonts)
			var alterSQL string
			switch driver {
			case "sqlite3":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN font_family TEXT DEFAULT 'system'`
			case "postgres":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN font_family VARCHAR(50) DEFAULT 'system'`
			case "mysql":
				alterSQL = `ALTER TABLE user_settings ADD COLUMN font_family VARCHAR(50) DEFAULT 'system'`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(alterSQL); err != nil {
				return fmt.Errorf("failed to add font_family column: %w", err)
			}
			fmt.Println("✓ Added font_family column to user_settings table")

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			switch driver {
			case "postgres", "mysql":
				if _, err := db.Exec("ALTER TABLE user_settings DROP COLUMN font_family"); err != nil {
					return fmt.Errorf("failed to drop font_family column: %w", err)
				}
				fmt.Println("✓ Dropped font_family column from user_settings")
			case "sqlite3":
				fmt.Println("⚠️  SQLite does not support DROP COLUMN, font_family column remains")
			}
			return nil
		},
	},
	{
		Version:     "0.22.0",
		Description: "Add benchmark_data table for API benchmarking",
		Up: func(db *sql.DB, driver string) error {
			// Check if table already exists
			hasTable, err := checkTableExists(db, driver, "benchmark_data")
			if err != nil {
				return fmt.Errorf("failed to check for benchmark_data table: %w", err)
			}
			if hasTable {
				fmt.Println("✓ benchmark_data table already exists, skipping creation")
				return nil
			}

			var createSQL string
			switch driver {
			case "sqlite3":
				createSQL = `
				CREATE TABLE benchmark_data (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					test_key TEXT NOT NULL,
					test_value TEXT,
					num_value REAL DEFAULT 0,
					int_value INTEGER DEFAULT 0,
					bool_value INTEGER DEFAULT 0,
					created_by INTEGER NOT NULL,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE CASCADE
				);
				CREATE INDEX idx_benchmark_data_test_key ON benchmark_data(test_key);
				CREATE INDEX idx_benchmark_data_created_by ON benchmark_data(created_by);
				`
			case "postgres":
				createSQL = `
				CREATE TABLE benchmark_data (
					id BIGSERIAL PRIMARY KEY,
					test_key VARCHAR(255) NOT NULL,
					test_value TEXT,
					num_value DOUBLE PRECISION DEFAULT 0,
					int_value INTEGER DEFAULT 0,
					bool_value BOOLEAN DEFAULT FALSE,
					created_by BIGINT NOT NULL,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE CASCADE
				);
				CREATE INDEX idx_benchmark_data_test_key ON benchmark_data(test_key);
				CREATE INDEX idx_benchmark_data_created_by ON benchmark_data(created_by);
				`
			case "mysql":
				createSQL = `
				CREATE TABLE benchmark_data (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					test_key VARCHAR(255) NOT NULL,
					test_value TEXT,
					num_value DOUBLE DEFAULT 0,
					int_value INTEGER DEFAULT 0,
					bool_value BOOLEAN DEFAULT FALSE,
					created_by BIGINT NOT NULL,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_benchmark_data_test_key (test_key),
					INDEX idx_benchmark_data_created_by (created_by),
					FOREIGN KEY (created_by) REFERENCES users(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createSQL); err != nil {
				return fmt.Errorf("failed to create benchmark_data table: %w", err)
			}
			fmt.Println("✓ Created benchmark_data table")

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			if _, err := db.Exec("DROP TABLE IF EXISTS benchmark_data"); err != nil {
				return fmt.Errorf("failed to drop benchmark_data table: %w", err)
			}
			fmt.Println("✓ Dropped benchmark_data table")
			return nil
		},
	},
	// Migration 0.23.0: Add extended fields to benchmark_data for stress testing
	{
		Version:     "0.23.0",
		Description: "Add extended benchmark_data fields for stress testing",
		Up: func(db *sql.DB, driver string) error {
			var alterSQL string

			switch driver {
			case "sqlite3":
				// SQLite requires separate ALTER TABLE statements for each column
				alterStatements := []string{
					`ALTER TABLE benchmark_data ADD COLUMN large_text TEXT DEFAULT ''`,
					`ALTER TABLE benchmark_data ADD COLUMN json_blob TEXT DEFAULT ''`,
					`ALTER TABLE benchmark_data ADD COLUMN extra_float REAL DEFAULT 0`,
					`ALTER TABLE benchmark_data ADD COLUMN extra_int INTEGER DEFAULT 0`,
					`ALTER TABLE benchmark_data ADD COLUMN category TEXT DEFAULT ''`,
					`ALTER TABLE benchmark_data ADD COLUMN priority INTEGER DEFAULT 0`,
				}
				for _, stmt := range alterStatements {
					if _, err := db.Exec(stmt); err != nil {
						// Ignore "duplicate column" errors for idempotency
						if !strings.Contains(err.Error(), "duplicate column") {
							return fmt.Errorf("failed to add column: %w", err)
						}
					}
				}
				// Add indexes for new columns
				db.Exec(`CREATE INDEX IF NOT EXISTS idx_benchmark_data_category ON benchmark_data(category)`)
				db.Exec(`CREATE INDEX IF NOT EXISTS idx_benchmark_data_priority ON benchmark_data(priority)`)
			case "postgres":
				alterSQL = `
				ALTER TABLE benchmark_data
					ADD COLUMN IF NOT EXISTS large_text TEXT DEFAULT '',
					ADD COLUMN IF NOT EXISTS json_blob TEXT DEFAULT '',
					ADD COLUMN IF NOT EXISTS extra_float DOUBLE PRECISION DEFAULT 0,
					ADD COLUMN IF NOT EXISTS extra_int INTEGER DEFAULT 0,
					ADD COLUMN IF NOT EXISTS category VARCHAR(100) DEFAULT '',
					ADD COLUMN IF NOT EXISTS priority INTEGER DEFAULT 0;
				CREATE INDEX IF NOT EXISTS idx_benchmark_data_category ON benchmark_data(category);
				CREATE INDEX IF NOT EXISTS idx_benchmark_data_priority ON benchmark_data(priority);
				`
				if _, err := db.Exec(alterSQL); err != nil {
					return fmt.Errorf("failed to alter benchmark_data table: %w", err)
				}
			case "mysql":
				// MySQL doesn't have IF NOT EXISTS for columns, check individually
				alterStatements := []string{
					`ALTER TABLE benchmark_data ADD COLUMN large_text TEXT`,
					`ALTER TABLE benchmark_data ADD COLUMN json_blob TEXT`,
					`ALTER TABLE benchmark_data ADD COLUMN extra_float DOUBLE DEFAULT 0`,
					`ALTER TABLE benchmark_data ADD COLUMN extra_int INT DEFAULT 0`,
					`ALTER TABLE benchmark_data ADD COLUMN category VARCHAR(100) DEFAULT ''`,
					`ALTER TABLE benchmark_data ADD COLUMN priority INT DEFAULT 0`,
				}
				for _, stmt := range alterStatements {
					db.Exec(stmt) // Ignore errors for existing columns
				}
				db.Exec(`CREATE INDEX idx_benchmark_data_category ON benchmark_data(category)`)
				db.Exec(`CREATE INDEX idx_benchmark_data_priority ON benchmark_data(priority)`)
			}

			fmt.Println("✓ Added extended benchmark_data columns")
			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// SQLite doesn't support DROP COLUMN easily, skip for SQLite
			switch driver {
			case "postgres":
				db.Exec(`ALTER TABLE benchmark_data DROP COLUMN IF EXISTS large_text, DROP COLUMN IF EXISTS json_blob, DROP COLUMN IF EXISTS extra_float, DROP COLUMN IF EXISTS extra_int, DROP COLUMN IF EXISTS category, DROP COLUMN IF EXISTS priority`)
			case "mysql":
				db.Exec(`ALTER TABLE benchmark_data DROP COLUMN large_text, DROP COLUMN json_blob, DROP COLUMN extra_float, DROP COLUMN extra_int, DROP COLUMN category, DROP COLUMN priority`)
			}
			fmt.Println("✓ Removed extended benchmark_data columns")
			return nil
		},
	},
	{
		Version:     "0.24.0",
		Description: "Add RPE (Rate of Perceived Exertion) columns to user workout performance tables",
		Up: func(db *sql.DB, driver string) error {
			switch driver {
			case "sqlite3":
				// SQLite requires separate ALTER TABLE statements for each column
				alterStatements := []string{
					`ALTER TABLE user_workout_movements ADD COLUMN rpe INTEGER`,
					`ALTER TABLE user_workout_wods ADD COLUMN rpe INTEGER`,
				}
				for _, stmt := range alterStatements {
					if _, err := db.Exec(stmt); err != nil {
						// Ignore "duplicate column" errors for idempotency
						if !strings.Contains(err.Error(), "duplicate column") {
							return fmt.Errorf("failed to add RPE column: %w", err)
						}
					}
				}
			case "postgres":
				alterSQL := `
				ALTER TABLE user_workout_movements ADD COLUMN IF NOT EXISTS rpe INTEGER;
				ALTER TABLE user_workout_wods ADD COLUMN IF NOT EXISTS rpe INTEGER;
				`
				if _, err := db.Exec(alterSQL); err != nil {
					return fmt.Errorf("failed to add RPE columns: %w", err)
				}
			case "mysql":
				// MySQL doesn't have IF NOT EXISTS for columns, check individually
				alterStatements := []string{
					`ALTER TABLE user_workout_movements ADD COLUMN rpe INT`,
					`ALTER TABLE user_workout_wods ADD COLUMN rpe INT`,
				}
				for _, stmt := range alterStatements {
					db.Exec(stmt) // Ignore errors for existing columns
				}
			}

			fmt.Println("✓ Added RPE columns to user_workout_movements and user_workout_wods tables")
			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// SQLite doesn't support DROP COLUMN easily, skip for SQLite
			switch driver {
			case "postgres":
				db.Exec(`ALTER TABLE user_workout_movements DROP COLUMN IF EXISTS rpe`)
				db.Exec(`ALTER TABLE user_workout_wods DROP COLUMN IF EXISTS rpe`)
			case "mysql":
				db.Exec(`ALTER TABLE user_workout_movements DROP COLUMN rpe`)
				db.Exec(`ALTER TABLE user_workout_wods DROP COLUMN rpe`)
			}
			fmt.Println("✓ Removed RPE columns")
			return nil
		},
	},
	{
		Version:     "0.25.0",
		Description: "Add instructions column to workout_movements and workout_wods for template item instructions",
		Up: func(db *sql.DB, driver string) error {
			switch driver {
			case "sqlite3":
				alterStatements := []string{
					`ALTER TABLE workout_movements ADD COLUMN instructions TEXT DEFAULT ''`,
					`ALTER TABLE workout_wods ADD COLUMN instructions TEXT DEFAULT ''`,
				}
				for _, stmt := range alterStatements {
					if _, err := db.Exec(stmt); err != nil {
						// Ignore "duplicate column" errors for idempotency
						if !strings.Contains(err.Error(), "duplicate column") {
							return fmt.Errorf("failed to add instructions column: %w", err)
						}
					}
				}
			case "postgres":
				alterSQL := `
				ALTER TABLE workout_movements ADD COLUMN IF NOT EXISTS instructions TEXT DEFAULT '';
				ALTER TABLE workout_wods ADD COLUMN IF NOT EXISTS instructions TEXT DEFAULT '';
				`
				if _, err := db.Exec(alterSQL); err != nil {
					return fmt.Errorf("failed to add instructions columns: %w", err)
				}
			case "mysql":
				alterStatements := []string{
					`ALTER TABLE workout_movements ADD COLUMN instructions TEXT`,
					`ALTER TABLE workout_wods ADD COLUMN instructions TEXT`,
				}
				for _, stmt := range alterStatements {
					db.Exec(stmt) // Ignore errors for existing columns
				}
			}

			fmt.Println("✓ Added instructions columns to workout_movements and workout_wods tables")
			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			switch driver {
			case "postgres":
				db.Exec(`ALTER TABLE workout_movements DROP COLUMN IF EXISTS instructions`)
				db.Exec(`ALTER TABLE workout_wods DROP COLUMN IF EXISTS instructions`)
			case "mysql":
				db.Exec(`ALTER TABLE workout_movements DROP COLUMN instructions`)
				db.Exec(`ALTER TABLE workout_wods DROP COLUMN instructions`)
			}
			fmt.Println("✓ Removed instructions columns")
			return nil
		},
	},
	{
		Version:     "0.26.0",
		Description: "Add class scheduling system with locations, templates, sessions, coaches, and reservations",
		Up: func(db *sql.DB, driver string) error {
			// Step 1: Create gym_locations table
			var createGymLocationsSQL string
			switch driver {
			case "sqlite3":
				createGymLocationsSQL = `
				CREATE TABLE IF NOT EXISTS gym_locations (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					organization_id INTEGER NOT NULL,
					name TEXT NOT NULL,
					description TEXT,
					address TEXT,
					capacity INTEGER DEFAULT 0,
					is_active INTEGER NOT NULL DEFAULT 1,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				);
				CREATE INDEX IF NOT EXISTS idx_gym_locations_org_id ON gym_locations(organization_id);
				CREATE INDEX IF NOT EXISTS idx_gym_locations_active ON gym_locations(is_active);
				`
			case "postgres":
				createGymLocationsSQL = `
				CREATE TABLE IF NOT EXISTS gym_locations (
					id BIGSERIAL PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					address TEXT,
					capacity INTEGER DEFAULT 0,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				);
				CREATE INDEX IF NOT EXISTS idx_gym_locations_org_id ON gym_locations(organization_id);
				CREATE INDEX IF NOT EXISTS idx_gym_locations_active ON gym_locations(is_active);
				`
			case "mysql":
				createGymLocationsSQL = `
				CREATE TABLE IF NOT EXISTS gym_locations (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					address TEXT,
					capacity INTEGER DEFAULT 0,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_gym_locations_org_id (organization_id),
					INDEX idx_gym_locations_active (is_active),
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createGymLocationsSQL); err != nil {
				return fmt.Errorf("failed to create gym_locations table: %w", err)
			}
			fmt.Println("✓ Created gym_locations table")

			// Step 2: Create class_templates table
			var createClassTemplatesSQL string
			switch driver {
			case "sqlite3":
				createClassTemplatesSQL = `
				CREATE TABLE IF NOT EXISTS class_templates (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					organization_id INTEGER NOT NULL,
					name TEXT NOT NULL,
					description TEXT,
					workout_id INTEGER,
					duration_minutes INTEGER NOT NULL DEFAULT 60,
					default_capacity INTEGER NOT NULL DEFAULT 20,
					color TEXT DEFAULT '#00bcd4',
					is_active INTEGER NOT NULL DEFAULT 1,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE SET NULL
				);
				CREATE INDEX IF NOT EXISTS idx_class_templates_org_id ON class_templates(organization_id);
				CREATE INDEX IF NOT EXISTS idx_class_templates_active ON class_templates(is_active);
				`
			case "postgres":
				createClassTemplatesSQL = `
				CREATE TABLE IF NOT EXISTS class_templates (
					id BIGSERIAL PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					workout_id BIGINT,
					duration_minutes INTEGER NOT NULL DEFAULT 60,
					default_capacity INTEGER NOT NULL DEFAULT 20,
					color VARCHAR(20) DEFAULT '#00bcd4',
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE SET NULL
				);
				CREATE INDEX IF NOT EXISTS idx_class_templates_org_id ON class_templates(organization_id);
				CREATE INDEX IF NOT EXISTS idx_class_templates_active ON class_templates(is_active);
				`
			case "mysql":
				createClassTemplatesSQL = `
				CREATE TABLE IF NOT EXISTS class_templates (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					workout_id BIGINT,
					duration_minutes INTEGER NOT NULL DEFAULT 60,
					default_capacity INTEGER NOT NULL DEFAULT 20,
					color VARCHAR(20) DEFAULT '#00bcd4',
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_class_templates_org_id (organization_id),
					INDEX idx_class_templates_active (is_active),
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE SET NULL
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createClassTemplatesSQL); err != nil {
				return fmt.Errorf("failed to create class_templates table: %w", err)
			}
			fmt.Println("✓ Created class_templates table")

			// Step 3: Create schedule_slots table (recurring time patterns)
			var createScheduleSlotsSQL string
			switch driver {
			case "sqlite3":
				createScheduleSlotsSQL = `
				CREATE TABLE IF NOT EXISTS schedule_slots (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					template_id INTEGER NOT NULL,
					location_id INTEGER,
					day_of_week INTEGER NOT NULL,
					start_time TEXT NOT NULL,
					override_capacity INTEGER,
					is_active INTEGER NOT NULL DEFAULT 1,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (template_id) REFERENCES class_templates(id) ON DELETE CASCADE,
					FOREIGN KEY (location_id) REFERENCES gym_locations(id) ON DELETE SET NULL,
					CHECK (day_of_week >= 0 AND day_of_week <= 6)
				);
				CREATE INDEX IF NOT EXISTS idx_schedule_slots_template_id ON schedule_slots(template_id);
				CREATE INDEX IF NOT EXISTS idx_schedule_slots_day ON schedule_slots(day_of_week);
				CREATE INDEX IF NOT EXISTS idx_schedule_slots_active ON schedule_slots(is_active);
				`
			case "postgres":
				createScheduleSlotsSQL = `
				CREATE TABLE IF NOT EXISTS schedule_slots (
					id BIGSERIAL PRIMARY KEY,
					template_id BIGINT NOT NULL,
					location_id BIGINT,
					day_of_week INTEGER NOT NULL CHECK (day_of_week >= 0 AND day_of_week <= 6),
					start_time TIME NOT NULL,
					override_capacity INTEGER,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (template_id) REFERENCES class_templates(id) ON DELETE CASCADE,
					FOREIGN KEY (location_id) REFERENCES gym_locations(id) ON DELETE SET NULL
				);
				CREATE INDEX IF NOT EXISTS idx_schedule_slots_template_id ON schedule_slots(template_id);
				CREATE INDEX IF NOT EXISTS idx_schedule_slots_day ON schedule_slots(day_of_week);
				CREATE INDEX IF NOT EXISTS idx_schedule_slots_active ON schedule_slots(is_active);
				`
			case "mysql":
				createScheduleSlotsSQL = `
				CREATE TABLE IF NOT EXISTS schedule_slots (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					template_id BIGINT NOT NULL,
					location_id BIGINT,
					day_of_week INTEGER NOT NULL,
					start_time TIME NOT NULL,
					override_capacity INTEGER,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_schedule_slots_template_id (template_id),
					INDEX idx_schedule_slots_day (day_of_week),
					INDEX idx_schedule_slots_active (is_active),
					CONSTRAINT chk_day_of_week CHECK (day_of_week >= 0 AND day_of_week <= 6),
					FOREIGN KEY (template_id) REFERENCES class_templates(id) ON DELETE CASCADE,
					FOREIGN KEY (location_id) REFERENCES gym_locations(id) ON DELETE SET NULL
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createScheduleSlotsSQL); err != nil {
				return fmt.Errorf("failed to create schedule_slots table: %w", err)
			}
			fmt.Println("✓ Created schedule_slots table")

			// Step 4: Create coach_assignments table (per-gym coach role)
			var createCoachAssignmentsSQL string
			switch driver {
			case "sqlite3":
				createCoachAssignmentsSQL = `
				CREATE TABLE IF NOT EXISTS coach_assignments (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					organization_id INTEGER NOT NULL,
					user_id INTEGER NOT NULL,
					is_active INTEGER NOT NULL DEFAULT 1,
					assigned_at DATETIME NOT NULL,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					UNIQUE(organization_id, user_id)
				);
				CREATE INDEX IF NOT EXISTS idx_coach_assignments_org_id ON coach_assignments(organization_id);
				CREATE INDEX IF NOT EXISTS idx_coach_assignments_user_id ON coach_assignments(user_id);
				CREATE INDEX IF NOT EXISTS idx_coach_assignments_active ON coach_assignments(is_active);
				`
			case "postgres":
				createCoachAssignmentsSQL = `
				CREATE TABLE IF NOT EXISTS coach_assignments (
					id BIGSERIAL PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					assigned_at TIMESTAMP NOT NULL,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					UNIQUE(organization_id, user_id)
				);
				CREATE INDEX IF NOT EXISTS idx_coach_assignments_org_id ON coach_assignments(organization_id);
				CREATE INDEX IF NOT EXISTS idx_coach_assignments_user_id ON coach_assignments(user_id);
				CREATE INDEX IF NOT EXISTS idx_coach_assignments_active ON coach_assignments(is_active);
				`
			case "mysql":
				createCoachAssignmentsSQL = `
				CREATE TABLE IF NOT EXISTS coach_assignments (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					assigned_at DATETIME NOT NULL,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_coach_assignments_org_id (organization_id),
					INDEX idx_coach_assignments_user_id (user_id),
					INDEX idx_coach_assignments_active (is_active),
					UNIQUE KEY unique_org_user (organization_id, user_id),
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createCoachAssignmentsSQL); err != nil {
				return fmt.Errorf("failed to create coach_assignments table: %w", err)
			}
			fmt.Println("✓ Created coach_assignments table")

			// Step 5: Create class_sessions table (actual scheduled instances)
			var createClassSessionsSQL string
			switch driver {
			case "sqlite3":
				createClassSessionsSQL = `
				CREATE TABLE IF NOT EXISTS class_sessions (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					organization_id INTEGER NOT NULL,
					template_id INTEGER,
					location_id INTEGER,
					name TEXT NOT NULL,
					description TEXT,
					workout_id INTEGER,
					start_time DATETIME NOT NULL,
					end_time DATETIME NOT NULL,
					capacity INTEGER NOT NULL DEFAULT 20,
					status TEXT NOT NULL DEFAULT 'scheduled',
					cancelled_at DATETIME,
					cancelled_reason TEXT,
					completed_at DATETIME,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (template_id) REFERENCES class_templates(id) ON DELETE SET NULL,
					FOREIGN KEY (location_id) REFERENCES gym_locations(id) ON DELETE SET NULL,
					FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE SET NULL,
					CHECK (status IN ('scheduled', 'in_progress', 'completed', 'cancelled'))
				);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_org_id ON class_sessions(organization_id);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_template_id ON class_sessions(template_id);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_start_time ON class_sessions(start_time);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_status ON class_sessions(status);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_date_range ON class_sessions(organization_id, start_time, end_time);
				`
			case "postgres":
				createClassSessionsSQL = `
				CREATE TABLE IF NOT EXISTS class_sessions (
					id BIGSERIAL PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					template_id BIGINT,
					location_id BIGINT,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					workout_id BIGINT,
					start_time TIMESTAMP NOT NULL,
					end_time TIMESTAMP NOT NULL,
					capacity INTEGER NOT NULL DEFAULT 20,
					status VARCHAR(20) NOT NULL DEFAULT 'scheduled' CHECK (status IN ('scheduled', 'in_progress', 'completed', 'cancelled')),
					cancelled_at TIMESTAMP,
					cancelled_reason TEXT,
					completed_at TIMESTAMP,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (template_id) REFERENCES class_templates(id) ON DELETE SET NULL,
					FOREIGN KEY (location_id) REFERENCES gym_locations(id) ON DELETE SET NULL,
					FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE SET NULL
				);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_org_id ON class_sessions(organization_id);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_template_id ON class_sessions(template_id);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_start_time ON class_sessions(start_time);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_status ON class_sessions(status);
				CREATE INDEX IF NOT EXISTS idx_class_sessions_date_range ON class_sessions(organization_id, start_time, end_time);
				`
			case "mysql":
				createClassSessionsSQL = `
				CREATE TABLE IF NOT EXISTS class_sessions (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					template_id BIGINT,
					location_id BIGINT,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					workout_id BIGINT,
					start_time DATETIME NOT NULL,
					end_time DATETIME NOT NULL,
					capacity INTEGER NOT NULL DEFAULT 20,
					status VARCHAR(20) NOT NULL DEFAULT 'scheduled',
					cancelled_at DATETIME,
					cancelled_reason TEXT,
					completed_at DATETIME,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_class_sessions_org_id (organization_id),
					INDEX idx_class_sessions_template_id (template_id),
					INDEX idx_class_sessions_start_time (start_time),
					INDEX idx_class_sessions_status (status),
					INDEX idx_class_sessions_date_range (organization_id, start_time, end_time),
					CONSTRAINT chk_session_status CHECK (status IN ('scheduled', 'in_progress', 'completed', 'cancelled')),
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (template_id) REFERENCES class_templates(id) ON DELETE SET NULL,
					FOREIGN KEY (location_id) REFERENCES gym_locations(id) ON DELETE SET NULL,
					FOREIGN KEY (workout_id) REFERENCES workouts(id) ON DELETE SET NULL
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createClassSessionsSQL); err != nil {
				return fmt.Errorf("failed to create class_sessions table: %w", err)
			}
			fmt.Println("✓ Created class_sessions table")

			// Step 6: Create session_coaches table (coaches assigned to specific sessions)
			var createSessionCoachesSQL string
			switch driver {
			case "sqlite3":
				createSessionCoachesSQL = `
				CREATE TABLE IF NOT EXISTS session_coaches (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					session_id INTEGER NOT NULL,
					user_id INTEGER NOT NULL,
					is_lead INTEGER NOT NULL DEFAULT 0,
					created_at DATETIME NOT NULL,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					UNIQUE(session_id, user_id)
				);
				CREATE INDEX IF NOT EXISTS idx_session_coaches_session_id ON session_coaches(session_id);
				CREATE INDEX IF NOT EXISTS idx_session_coaches_user_id ON session_coaches(user_id);
				`
			case "postgres":
				createSessionCoachesSQL = `
				CREATE TABLE IF NOT EXISTS session_coaches (
					id BIGSERIAL PRIMARY KEY,
					session_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					is_lead BOOLEAN NOT NULL DEFAULT FALSE,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					UNIQUE(session_id, user_id)
				);
				CREATE INDEX IF NOT EXISTS idx_session_coaches_session_id ON session_coaches(session_id);
				CREATE INDEX IF NOT EXISTS idx_session_coaches_user_id ON session_coaches(user_id);
				`
			case "mysql":
				createSessionCoachesSQL = `
				CREATE TABLE IF NOT EXISTS session_coaches (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					session_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					is_lead BOOLEAN NOT NULL DEFAULT FALSE,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					INDEX idx_session_coaches_session_id (session_id),
					INDEX idx_session_coaches_user_id (user_id),
					UNIQUE KEY unique_session_coach (session_id, user_id),
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createSessionCoachesSQL); err != nil {
				return fmt.Errorf("failed to create session_coaches table: %w", err)
			}
			fmt.Println("✓ Created session_coaches table")

			// Step 7: Create reservations table
			var createReservationsSQL string
			switch driver {
			case "sqlite3":
				createReservationsSQL = `
				CREATE TABLE IF NOT EXISTS reservations (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					session_id INTEGER NOT NULL,
					user_id INTEGER NOT NULL,
					status TEXT NOT NULL DEFAULT 'reserved',
					reserved_at DATETIME NOT NULL,
					checked_in_at DATETIME,
					checked_in_by_user_id INTEGER,
					cancelled_at DATETIME,
					cancelled_reason TEXT,
					no_show_marked_at DATETIME,
					user_workout_id INTEGER,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (checked_in_by_user_id) REFERENCES users(id) ON DELETE SET NULL,
					FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE SET NULL,
					UNIQUE(session_id, user_id),
					CHECK (status IN ('reserved', 'checked_in', 'cancelled', 'no_show', 'attended'))
				);
				CREATE INDEX IF NOT EXISTS idx_reservations_session_id ON reservations(session_id);
				CREATE INDEX IF NOT EXISTS idx_reservations_user_id ON reservations(user_id);
				CREATE INDEX IF NOT EXISTS idx_reservations_status ON reservations(status);
				`
			case "postgres":
				createReservationsSQL = `
				CREATE TABLE IF NOT EXISTS reservations (
					id BIGSERIAL PRIMARY KEY,
					session_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					status VARCHAR(20) NOT NULL DEFAULT 'reserved' CHECK (status IN ('reserved', 'checked_in', 'cancelled', 'no_show', 'attended')),
					reserved_at TIMESTAMP NOT NULL,
					checked_in_at TIMESTAMP,
					checked_in_by_user_id BIGINT,
					cancelled_at TIMESTAMP,
					cancelled_reason TEXT,
					no_show_marked_at TIMESTAMP,
					user_workout_id BIGINT,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (checked_in_by_user_id) REFERENCES users(id) ON DELETE SET NULL,
					FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE SET NULL,
					UNIQUE(session_id, user_id)
				);
				CREATE INDEX IF NOT EXISTS idx_reservations_session_id ON reservations(session_id);
				CREATE INDEX IF NOT EXISTS idx_reservations_user_id ON reservations(user_id);
				CREATE INDEX IF NOT EXISTS idx_reservations_status ON reservations(status);
				`
			case "mysql":
				createReservationsSQL = `
				CREATE TABLE IF NOT EXISTS reservations (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					session_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					status VARCHAR(20) NOT NULL DEFAULT 'reserved',
					reserved_at DATETIME NOT NULL,
					checked_in_at DATETIME,
					checked_in_by_user_id BIGINT,
					cancelled_at DATETIME,
					cancelled_reason TEXT,
					no_show_marked_at DATETIME,
					user_workout_id BIGINT,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_reservations_session_id (session_id),
					INDEX idx_reservations_user_id (user_id),
					INDEX idx_reservations_status (status),
					UNIQUE KEY unique_session_user (session_id, user_id),
					CONSTRAINT chk_reservation_status CHECK (status IN ('reserved', 'checked_in', 'cancelled', 'no_show', 'attended')),
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (checked_in_by_user_id) REFERENCES users(id) ON DELETE SET NULL,
					FOREIGN KEY (user_workout_id) REFERENCES user_workouts(id) ON DELETE SET NULL
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createReservationsSQL); err != nil {
				return fmt.Errorf("failed to create reservations table: %w", err)
			}
			fmt.Println("✓ Created reservations table")

			fmt.Println("✓ Class scheduling system migration complete")
			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// Drop tables in reverse order of creation (due to foreign key constraints)
			tables := []string{
				"reservations",
				"session_coaches",
				"class_sessions",
				"coach_assignments",
				"schedule_slots",
				"class_templates",
				"gym_locations",
			}

			for _, table := range tables {
				if _, err := db.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table)); err != nil {
					return fmt.Errorf("failed to drop %s table: %w", table, err)
				}
				fmt.Printf("✓ Dropped %s table\n", table)
			}

			fmt.Println("⚠️  WARNING: Class scheduling data has been deleted")
			return nil
		},
	},
	{
		Version:     "0.27.0",
		Description: "Add documents, class packages, credits, and waitlist tables for Phase 4",
		Up: func(db *sql.DB, driver string) error {
			// Step 1: Create documents table (document types that require user completion)
			var createDocumentsSQL string
			switch driver {
			case "sqlite3":
				createDocumentsSQL = `
				CREATE TABLE IF NOT EXISTS documents (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					organization_id INTEGER NOT NULL,
					name TEXT NOT NULL,
					description TEXT,
					document_type TEXT NOT NULL DEFAULT 'waiver',
					url TEXT,
					is_required INTEGER NOT NULL DEFAULT 1,
					expires_after_days INTEGER,
					is_active INTEGER NOT NULL DEFAULT 1,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				);
				CREATE INDEX IF NOT EXISTS idx_documents_org_id ON documents(organization_id);
				CREATE INDEX IF NOT EXISTS idx_documents_active ON documents(is_active);
				CREATE INDEX IF NOT EXISTS idx_documents_type ON documents(document_type);
				`
			case "postgres":
				createDocumentsSQL = `
				CREATE TABLE IF NOT EXISTS documents (
					id BIGSERIAL PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					document_type VARCHAR(50) NOT NULL DEFAULT 'waiver',
					url TEXT,
					is_required BOOLEAN NOT NULL DEFAULT TRUE,
					expires_after_days INTEGER,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				);
				CREATE INDEX IF NOT EXISTS idx_documents_org_id ON documents(organization_id);
				CREATE INDEX IF NOT EXISTS idx_documents_active ON documents(is_active);
				CREATE INDEX IF NOT EXISTS idx_documents_type ON documents(document_type);
				`
			case "mysql":
				createDocumentsSQL = `
				CREATE TABLE IF NOT EXISTS documents (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					document_type VARCHAR(50) NOT NULL DEFAULT 'waiver',
					url TEXT,
					is_required BOOLEAN NOT NULL DEFAULT TRUE,
					expires_after_days INTEGER,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_documents_org_id (organization_id),
					INDEX idx_documents_active (is_active),
					INDEX idx_documents_type (document_type),
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createDocumentsSQL); err != nil {
				return fmt.Errorf("failed to create documents table: %w", err)
			}
			fmt.Println("✓ Created documents table")

			// Step 2: Create user_documents table (tracking user document completion)
			var createUserDocumentsSQL string
			switch driver {
			case "sqlite3":
				createUserDocumentsSQL = `
				CREATE TABLE IF NOT EXISTS user_documents (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL,
					document_id INTEGER NOT NULL,
					status TEXT NOT NULL DEFAULT 'pending',
					completed_at DATETIME,
					expires_at DATETIME,
					verified_by_user_id INTEGER,
					notes TEXT,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (document_id) REFERENCES documents(id) ON DELETE CASCADE,
					FOREIGN KEY (verified_by_user_id) REFERENCES users(id) ON DELETE SET NULL,
					UNIQUE(user_id, document_id)
				);
				CREATE INDEX IF NOT EXISTS idx_user_documents_user_id ON user_documents(user_id);
				CREATE INDEX IF NOT EXISTS idx_user_documents_document_id ON user_documents(document_id);
				CREATE INDEX IF NOT EXISTS idx_user_documents_status ON user_documents(status);
				CREATE INDEX IF NOT EXISTS idx_user_documents_expires ON user_documents(expires_at);
				`
			case "postgres":
				createUserDocumentsSQL = `
				CREATE TABLE IF NOT EXISTS user_documents (
					id BIGSERIAL PRIMARY KEY,
					user_id BIGINT NOT NULL,
					document_id BIGINT NOT NULL,
					status VARCHAR(50) NOT NULL DEFAULT 'pending',
					completed_at TIMESTAMP,
					expires_at TIMESTAMP,
					verified_by_user_id BIGINT,
					notes TEXT,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (document_id) REFERENCES documents(id) ON DELETE CASCADE,
					FOREIGN KEY (verified_by_user_id) REFERENCES users(id) ON DELETE SET NULL,
					UNIQUE(user_id, document_id)
				);
				CREATE INDEX IF NOT EXISTS idx_user_documents_user_id ON user_documents(user_id);
				CREATE INDEX IF NOT EXISTS idx_user_documents_document_id ON user_documents(document_id);
				CREATE INDEX IF NOT EXISTS idx_user_documents_status ON user_documents(status);
				CREATE INDEX IF NOT EXISTS idx_user_documents_expires ON user_documents(expires_at);
				`
			case "mysql":
				createUserDocumentsSQL = `
				CREATE TABLE IF NOT EXISTS user_documents (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					user_id BIGINT NOT NULL,
					document_id BIGINT NOT NULL,
					status VARCHAR(50) NOT NULL DEFAULT 'pending',
					completed_at DATETIME,
					expires_at DATETIME,
					verified_by_user_id BIGINT,
					notes TEXT,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_user_documents_user_id (user_id),
					INDEX idx_user_documents_document_id (document_id),
					INDEX idx_user_documents_status (status),
					INDEX idx_user_documents_expires (expires_at),
					UNIQUE KEY unique_user_document (user_id, document_id),
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (document_id) REFERENCES documents(id) ON DELETE CASCADE,
					FOREIGN KEY (verified_by_user_id) REFERENCES users(id) ON DELETE SET NULL
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createUserDocumentsSQL); err != nil {
				return fmt.Errorf("failed to create user_documents table: %w", err)
			}
			fmt.Println("✓ Created user_documents table")

			// Step 3: Create class_packages table (credit packages for purchase)
			var createClassPackagesSQL string
			switch driver {
			case "sqlite3":
				createClassPackagesSQL = `
				CREATE TABLE IF NOT EXISTS class_packages (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					organization_id INTEGER NOT NULL,
					name TEXT NOT NULL,
					description TEXT,
					credits INTEGER NOT NULL,
					price_cents INTEGER NOT NULL DEFAULT 0,
					validity_days INTEGER,
					is_active INTEGER NOT NULL DEFAULT 1,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				);
				CREATE INDEX IF NOT EXISTS idx_class_packages_org_id ON class_packages(organization_id);
				CREATE INDEX IF NOT EXISTS idx_class_packages_active ON class_packages(is_active);
				`
			case "postgres":
				createClassPackagesSQL = `
				CREATE TABLE IF NOT EXISTS class_packages (
					id BIGSERIAL PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					credits INTEGER NOT NULL,
					price_cents INTEGER NOT NULL DEFAULT 0,
					validity_days INTEGER,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				);
				CREATE INDEX IF NOT EXISTS idx_class_packages_org_id ON class_packages(organization_id);
				CREATE INDEX IF NOT EXISTS idx_class_packages_active ON class_packages(is_active);
				`
			case "mysql":
				createClassPackagesSQL = `
				CREATE TABLE IF NOT EXISTS class_packages (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					organization_id BIGINT NOT NULL,
					name VARCHAR(255) NOT NULL,
					description TEXT,
					credits INTEGER NOT NULL,
					price_cents INTEGER NOT NULL DEFAULT 0,
					validity_days INTEGER,
					is_active BOOLEAN NOT NULL DEFAULT TRUE,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_class_packages_org_id (organization_id),
					INDEX idx_class_packages_active (is_active),
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createClassPackagesSQL); err != nil {
				return fmt.Errorf("failed to create class_packages table: %w", err)
			}
			fmt.Println("✓ Created class_packages table")

			// Step 4: Create user_class_credits table (user's purchased credits)
			var createUserClassCreditsSQL string
			switch driver {
			case "sqlite3":
				createUserClassCreditsSQL = `
				CREATE TABLE IF NOT EXISTS user_class_credits (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL,
					organization_id INTEGER NOT NULL,
					package_id INTEGER,
					credits_total INTEGER NOT NULL,
					credits_used INTEGER NOT NULL DEFAULT 0,
					purchased_at DATETIME NOT NULL,
					expires_at DATETIME,
					notes TEXT,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (package_id) REFERENCES class_packages(id) ON DELETE SET NULL
				);
				CREATE INDEX IF NOT EXISTS idx_user_class_credits_user_id ON user_class_credits(user_id);
				CREATE INDEX IF NOT EXISTS idx_user_class_credits_org_id ON user_class_credits(organization_id);
				CREATE INDEX IF NOT EXISTS idx_user_class_credits_expires ON user_class_credits(expires_at);
				`
			case "postgres":
				createUserClassCreditsSQL = `
				CREATE TABLE IF NOT EXISTS user_class_credits (
					id BIGSERIAL PRIMARY KEY,
					user_id BIGINT NOT NULL,
					organization_id BIGINT NOT NULL,
					package_id BIGINT,
					credits_total INTEGER NOT NULL,
					credits_used INTEGER NOT NULL DEFAULT 0,
					purchased_at TIMESTAMP NOT NULL,
					expires_at TIMESTAMP,
					notes TEXT,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (package_id) REFERENCES class_packages(id) ON DELETE SET NULL
				);
				CREATE INDEX IF NOT EXISTS idx_user_class_credits_user_id ON user_class_credits(user_id);
				CREATE INDEX IF NOT EXISTS idx_user_class_credits_org_id ON user_class_credits(organization_id);
				CREATE INDEX IF NOT EXISTS idx_user_class_credits_expires ON user_class_credits(expires_at);
				`
			case "mysql":
				createUserClassCreditsSQL = `
				CREATE TABLE IF NOT EXISTS user_class_credits (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					user_id BIGINT NOT NULL,
					organization_id BIGINT NOT NULL,
					package_id BIGINT,
					credits_total INTEGER NOT NULL,
					credits_used INTEGER NOT NULL DEFAULT 0,
					purchased_at DATETIME NOT NULL,
					expires_at DATETIME,
					notes TEXT,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_user_class_credits_user_id (user_id),
					INDEX idx_user_class_credits_org_id (organization_id),
					INDEX idx_user_class_credits_expires (expires_at),
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (organization_id) REFERENCES organizations(id) ON DELETE CASCADE,
					FOREIGN KEY (package_id) REFERENCES class_packages(id) ON DELETE SET NULL
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createUserClassCreditsSQL); err != nil {
				return fmt.Errorf("failed to create user_class_credits table: %w", err)
			}
			fmt.Println("✓ Created user_class_credits table")

			// Step 5: Create waitlist_entries table
			var createWaitlistEntriesSQL string
			switch driver {
			case "sqlite3":
				createWaitlistEntriesSQL = `
				CREATE TABLE IF NOT EXISTS waitlist_entries (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					session_id INTEGER NOT NULL,
					user_id INTEGER NOT NULL,
					position INTEGER NOT NULL,
					status TEXT NOT NULL DEFAULT 'waiting',
					joined_at DATETIME NOT NULL,
					promoted_at DATETIME,
					expired_at DATETIME,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					UNIQUE(session_id, user_id)
				);
				CREATE INDEX IF NOT EXISTS idx_waitlist_entries_session_id ON waitlist_entries(session_id);
				CREATE INDEX IF NOT EXISTS idx_waitlist_entries_user_id ON waitlist_entries(user_id);
				CREATE INDEX IF NOT EXISTS idx_waitlist_entries_status ON waitlist_entries(status);
				CREATE INDEX IF NOT EXISTS idx_waitlist_entries_position ON waitlist_entries(session_id, position);
				`
			case "postgres":
				createWaitlistEntriesSQL = `
				CREATE TABLE IF NOT EXISTS waitlist_entries (
					id BIGSERIAL PRIMARY KEY,
					session_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					position INTEGER NOT NULL,
					status VARCHAR(50) NOT NULL DEFAULT 'waiting',
					joined_at TIMESTAMP NOT NULL,
					promoted_at TIMESTAMP,
					expired_at TIMESTAMP,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					UNIQUE(session_id, user_id)
				);
				CREATE INDEX IF NOT EXISTS idx_waitlist_entries_session_id ON waitlist_entries(session_id);
				CREATE INDEX IF NOT EXISTS idx_waitlist_entries_user_id ON waitlist_entries(user_id);
				CREATE INDEX IF NOT EXISTS idx_waitlist_entries_status ON waitlist_entries(status);
				CREATE INDEX IF NOT EXISTS idx_waitlist_entries_position ON waitlist_entries(session_id, position);
				`
			case "mysql":
				createWaitlistEntriesSQL = `
				CREATE TABLE IF NOT EXISTS waitlist_entries (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					session_id BIGINT NOT NULL,
					user_id BIGINT NOT NULL,
					position INTEGER NOT NULL,
					status VARCHAR(50) NOT NULL DEFAULT 'waiting',
					joined_at DATETIME NOT NULL,
					promoted_at DATETIME,
					expired_at DATETIME,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_waitlist_entries_session_id (session_id),
					INDEX idx_waitlist_entries_user_id (user_id),
					INDEX idx_waitlist_entries_status (status),
					INDEX idx_waitlist_entries_position (session_id, position),
					UNIQUE KEY unique_session_user (session_id, user_id),
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createWaitlistEntriesSQL); err != nil {
				return fmt.Errorf("failed to create waitlist_entries table: %w", err)
			}
			fmt.Println("✓ Created waitlist_entries table")

			// Step 6: Create class_notifications table for reminders
			var createClassNotificationsSQL string
			switch driver {
			case "sqlite3":
				createClassNotificationsSQL = `
				CREATE TABLE IF NOT EXISTS class_notifications (
					id INTEGER PRIMARY KEY AUTOINCREMENT,
					user_id INTEGER NOT NULL,
					session_id INTEGER,
					reservation_id INTEGER,
					waitlist_entry_id INTEGER,
					notification_type TEXT NOT NULL,
					status TEXT NOT NULL DEFAULT 'pending',
					scheduled_for DATETIME NOT NULL,
					sent_at DATETIME,
					error_message TEXT,
					created_at DATETIME NOT NULL,
					updated_at DATETIME NOT NULL,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (reservation_id) REFERENCES reservations(id) ON DELETE CASCADE,
					FOREIGN KEY (waitlist_entry_id) REFERENCES waitlist_entries(id) ON DELETE CASCADE
				);
				CREATE INDEX IF NOT EXISTS idx_class_notifications_user_id ON class_notifications(user_id);
				CREATE INDEX IF NOT EXISTS idx_class_notifications_session_id ON class_notifications(session_id);
				CREATE INDEX IF NOT EXISTS idx_class_notifications_status ON class_notifications(status);
				CREATE INDEX IF NOT EXISTS idx_class_notifications_scheduled ON class_notifications(scheduled_for);
				`
			case "postgres":
				createClassNotificationsSQL = `
				CREATE TABLE IF NOT EXISTS class_notifications (
					id BIGSERIAL PRIMARY KEY,
					user_id BIGINT NOT NULL,
					session_id BIGINT,
					reservation_id BIGINT,
					waitlist_entry_id BIGINT,
					notification_type VARCHAR(50) NOT NULL,
					status VARCHAR(50) NOT NULL DEFAULT 'pending',
					scheduled_for TIMESTAMP NOT NULL,
					sent_at TIMESTAMP,
					error_message TEXT,
					created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (reservation_id) REFERENCES reservations(id) ON DELETE CASCADE,
					FOREIGN KEY (waitlist_entry_id) REFERENCES waitlist_entries(id) ON DELETE CASCADE
				);
				CREATE INDEX IF NOT EXISTS idx_class_notifications_user_id ON class_notifications(user_id);
				CREATE INDEX IF NOT EXISTS idx_class_notifications_session_id ON class_notifications(session_id);
				CREATE INDEX IF NOT EXISTS idx_class_notifications_status ON class_notifications(status);
				CREATE INDEX IF NOT EXISTS idx_class_notifications_scheduled ON class_notifications(scheduled_for);
				`
			case "mysql":
				createClassNotificationsSQL = `
				CREATE TABLE IF NOT EXISTS class_notifications (
					id BIGINT AUTO_INCREMENT PRIMARY KEY,
					user_id BIGINT NOT NULL,
					session_id BIGINT,
					reservation_id BIGINT,
					waitlist_entry_id BIGINT,
					notification_type VARCHAR(50) NOT NULL,
					status VARCHAR(50) NOT NULL DEFAULT 'pending',
					scheduled_for DATETIME NOT NULL,
					sent_at DATETIME,
					error_message TEXT,
					created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
					updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
					INDEX idx_class_notifications_user_id (user_id),
					INDEX idx_class_notifications_session_id (session_id),
					INDEX idx_class_notifications_status (status),
					INDEX idx_class_notifications_scheduled (scheduled_for),
					FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
					FOREIGN KEY (session_id) REFERENCES class_sessions(id) ON DELETE CASCADE,
					FOREIGN KEY (reservation_id) REFERENCES reservations(id) ON DELETE CASCADE,
					FOREIGN KEY (waitlist_entry_id) REFERENCES waitlist_entries(id) ON DELETE CASCADE
				) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
				`
			default:
				return fmt.Errorf("unsupported database driver: %s", driver)
			}

			if _, err := db.Exec(createClassNotificationsSQL); err != nil {
				return fmt.Errorf("failed to create class_notifications table: %w", err)
			}
			fmt.Println("✓ Created class_notifications table")

			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// Drop tables in reverse order of creation
			tables := []string{
				"class_notifications",
				"waitlist_entries",
				"user_class_credits",
				"class_packages",
				"user_documents",
				"documents",
			}

			for _, table := range tables {
				if _, err := db.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table)); err != nil {
					return fmt.Errorf("failed to drop %s table: %w", table, err)
				}
				fmt.Printf("✓ Dropped %s table\n", table)
			}

			fmt.Println("⚠️  WARNING: Phase 4 data has been deleted")
			return nil
		},
	},
	// Future incremental migrations will be added here

	// Migration 0.28.0: Add intro_warmup field to workouts table and notes to workout_wods
	{
		Version:     "0.28.0",
		Description: "Add intro_warmup field to workouts table and notes to workout_wods",
		Up: func(db *sql.DB, driver string) error {
			var alterStatements []string
			switch driver {
			case "sqlite3":
				alterStatements = []string{
					`ALTER TABLE workouts ADD COLUMN intro_warmup TEXT`,
					`ALTER TABLE workout_wods ADD COLUMN notes TEXT DEFAULT ''`,
				}
			case "postgres":
				alterStatements = []string{
					`ALTER TABLE workouts ADD COLUMN IF NOT EXISTS intro_warmup TEXT`,
					`ALTER TABLE workout_wods ADD COLUMN IF NOT EXISTS notes TEXT DEFAULT ''`,
				}
			case "mysql":
				alterStatements = []string{
					`ALTER TABLE workouts ADD COLUMN intro_warmup TEXT`,
					`ALTER TABLE workout_wods ADD COLUMN notes TEXT`,
				}
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}

			for _, stmt := range alterStatements {
				if _, err := db.Exec(stmt); err != nil {
					// Ignore "duplicate column" errors for idempotency
					errStr := strings.ToLower(err.Error())
					if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
						return fmt.Errorf("failed to add column: %w", err)
					}
				}
			}
			fmt.Println("✓ Added intro_warmup to workouts and notes to workout_wods")
			return nil
		},
	},
	// Migration 0.28.1: Add notes column to workout_wods (fix for 0.28.0 partial application)
	{
		Version:     "0.28.1",
		Description: "Add notes column to workout_wods table",
		Up: func(db *sql.DB, driver string) error {
			var query string
			switch driver {
			case "sqlite3":
				query = `ALTER TABLE workout_wods ADD COLUMN notes TEXT DEFAULT ''`
			case "postgres":
				query = `ALTER TABLE workout_wods ADD COLUMN IF NOT EXISTS notes TEXT DEFAULT ''`
			case "mysql":
				query = `ALTER TABLE workout_wods ADD COLUMN notes TEXT`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}

			if _, err := db.Exec(query); err != nil {
				// Ignore "duplicate column" errors for idempotency
				errStr := strings.ToLower(err.Error())
				if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
					return fmt.Errorf("failed to add notes column to workout_wods: %w", err)
				}
			}
			fmt.Println("✓ Added notes column to workout_wods table")
			return nil
		},
	},
	{
		Version:     "0.29.0",
		Description: "Add recurrence fields to schedule_slots table",
		Up: func(db *sql.DB, driver string) error {
			// Add recurrence_interval (default 1 = weekly)
			var addIntervalQuery string
			switch driver {
			case "sqlite3":
				addIntervalQuery = `ALTER TABLE schedule_slots ADD COLUMN recurrence_interval INTEGER DEFAULT 1`
			case "postgres":
				addIntervalQuery = `ALTER TABLE schedule_slots ADD COLUMN IF NOT EXISTS recurrence_interval INTEGER DEFAULT 1`
			case "mysql":
				addIntervalQuery = `ALTER TABLE schedule_slots ADD COLUMN recurrence_interval INTEGER DEFAULT 1`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(addIntervalQuery); err != nil {
				errStr := strings.ToLower(err.Error())
				if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
					return fmt.Errorf("failed to add recurrence_interval column: %w", err)
				}
			}

			// Add recurrence_end_type (none, count, date)
			var addEndTypeQuery string
			switch driver {
			case "sqlite3":
				addEndTypeQuery = `ALTER TABLE schedule_slots ADD COLUMN recurrence_end_type TEXT DEFAULT 'none'`
			case "postgres":
				addEndTypeQuery = `ALTER TABLE schedule_slots ADD COLUMN IF NOT EXISTS recurrence_end_type VARCHAR(20) DEFAULT 'none'`
			case "mysql":
				addEndTypeQuery = `ALTER TABLE schedule_slots ADD COLUMN recurrence_end_type VARCHAR(20) DEFAULT 'none'`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(addEndTypeQuery); err != nil {
				errStr := strings.ToLower(err.Error())
				if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
					return fmt.Errorf("failed to add recurrence_end_type column: %w", err)
				}
			}

			// Add recurrence_end_count (nullable)
			var addEndCountQuery string
			switch driver {
			case "sqlite3":
				addEndCountQuery = `ALTER TABLE schedule_slots ADD COLUMN recurrence_end_count INTEGER`
			case "postgres":
				addEndCountQuery = `ALTER TABLE schedule_slots ADD COLUMN IF NOT EXISTS recurrence_end_count INTEGER`
			case "mysql":
				addEndCountQuery = `ALTER TABLE schedule_slots ADD COLUMN recurrence_end_count INTEGER`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(addEndCountQuery); err != nil {
				errStr := strings.ToLower(err.Error())
				if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
					return fmt.Errorf("failed to add recurrence_end_count column: %w", err)
				}
			}

			// Add recurrence_end_date (nullable)
			var addEndDateQuery string
			switch driver {
			case "sqlite3":
				addEndDateQuery = `ALTER TABLE schedule_slots ADD COLUMN recurrence_end_date TEXT`
			case "postgres":
				addEndDateQuery = `ALTER TABLE schedule_slots ADD COLUMN IF NOT EXISTS recurrence_end_date DATE`
			case "mysql":
				addEndDateQuery = `ALTER TABLE schedule_slots ADD COLUMN recurrence_end_date DATE`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(addEndDateQuery); err != nil {
				errStr := strings.ToLower(err.Error())
				if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
					return fmt.Errorf("failed to add recurrence_end_date column: %w", err)
				}
			}

			// Add effective_start_date (nullable)
			var addStartDateQuery string
			switch driver {
			case "sqlite3":
				addStartDateQuery = `ALTER TABLE schedule_slots ADD COLUMN effective_start_date TEXT`
			case "postgres":
				addStartDateQuery = `ALTER TABLE schedule_slots ADD COLUMN IF NOT EXISTS effective_start_date DATE`
			case "mysql":
				addStartDateQuery = `ALTER TABLE schedule_slots ADD COLUMN effective_start_date DATE`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(addStartDateQuery); err != nil {
				errStr := strings.ToLower(err.Error())
				if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
					return fmt.Errorf("failed to add effective_start_date column: %w", err)
				}
			}

			fmt.Println("✓ Added recurrence fields to schedule_slots table")
			return nil
		},
	},
	{
		Version:     "0.30.0",
		Description: "Add days_of_week_json column to schedule_slots for multi-day support",
		Up: func(db *sql.DB, driver string) error {
			// Add days_of_week_json column (nullable TEXT/JSON for storing array of days)
			var addDaysQuery string
			switch driver {
			case "sqlite3":
				addDaysQuery = `ALTER TABLE schedule_slots ADD COLUMN days_of_week_json TEXT`
			case "postgres":
				addDaysQuery = `ALTER TABLE schedule_slots ADD COLUMN IF NOT EXISTS days_of_week_json TEXT`
			case "mysql":
				addDaysQuery = `ALTER TABLE schedule_slots ADD COLUMN days_of_week_json TEXT`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(addDaysQuery); err != nil {
				errStr := strings.ToLower(err.Error())
				if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
					return fmt.Errorf("failed to add days_of_week_json column: %w", err)
				}
			}

			// Migrate existing single day_of_week values to days_of_week_json
			// Convert day_of_week integer to JSON array like "[1]"
			var updateQuery string
			switch driver {
			case "sqlite3":
				updateQuery = `UPDATE schedule_slots SET days_of_week_json = '[' || day_of_week || ']' WHERE days_of_week_json IS NULL`
			case "postgres":
				updateQuery = `UPDATE schedule_slots SET days_of_week_json = '[' || day_of_week::text || ']' WHERE days_of_week_json IS NULL`
			case "mysql":
				updateQuery = `UPDATE schedule_slots SET days_of_week_json = CONCAT('[', day_of_week, ']') WHERE days_of_week_json IS NULL`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(updateQuery); err != nil {
				return fmt.Errorf("failed to migrate existing day_of_week values: %w", err)
			}

			fmt.Println("✓ Added days_of_week_json column to schedule_slots table")
			return nil
		},
	},
	{
		Version:     "0.31.0",
		Description: "Add default location and coaches to class templates",
		Up: func(db *sql.DB, driver string) error {
			// Add default_location_id column to class_templates
			var addLocationQuery string
			switch driver {
			case "sqlite3":
				addLocationQuery = `ALTER TABLE class_templates ADD COLUMN default_location_id INTEGER REFERENCES gym_locations(id)`
			case "postgres":
				addLocationQuery = `ALTER TABLE class_templates ADD COLUMN IF NOT EXISTS default_location_id BIGINT REFERENCES gym_locations(id)`
			case "mysql":
				addLocationQuery = `ALTER TABLE class_templates ADD COLUMN default_location_id BIGINT`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(addLocationQuery); err != nil {
				errStr := strings.ToLower(err.Error())
				if !strings.Contains(errStr, "duplicate column") && !strings.Contains(errStr, "already exists") {
					return fmt.Errorf("failed to add default_location_id column: %w", err)
				}
			}

			// Create template_coaches table for default coach assignments
			var createTableQuery string
			switch driver {
			case "sqlite3":
				createTableQuery = `
					CREATE TABLE IF NOT EXISTS template_coaches (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						template_id INTEGER NOT NULL REFERENCES class_templates(id) ON DELETE CASCADE,
						user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
						is_lead BOOLEAN NOT NULL DEFAULT FALSE,
						created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
						UNIQUE(template_id, user_id)
					)`
			case "postgres":
				createTableQuery = `
					CREATE TABLE IF NOT EXISTS template_coaches (
						id BIGSERIAL PRIMARY KEY,
						template_id BIGINT NOT NULL REFERENCES class_templates(id) ON DELETE CASCADE,
						user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
						is_lead BOOLEAN NOT NULL DEFAULT FALSE,
						created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
						UNIQUE(template_id, user_id)
					)`
			case "mysql":
				createTableQuery = `
					CREATE TABLE IF NOT EXISTS template_coaches (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						template_id BIGINT NOT NULL,
						user_id BIGINT NOT NULL,
						is_lead BOOLEAN NOT NULL DEFAULT FALSE,
						created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
						UNIQUE KEY unique_template_coach (template_id, user_id),
						FOREIGN KEY (template_id) REFERENCES class_templates(id) ON DELETE CASCADE,
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					)`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(createTableQuery); err != nil {
				return fmt.Errorf("failed to create template_coaches table: %w", err)
			}

			fmt.Println("✓ Added default_location_id to class_templates and created template_coaches table")
			return nil
		},
	},
	{
		Version:     "0.32.0",
		Description: "Rename user role to athlete, add coach role",
		Up: func(db *sql.DB, driver string) error {
			// Rename existing 'user' role to 'athlete'
			var updateQuery string
			switch driver {
			case "postgres":
				updateQuery = `UPDATE users SET role = 'athlete' WHERE role = 'user'`
			default:
				updateQuery = `UPDATE users SET role = 'athlete' WHERE role = 'user'`
			}

			result, err := db.Exec(updateQuery)
			if err != nil {
				return fmt.Errorf("failed to rename user role to athlete: %w", err)
			}

			rowsAffected, _ := result.RowsAffected()
			fmt.Printf("✓ Renamed %d users from role 'user' to 'athlete'\n", rowsAffected)

			// Update default for PostgreSQL and MySQL
			switch driver {
			case "postgres":
				if _, err := db.Exec(`ALTER TABLE users ALTER COLUMN role SET DEFAULT 'athlete'`); err != nil {
					errStr := strings.ToLower(err.Error())
					if !strings.Contains(errStr, "already") {
						return fmt.Errorf("failed to set default role: %w", err)
					}
				}
			case "mysql":
				if _, err := db.Exec("ALTER TABLE users ALTER role SET DEFAULT 'athlete'"); err != nil {
					errStr := strings.ToLower(err.Error())
					if !strings.Contains(errStr, "already") {
						return fmt.Errorf("failed to set default role: %w", err)
					}
				}
			}
			// SQLite default is set in the service layer (no ALTER COLUMN DEFAULT support)

			fmt.Println("✓ Coach role is now available (athlete, coach, admin)")
			return nil
		},
	},
	{
		Version:     "0.33.0",
		Description: "Add leaderboard opt-in to user settings",
		Up: func(db *sql.DB, driver string) error {
			exists, err := columnExists(db, driver, "user_settings", "leaderboard_opt_in")
			if err != nil {
				return fmt.Errorf("failed to check leaderboard_opt_in column: %w", err)
			}
			if exists {
				fmt.Println("✓ leaderboard_opt_in column already exists")
				return nil
			}

			var query string
			switch driver {
			case "sqlite3":
				query = `ALTER TABLE user_settings ADD COLUMN leaderboard_opt_in INTEGER NOT NULL DEFAULT 0`
			case "postgres":
				query = `ALTER TABLE user_settings ADD COLUMN leaderboard_opt_in BOOLEAN NOT NULL DEFAULT FALSE`
			case "mysql":
				query = `ALTER TABLE user_settings ADD COLUMN leaderboard_opt_in TINYINT(1) NOT NULL DEFAULT 0`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}

			if _, err := db.Exec(query); err != nil {
				return fmt.Errorf("failed to add leaderboard_opt_in column: %w", err)
			}

			fmt.Println("✓ Added leaderboard_opt_in column to user_settings")
			return nil
		},
	},
	{
		Version:     "0.34.0",
		Description: "Create consistency achievements table",
		Up: func(db *sql.DB, driver string) error {
			var createQuery string
			switch driver {
			case "sqlite3":
				createQuery = `
					CREATE TABLE IF NOT EXISTS consistency_achievements (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
						achievement_type VARCHAR(50) NOT NULL,
						achievement_value INTEGER NOT NULL,
						notified_at DATETIME NOT NULL,
						created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
						UNIQUE(user_id, achievement_type, achievement_value)
					)`
			case "postgres":
				createQuery = `
					CREATE TABLE IF NOT EXISTS consistency_achievements (
						id BIGSERIAL PRIMARY KEY,
						user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
						achievement_type VARCHAR(50) NOT NULL,
						achievement_value INTEGER NOT NULL,
						notified_at TIMESTAMP WITH TIME ZONE NOT NULL,
						created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
						UNIQUE(user_id, achievement_type, achievement_value)
					)`
			case "mysql":
				createQuery = `
					CREATE TABLE IF NOT EXISTS consistency_achievements (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						user_id BIGINT NOT NULL,
						achievement_type VARCHAR(50) NOT NULL,
						achievement_value INTEGER NOT NULL,
						notified_at TIMESTAMP NOT NULL,
						created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
						UNIQUE KEY unique_user_achievement (user_id, achievement_type, achievement_value),
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					)`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}

			if _, err := db.Exec(createQuery); err != nil {
				return fmt.Errorf("failed to create consistency_achievements table: %w", err)
			}

			// Add indexes
			indexQueries := []string{
				`CREATE INDEX IF NOT EXISTS idx_consistency_achievements_user_id ON consistency_achievements(user_id)`,
				`CREATE INDEX IF NOT EXISTS idx_consistency_achievements_type ON consistency_achievements(achievement_type)`,
			}
			if driver == "mysql" {
				indexQueries = []string{
					`CREATE INDEX idx_consistency_achievements_user_id ON consistency_achievements(user_id)`,
					`CREATE INDEX idx_consistency_achievements_type ON consistency_achievements(achievement_type)`,
				}
			}
			for _, q := range indexQueries {
				if _, err := db.Exec(q); err != nil {
					errStr := strings.ToLower(err.Error())
					if !strings.Contains(errStr, "already exists") && !strings.Contains(errStr, "duplicate") {
						return fmt.Errorf("failed to create index: %w", err)
					}
				}
			}

			fmt.Println("✓ Created consistency_achievements table")
			return nil
		},
	},
	{
		Version:     "0.35.0",
		Description: "Add protected user triggers (L3 defense layer)",
		Up: func(db *sql.DB, driver string) error {
			// SQL is read from the per-dialect constants in protected_triggers_sql.go —
			// that file is the single source of truth for trigger DDL. The constants are
			// also used by Task 7's CI lockstep check against the recovery scripts under
			// docs/security/, preventing drift between the migration and the recovery path.
			//
			// The error message text "protected user: writes blocked at db layer" is the
			// L4 contract — the service-layer error wrapper (Task 11) pattern-matches this
			// exact substring. DO NOT change that string without updating the L4 matcher.
			var constant string
			switch driver {
			case "sqlite3":
				constant = SQLiteProtectedTriggers
			case "postgres":
				constant = PostgresProtectedTriggers
			case "mysql":
				constant = MySQLProtectedTriggers
			default:
				return fmt.Errorf("unknown driver %q for protected-user migration", driver)
			}

			for _, stmt := range SplitProtectedTriggerSQL(constant) {
				if _, err := db.Exec(stmt); err != nil {
					return fmt.Errorf("apply protected-trigger SQL %q: %w", truncateMigrationStmt(stmt, 80), err)
				}
			}

			fmt.Println("✓ Installed protected-user triggers (protected_users_no_update, protected_users_no_delete)")
			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			// WARNING: Running Down in production removes the DB-level protection for
			// protected user accounts. This is a security regression. This function
			// exists solely to support test fresh-install cycling and CI teardown.
			var stmts []string
			switch driver {
			case "sqlite3":
				stmts = []string{
					`DROP TRIGGER IF EXISTS protected_users_no_update`,
					`DROP TRIGGER IF EXISTS protected_users_no_delete`,
				}
			case "postgres":
				stmts = []string{
					`DROP TRIGGER IF EXISTS protected_users_no_update ON users`,
					`DROP TRIGGER IF EXISTS protected_users_no_delete ON users`,
					`DROP FUNCTION IF EXISTS block_protected_users()`,
				}
			case "mysql":
				stmts = []string{
					`DROP TRIGGER IF EXISTS protected_users_no_update`,
					`DROP TRIGGER IF EXISTS protected_users_no_delete`,
				}
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}

			for _, stmt := range stmts {
				if _, err := db.Exec(stmt); err != nil {
					return fmt.Errorf("failed to drop protected-user trigger: %w", err)
				}
			}

			fmt.Println("⚠️  WARNING: Dropped protected-user triggers — this is a security regression in production")
			return nil
		},
	},
	{
		Version:     "0.36.0",
		Description: "Add account_tokens table for password reset and email verification links",
		Up: func(db *sql.DB, driver string) error {
			var createQuery string
			switch driver {
			case "sqlite3":
				createQuery = `
					CREATE TABLE IF NOT EXISTS account_tokens (
						id INTEGER PRIMARY KEY AUTOINCREMENT,
						user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
						purpose VARCHAR(32) NOT NULL,
						token_hash VARCHAR(64) NOT NULL UNIQUE,
						email VARCHAR(255) NOT NULL,
						expires_at DATETIME NOT NULL,
						created_at DATETIME NOT NULL,
						UNIQUE(user_id, purpose)
					)`
			case "postgres":
				createQuery = `
					CREATE TABLE IF NOT EXISTS account_tokens (
						id BIGSERIAL PRIMARY KEY,
						user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
						purpose VARCHAR(32) NOT NULL,
						token_hash VARCHAR(64) NOT NULL UNIQUE,
						email VARCHAR(255) NOT NULL,
						expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
						created_at TIMESTAMP WITH TIME ZONE NOT NULL,
						UNIQUE(user_id, purpose)
					)`
			case "mysql":
				createQuery = `
					CREATE TABLE IF NOT EXISTS account_tokens (
						id BIGINT AUTO_INCREMENT PRIMARY KEY,
						user_id BIGINT NOT NULL,
						purpose VARCHAR(32) NOT NULL,
						token_hash VARCHAR(64) NOT NULL,
						email VARCHAR(255) NOT NULL,
						expires_at DATETIME NOT NULL,
						created_at DATETIME NOT NULL,
						UNIQUE KEY unique_account_token_hash (token_hash),
						UNIQUE KEY unique_account_token_purpose (user_id, purpose),
						FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
					)`
			default:
				return fmt.Errorf("unsupported driver: %s", driver)
			}
			if _, err := db.Exec(createQuery); err != nil {
				return fmt.Errorf("failed to create account_tokens table: %w", err)
			}
			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			_, err := db.Exec(`DROP TABLE IF EXISTS account_tokens`)
			return err
		},
	},
	{
		Version:     "0.37.0",
		Description: "Record which class credit a reservation spent",
		Up: func(db *sql.DB, driver string) error {
			exists, err := columnExists(db, driver, "reservations", "credit_id")
			if err != nil {
				return fmt.Errorf("failed to check reservations.credit_id: %w", err)
			}
			if exists {
				return nil
			}
			if _, err := db.Exec(`ALTER TABLE reservations ADD COLUMN credit_id BIGINT NULL`); err != nil {
				return fmt.Errorf("failed to add reservations.credit_id: %w", err)
			}
			return nil
		},
		Down: func(db *sql.DB, driver string) error {
			_, err := db.Exec(`ALTER TABLE reservations DROP COLUMN credit_id`)
			return err
		},
	},
}

// truncateMigrationStmt returns the first n bytes of s (UTF-8 safe) for error messages.
func truncateMigrationStmt(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// RunMigrations runs all pending migrations
func RunMigrations(db *sql.DB, driver string) error {
	// Create migrations table if it doesn't exist
	if err := createMigrationsTable(db, driver); err != nil {
		return err
	}

	// Get applied migrations
	appliedMigrations, err := getAppliedMigrations(db, driver)
	if err != nil {
		return err
	}

	// Run pending migrations
	for _, migration := range migrations {
		if isApplied(migration.Version, appliedMigrations) {
			continue
		}

		fmt.Printf("Applying migration %s: %s\n", migration.Version, migration.Description)

		// Run the migration
		if err := migration.Up(db, driver); err != nil {
			return fmt.Errorf("failed to apply migration %s: %w", migration.Version, err)
		}

		// Record the migration
		if err := recordMigration(db, driver, migration.Version, migration.Description); err != nil {
			return fmt.Errorf("failed to record migration %s: %w", migration.Version, err)
		}

		fmt.Printf("✓ Migration %s applied successfully\n", migration.Version)
	}

	// Verify schema integrity after migrations
	if err := verifySchema(db, driver); err != nil {
		return fmt.Errorf("schema verification failed: %w", err)
	}

	return nil
}

// expectedColumn defines a column that must exist in a table
type expectedColumn struct {
	Table    string
	Column   string
	SQLite   string // ALTER statement for SQLite
	Postgres string // ALTER statement for PostgreSQL
	MySQL    string // ALTER statement for MySQL
}

// expectedColumns lists columns that must exist, regardless of migration history.
// This catches schema drift from backup restores or partial migration application.
var expectedColumns = []expectedColumn{
	{
		Table:    "workout_wods",
		Column:   "notes",
		SQLite:   "ALTER TABLE workout_wods ADD COLUMN notes TEXT DEFAULT ''",
		Postgres: "ALTER TABLE workout_wods ADD COLUMN IF NOT EXISTS notes TEXT DEFAULT ''",
		MySQL:    "ALTER TABLE workout_wods ADD COLUMN notes TEXT",
	},
	{
		Table:    "workout_wods",
		Column:   "instructions",
		SQLite:   "ALTER TABLE workout_wods ADD COLUMN instructions TEXT DEFAULT ''",
		Postgres: "ALTER TABLE workout_wods ADD COLUMN IF NOT EXISTS instructions TEXT DEFAULT ''",
		MySQL:    "ALTER TABLE workout_wods ADD COLUMN instructions TEXT",
	},
	{
		Table:    "workouts",
		Column:   "intro_warmup",
		SQLite:   "ALTER TABLE workouts ADD COLUMN intro_warmup TEXT",
		Postgres: "ALTER TABLE workouts ADD COLUMN IF NOT EXISTS intro_warmup TEXT",
		MySQL:    "ALTER TABLE workouts ADD COLUMN intro_warmup TEXT",
	},
	{
		Table:    "workout_movements",
		Column:   "instructions",
		SQLite:   "ALTER TABLE workout_movements ADD COLUMN instructions TEXT DEFAULT ''",
		Postgres: "ALTER TABLE workout_movements ADD COLUMN IF NOT EXISTS instructions TEXT DEFAULT ''",
		MySQL:    "ALTER TABLE workout_movements ADD COLUMN instructions TEXT",
	},
}

// columnExists checks if a column exists in a table
func columnExists(db *sql.DB, driver, table, column string) (bool, error) {
	var query string
	switch driver {
	case "sqlite3":
		query = fmt.Sprintf("PRAGMA table_info(%s)", table)
		rows, err := db.Query(query)
		if err != nil {
			return false, err
		}
		defer rows.Close()
		for rows.Next() {
			var cid int
			var name, ctype string
			var notnull int
			var dfltValue sql.NullString
			var pk int
			if err := rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk); err != nil {
				return false, err
			}
			if name == column {
				return true, nil
			}
		}
		return false, rows.Err()
	case "postgres":
		query = `SELECT COUNT(*) FROM information_schema.columns WHERE table_name = $1 AND column_name = $2`
		var count int
		err := db.QueryRow(query, table, column).Scan(&count)
		return count > 0, err
	case "mysql":
		query = `SELECT COUNT(*) FROM information_schema.columns WHERE table_name = ? AND column_name = ? AND table_schema = DATABASE()`
		var count int
		err := db.QueryRow(query, table, column).Scan(&count)
		return count > 0, err
	default:
		return false, fmt.Errorf("unsupported driver: %s", driver)
	}
}

// verifySchema checks that all expected columns exist and adds any missing ones.
// This protects against schema drift from backup restores or incomplete migrations.
func verifySchema(db *sql.DB, driver string) error {
	repaired := 0
	for _, col := range expectedColumns {
		exists, err := columnExists(db, driver, col.Table, col.Column)
		if err != nil {
			return fmt.Errorf("failed to check column %s.%s: %w", col.Table, col.Column, err)
		}
		if exists {
			continue
		}

		// Column is missing — add it
		var stmt string
		switch driver {
		case "sqlite3":
			stmt = col.SQLite
		case "postgres":
			stmt = col.Postgres
		case "mysql":
			stmt = col.MySQL
		default:
			return fmt.Errorf("unsupported driver: %s", driver)
		}

		fmt.Printf("[SCHEMA REPAIR] Adding missing column %s.%s\n", col.Table, col.Column)
		if _, err := db.Exec(stmt); err != nil {
			return fmt.Errorf("failed to add missing column %s.%s: %w", col.Table, col.Column, err)
		}
		fmt.Printf("✓ Repaired: %s.%s added\n", col.Table, col.Column)
		repaired++
	}

	if repaired > 0 {
		fmt.Printf("[SCHEMA REPAIR] Repaired %d missing column(s)\n", repaired)
	}
	return nil
}

// createMigrationsTable creates the schema_migrations table with database-specific syntax
func createMigrationsTable(db *sql.DB, driver string) error {
	var query string

	switch driver {
	case "sqlite3":
		query = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			version TEXT UNIQUE NOT NULL,
			description TEXT NOT NULL,
			applied_at DATETIME NOT NULL
		)`

	case "postgres":
		query = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id BIGSERIAL PRIMARY KEY,
			version VARCHAR(50) UNIQUE NOT NULL,
			description TEXT NOT NULL,
			applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
		)`

	case "mysql":
		query = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			id BIGINT AUTO_INCREMENT PRIMARY KEY,
			version VARCHAR(50) UNIQUE NOT NULL,
			description TEXT NOT NULL,
			applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`

	default:
		return fmt.Errorf("unsupported database driver: %s", driver)
	}

	_, err := db.Exec(query)
	return err
}

// getAppliedMigrations returns a list of applied migration versions
func getAppliedMigrations(db *sql.DB, driver string) (map[string]bool, error) {
	query := `SELECT version FROM schema_migrations ORDER BY applied_at`
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	applied := make(map[string]bool)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, err
		}
		applied[version] = true
	}

	return applied, rows.Err()
}

// isApplied checks if a migration version has been applied
func isApplied(version string, appliedMigrations map[string]bool) bool {
	return appliedMigrations[version]
}

// recordMigration records a migration as applied with database-specific syntax
func recordMigration(db *sql.DB, driver, version, description string) error {
	var query string

	switch driver {
	case "sqlite3", "mysql":
		query = `INSERT INTO schema_migrations (version, description, applied_at) VALUES (?, ?, ?)`
		_, err := db.Exec(query, version, description, time.Now())
		return err

	case "postgres":
		query = `INSERT INTO schema_migrations (version, description, applied_at) VALUES ($1, $2, $3)`
		_, err := db.Exec(query, version, description, time.Now())
		return err

	default:
		return fmt.Errorf("unsupported database driver: %s", driver)
	}
}

// RollbackMigration rolls back the last applied migration
func RollbackMigration(db *sql.DB, driver string) error {
	// Get the last applied migration
	var version, description string
	query := `SELECT version, description FROM schema_migrations ORDER BY applied_at DESC LIMIT 1`
	err := db.QueryRow(query).Scan(&version, &description)
	if err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("no migrations to rollback")
		}
		return err
	}

	// Find the migration
	var targetMigration *Migration
	for i := range migrations {
		if migrations[i].Version == version {
			targetMigration = &migrations[i]
			break
		}
	}

	if targetMigration == nil {
		return fmt.Errorf("migration %s not found", version)
	}

	fmt.Printf("Rolling back migration %s: %s\n", version, description)

	// Run the down migration
	if err := targetMigration.Down(db, driver); err != nil {
		return fmt.Errorf("failed to rollback migration %s: %w", version, err)
	}

	// Remove the migration record with database-specific parameter syntax
	var deleteQuery string
	switch driver {
	case "sqlite3", "mysql":
		deleteQuery = "DELETE FROM schema_migrations WHERE version = ?"
	case "postgres":
		deleteQuery = "DELETE FROM schema_migrations WHERE version = $1"
	default:
		return fmt.Errorf("unsupported database driver: %s", driver)
	}

	_, err = db.Exec(deleteQuery, version)
	if err != nil {
		return fmt.Errorf("failed to remove migration record: %w", err)
	}

	fmt.Printf("✓ Migration %s rolled back successfully\n", version)
	return nil
}
