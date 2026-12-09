package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"terax_server/config"
	"terax_server/internal/core/host"
	_ "terax_server/internal/drivers/categories/all"
	"terax_server/internal/modules/catalog"
	"terax_server/internal/modules/offline_sync"
	"terax_server/internal/shell"
	"terax_server/pkg/logger"
)

func main() {
	env := flag.String("env", "development", "environment")
	outDir := flag.String("out", "", "snapshot output directory")
	notes := flag.String("notes", "cli build", "release notes")
	flag.Parse()

	config.Load(*env)
	logger.InitBizTimezone(config.C.App.BizTimezone)
	logger.Init(config.C.Log.Level, config.C.App.Env)

	db, err := shell.OpenDB(config.C.DB)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open mysql failed: %v\n", err)
		os.Exit(1)
	}
	h := host.New(db, nil, "", nil, nil)
	syncMod := offline_sync.New()
	if err := h.RegisterModules(catalog.New(), syncMod); err != nil {
		fmt.Fprintf(os.Stderr, "wire modules failed: %v\n", err)
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	snap, err := syncMod.BuildSnapshot(ctx, *outDir, *notes)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build snapshot failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[terax hw_snapshot] built %s (%d items, %d bytes, sha256=%s)\n",
		snap.Version, snap.ItemCount, snap.SizeBytes, snap.SHA256[:12])
}
