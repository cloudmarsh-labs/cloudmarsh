package main

import (
	"log"

	"lakehouse-platform/backend/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		log.Fatal(err)
	}
}
