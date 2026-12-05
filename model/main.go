package model

import (
	"errors"
	"time"

	"github.com/touwaeriol/newapi-keyload/common"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var DB *gorm.DB

// OpenDB opens a PostgreSQL connection (the only supported database).
func OpenDB(dsn string) (*gorm.DB, error) {
	if dsn == "" {
		return nil, errors.New("SQL_DSN is not set (PostgreSQL DSN required)")
	}
	logLevel := logger.Warn
	if common.AppConfig.Debug {
		logLevel = logger.Info
	}
	db, err := gorm.Open(postgres.New(postgres.Config{DSN: dsn, PreferSimpleProtocol: true}), &gorm.Config{
		PrepareStmt: true,
		Logger:      logger.Default.LogMode(logLevel),
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxIdleConns(common.GetEnvOrDefaultInt("SQL_MAX_IDLE_CONNS", 10))
	sqlDB.SetMaxOpenConns(common.GetEnvOrDefaultInt("SQL_MAX_OPEN_CONNS", 50))
	sqlDB.SetConnMaxLifetime(time.Duration(common.GetEnvOrDefaultInt("SQL_MAX_LIFETIME", 60)) * time.Second)
	return db, nil
}

// InitDB opens the database, runs migrations and sets the global DB.
func InitDB(dsn string) error {
	db, err := OpenDB(dsn)
	if err != nil {
		return err
	}
	if err := Migrate(db); err != nil {
		return err
	}
	DB = db
	return nil
}

// AllModels lists every table managed by AutoMigrate. Add new models here.
func AllModels() []any {
	return []any{
		&User{},
		&UserSession{},
		&Option{},
		&Site{},
		&SiteChannelType{},
		&Template{},
		&Channel{},
		&PushRecord{},
		&PushLog{},
		&SyncLog{},
	}
}

// Migrate creates or updates all tables. It is idempotent.
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(AllModels()...)
}

func CloseDB() error {
	if DB == nil {
		return nil
	}
	sqlDB, err := DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
