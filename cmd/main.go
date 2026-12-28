package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	"parallel.downloader.com/controller"
	"parallel.downloader.com/entity"
)

func main() {
	os.Exit(run())
}

func run() int {
	dcp := new(entity.DownloadCmdParam)
	if err := dcp.ExecCmd(); err != nil {
		log.Printf("invalid arguments: %v", err)
		return 1
	}
	// --help / --version are handled by cli itself; nothing to download.
	if !dcp.Executed() {
		return 0
	}

	d := &entity.Downloader{
		DownloadCmdParam: *dcp,
		Option: entity.DownloadOption{
			InsecureTLS: dcp.Insecure,
		},
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	if err := controller.Download(ctx, d); err != nil {
		log.Printf("download failed: %v", err)
		return 1
	}
	log.Printf("download finished: %s", d.Option.SaveName)
	return 0
}
