package main

import (
	"log"

	"github.com/Ciao1019/ArcMD/internal/essays"
)

func main() {
	if err := essays.Run(); err != nil {
		log.Fatalf("Essays: %v", err)
	}
}
