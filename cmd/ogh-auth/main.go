package main

import (
	"os"

	"github.com/Davidjc13/OpenGameHUB/internal/auth"
)

func main() {
	os.Exit(auth.RunAuthHostCLI(os.Args[1:]))
}
