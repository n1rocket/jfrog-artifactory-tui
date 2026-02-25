package tui

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"

	"github.com/atotto/clipboard"
)

func copyText(text string) error {
	if text == "" {
		return errors.New("texto vacio")
	}
	return clipboard.WriteAll(text)
}

func openURL(url string) error {
	if url == "" {
		return errors.New("URL vacia")
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "linux":
		cmd = exec.Command("xdg-open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return fmt.Errorf("sistema no soportado: %s", runtime.GOOS)
	}

	// Fire and forget: opening a browser is best-effort and should not block the TUI.
	return cmd.Start()
}
