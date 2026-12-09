package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"terax_server/config"
	"terax_server/internal/core/dbmigrate"
	"terax_server/internal/shell"
	"terax_server/pkg/logger"
)

func main() {
	env := flag.String("env", "development", "environment")
	target := flag.String("target", "all", "mysql | clickhouse | all")
	flag.Parse()

	config.Load(*env)
	logger.InitBizTimezone(config.C.App.BizTimezone)
	logger.Init(config.C.Log.Level, config.C.App.Env)

	db, err := shell.OpenDB(config.C.DB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open mysql failed: %v\n", err)
		os.Exit(1)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	if *target == "mysql" || *target == "all" {
		migDB, err := shell.OpenMigrationSQLDB(config.C.DB)
		if err != nil {
			fmt.Fprintf(os.Stderr, "open mysql migration connection failed: %v\n", err)
			os.Exit(1)
		}
		err = dbmigrate.ApplyMySQL(ctx, migDB)
		_ = migDB.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "mysql migrate failed: %v\n", err)
			os.Exit(1)
		}
		if err := shell.ApplyEmbeddedSeeds(ctx, db, sqlDB); err != nil {
			fmt.Fprintf(os.Stderr, "embedded seeds import failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[terax dbmigrate] mysql + embedded seeds OK")
	}
	if *target == "clickhouse" || *target == "all" {
		if err := dbmigrate.ApplyClickHouse(ctx, sqlDB, config.C.ClickHouse.DSN); err != nil {
			fmt.Fprintf(os.Stderr, "clickhouse migrate failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[terax dbmigrate] clickhouse OK")
	}
}
