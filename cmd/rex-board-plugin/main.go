package main

import (
	"context"
	"log"
	"os"

	"github.com/fzdwx/rex-board/internal/rexplugin"
)

func main() {
	input := os.NewFile(uintptr(3), "rex-plugin-input")
	output := os.NewFile(uintptr(4), "rex-plugin-output")
	if input == nil || output == nil {
		log.Fatal("REX_PLUGIN_PIPES must provide file descriptors 3 and 4")
	}
	defer input.Close()
	defer output.Close()

	plugin := &rexplugin.Plugin{
		Input:  input,
		Output: output,
		Logger: log.New(os.Stderr, "rex-board-plugin: ", log.LstdFlags),
		Board:  rexplugin.HTTPBoardSource{BaseURL: os.Getenv("REX_BOARD_API_URL")},
	}
	if err := plugin.Run(context.Background()); err != nil {
		log.Printf("plugin stopped: %v", err)
		os.Exit(1)
	}
}
