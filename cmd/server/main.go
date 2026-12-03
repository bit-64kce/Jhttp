package main

import (
	"log"

	"myhttpdemo/internal/server"
)

func main() {
	if err := server.Run(":9000"); err != nil {
		log.Fatalf("failed to run server: %v", err)
	}
}
