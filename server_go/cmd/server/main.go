package main

import (
	"flag"
	"os"

	"terax_server/internal/shell"
)

func main() {
	envFlag := flag.String("env", "", "运行环境: development, production")
	devLogFlag := flag.Bool("dev-log", false, "按级别落盘 logs_dev/{debug,info,warn,error}.log（等价 DEV_LOG=1）")
	flag.Parse()

	if *envFlag != "" {
		_ = os.Setenv("APP_ENV", *envFlag)
	}
	if *devLogFlag {
		_ = os.Setenv("DEV_LOG", "1")
	}
	app := shell.New(*envFlag)
	app.Run()
}
