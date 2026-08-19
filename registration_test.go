package mhublogi_test

import (
	"testing"

	"github.com/Miuzarte/mhub-go"
	_ "github.com/Miuzarte/mhub-logi"
)

func TestRegisteredAsLogitech(t *testing.T) {
	for _, name := range mhub.RegisteredExtensions() {
		if name == "logitech" {
			return
		}
	}
	t.Fatal("logitech extension not registered")
}
