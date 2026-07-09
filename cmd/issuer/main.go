package main

import (
	"log/slog"
	"os"

	"codeberg.org/rch/bootstrap-token-issuer/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		slog.Error("bootstrap-token-issuer exited", "error", err)
		os.Exit(1)
	}
}
