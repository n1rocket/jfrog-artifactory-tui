package main

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"

	"jfrog/internal/artifactory"
	"jfrog/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	var (
		baseURL     = flag.String("base-url", "", "URL base de Artifactory (obligatorio)")
		logFile     = flag.String("log-file", "", "Ruta del fichero de logs (requerido con --debug)")
		debug       = flag.Bool("debug", false, "Activa logs DEBUG (requiere --log-file)")
		allowDelete = flag.Bool("allow-delete", false, "Habilita borrados (por defecto: solo lectura)")
	)
	flag.Parse()

	if *baseURL == "" {
		fmt.Fprintln(os.Stderr, "Falta --base-url (obligatorio)")
		os.Exit(2)
	}

	username := os.Getenv("USERNAME_ARTIFACTORY")
	if username == "" {
		username = os.Getenv("JFROG_USER")
	}
	jfrogToken := os.Getenv("TOKEN_ARTIFACTORY")
	if jfrogToken == "" {
		jfrogToken = os.Getenv("JFROG_TOKEN")
	}

	if *debug && *logFile == "" {
		fmt.Fprintln(os.Stderr, "Falta --log-file (obligatorio con --debug)")
		os.Exit(2)
	}
	if username == "" || jfrogToken == "" {
		missing := []string{}
		if username == "" {
			missing = append(missing, "USERNAME_ARTIFACTORY")
		}
		if jfrogToken == "" {
			missing = append(missing, "TOKEN_ARTIFACTORY")
		}
		fmt.Fprintf(os.Stderr, "Faltan parametros: %s\n", joinComma(missing))
		os.Exit(2)
	}

	logger, closer, err := setupLogger(*debug, *logFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "No se pudo preparar el logger: %v\n", err)
		os.Exit(2)
	}
	if closer != nil {
		defer closer()
	}

	client := artifactory.NewClient(*baseURL, username, jfrogToken, 0, logger)
	model := tui.NewModel(client, logger, *allowDelete)

	prog := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error ejecutando TUI: %v\n", err)
		os.Exit(1)
	}
}

func joinComma(items []string) string {
	if len(items) == 0 {
		return ""
	}
	out := items[0]
	for i := 1; i < len(items); i++ {
		out += ", " + items[i]
	}
	return out
}

func setupLogger(debug bool, logFile string) (*slog.Logger, func() error, error) {
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}
	opts := &slog.HandlerOptions{Level: level}

	if logFile == "" {
		return slog.New(slog.NewTextHandler(io.Discard, opts)), nil, nil
	}

	f, err := os.OpenFile(logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, err
	}
	handler := slog.NewTextHandler(f, opts)
	return slog.New(handler), f.Close, nil
}
