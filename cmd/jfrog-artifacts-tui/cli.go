package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"jfrog/internal/artifactory"
	"jfrog/internal/tui"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	commandCheckVersion  = "check-version"
	commandDeleteVersion = "delete-version"
)

type globalOptions struct {
	baseURL     string
	logFile     string
	debug       bool
	allowDelete bool
}

type runtime struct {
	client *artifactory.Client
	logger *slog.Logger
	closer func() error
	opts   globalOptions
}

type checkVersionOptions struct {
	globalOptions
	repo      string
	basePath  string
	component string
	versions  []string
}

type deleteVersionOptions struct {
	globalOptions
	repo      string
	basePath  string
	component string
	versions  []string
	yes       bool
}

type stringListFlag []string

func (s *stringListFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringListFlag) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("valor vacio")
	}
	*s = append(*s, value)
	return nil
}

func run(args []string) int {
	cmd, cmdArgs := findCommand(args)
	if cmd == "" {
		return runTUICommand(args)
	}

	switch cmd {
	case commandCheckVersion:
		return runCheckVersionCommand(cmdArgs)
	case commandDeleteVersion:
		return runDeleteVersionCommand(cmdArgs)
	default:
		fmt.Fprintf(os.Stderr, "Comando no soportado: %s\n\n", cmd)
		printRootUsage(os.Stderr)
		return 2
	}
}

func runTUICommand(args []string) int {
	var opts globalOptions
	fs := flag.NewFlagSet("jfrog-artifacts-tui", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	bindGlobalFlags(fs, &opts)
	fs.Usage = func() {
		printRootUsage(os.Stderr)
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "Argumentos no reconocidos: %s\n\n", strings.Join(fs.Args(), " "))
		printRootUsage(os.Stderr)
		return 2
	}

	rt, err := newRuntime(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer closeRuntime(rt)

	model := tui.NewModel(rt.client, rt.logger, opts.allowDelete)
	prog := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := prog.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error ejecutando TUI: %v\n", err)
		return 1
	}
	return 0
}

func runCheckVersionCommand(args []string) int {
	opts, showHelp, err := parseCheckVersionOptions(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if showHelp {
		return 0
	}

	rt, err := newRuntime(opts.globalOptions)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer closeRuntime(rt)

	return executeCheckVersion(rt, opts, os.Stdout, os.Stderr)
}

func runDeleteVersionCommand(args []string) int {
	opts, showHelp, err := parseDeleteVersionOptions(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if showHelp {
		return 0
	}

	rt, err := newRuntime(opts.globalOptions)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer closeRuntime(rt)

	return executeDeleteVersion(rt, opts, os.Stdout, os.Stderr)
}

func parseCheckVersionOptions(args []string) (checkVersionOptions, bool, error) {
	var (
		opts     checkVersionOptions
		versions stringListFlag
	)

	fs := flag.NewFlagSet(commandCheckVersion, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	bindGlobalFlags(fs, &opts.globalOptions)
	fs.StringVar(&opts.repo, "repo", "", "Repositorio Artifactory")
	fs.StringVar(&opts.basePath, "base-path", "", "Path base dentro del repo")
	fs.StringVar(&opts.component, "component", "", "Nombre del componente")
	fs.Var(&versions, "version", "Version a comprobar (repetible)")
	fs.Usage = func() {
		printCheckVersionUsage(os.Stderr)
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return checkVersionOptions{}, true, nil
		}
		return checkVersionOptions{}, false, err
	}

	opts.repo = strings.TrimSpace(opts.repo)
	opts.basePath = strings.Trim(strings.TrimSpace(opts.basePath), "/")
	opts.component = strings.TrimSpace(opts.component)
	opts.versions = append(opts.versions, versions...)
	opts.versions = append(opts.versions, fs.Args()...)
	opts.versions = normalizeValues(opts.versions)

	if opts.repo == "" {
		return checkVersionOptions{}, false, fmt.Errorf("Falta --repo")
	}
	if opts.component == "" {
		return checkVersionOptions{}, false, fmt.Errorf("Falta --component")
	}
	if len(opts.versions) == 0 {
		return checkVersionOptions{}, false, fmt.Errorf("Indica al menos una version con --version o como argumento final")
	}
	return opts, false, nil
}

func parseDeleteVersionOptions(args []string) (deleteVersionOptions, bool, error) {
	var (
		opts     deleteVersionOptions
		versions stringListFlag
	)

	fs := flag.NewFlagSet(commandDeleteVersion, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	bindGlobalFlags(fs, &opts.globalOptions)
	fs.StringVar(&opts.repo, "repo", "", "Repositorio Artifactory")
	fs.StringVar(&opts.basePath, "base-path", "", "Path base dentro del repo")
	fs.StringVar(&opts.component, "component", "", "Nombre del componente")
	fs.Var(&versions, "version", "Version a borrar (repetible)")
	fs.BoolVar(&opts.yes, "yes", false, "Confirma el borrado no interactivo")
	fs.Usage = func() {
		printDeleteVersionUsage(os.Stderr)
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return deleteVersionOptions{}, true, nil
		}
		return deleteVersionOptions{}, false, err
	}

	opts.repo = strings.TrimSpace(opts.repo)
	opts.basePath = strings.Trim(strings.TrimSpace(opts.basePath), "/")
	opts.component = strings.TrimSpace(opts.component)
	opts.versions = append(opts.versions, versions...)
	opts.versions = append(opts.versions, fs.Args()...)
	opts.versions = normalizeValues(opts.versions)

	if opts.repo == "" {
		return deleteVersionOptions{}, false, fmt.Errorf("Falta --repo")
	}
	if opts.component == "" {
		return deleteVersionOptions{}, false, fmt.Errorf("Falta --component")
	}
	if len(opts.versions) == 0 {
		return deleteVersionOptions{}, false, fmt.Errorf("Indica al menos una version con --version o como argumento final")
	}
	if !opts.yes {
		return deleteVersionOptions{}, false, fmt.Errorf("Falta --yes para confirmar el borrado no interactivo")
	}
	return opts, false, nil
}

func executeCheckVersion(rt *runtime, opts checkVersionOptions, stdout, stderr io.Writer) int {
	ctx := context.Background()
	parent := joinPath(opts.basePath, opts.component)
	exitCode := 0

	for _, version := range opts.versions {
		meta, exists, err := rt.client.FindFolder(ctx, opts.repo, parent, version)
		if err != nil {
			fmt.Fprintf(stderr, "Error comprobando %s/%s: %v\n", opts.component, version, err)
			return 3
		}
		path := joinPath(parent, version)
		url := rt.client.ArtifactURL(opts.repo, path)
		if !strings.HasSuffix(url, "/") {
			url += "/"
		}

		status := "missing"
		created := "?"
		modified := "?"
		if exists {
			status = "exists"
			created = orUnknown(meta.Created)
			modified = orUnknown(meta.Modified)
		} else {
			exitCode = 1
		}

		printVersionStatus(stdout, status, opts.repo, opts.component, version, path, created, modified, url)
	}

	return exitCode
}

func executeDeleteVersion(rt *runtime, opts deleteVersionOptions, stdout, stderr io.Writer) int {
	if !opts.allowDelete {
		fmt.Fprintln(stderr, "Borrado deshabilitado: usa --allow-delete")
		return 2
	}

	ctx := context.Background()
	parent := joinPath(opts.basePath, opts.component)
	exitCode := 0

	for _, version := range opts.versions {
		meta, exists, err := rt.client.FindFolder(ctx, opts.repo, parent, version)
		if err != nil {
			fmt.Fprintf(stderr, "Error consultando %s/%s antes de borrar: %v\n", opts.component, version, err)
			return 3
		}

		path := joinPath(parent, version)
		url := rt.client.ArtifactURL(opts.repo, path)
		if !strings.HasSuffix(url, "/") {
			url += "/"
		}

		if !exists {
			printVersionStatus(stdout, "missing", opts.repo, opts.component, version, path, "?", "?", url)
			exitCode = 1
			continue
		}

		if err := rt.client.DeleteVersion(ctx, opts.repo, opts.basePath, opts.component, version); err != nil {
			printVersionStatus(stdout, "delete-error", opts.repo, opts.component, version, path, orUnknown(meta.Created), orUnknown(meta.Modified), url)
			fmt.Fprintf(stderr, "Error borrando %s/%s: %v\n", opts.component, version, err)
			exitCode = 1
			continue
		}

		_, stillExists, err := rt.client.FindFolder(ctx, opts.repo, parent, version)
		if err != nil {
			fmt.Fprintf(stderr, "Error verificando borrado de %s/%s: %v\n", opts.component, version, err)
			return 3
		}
		if stillExists {
			printVersionStatus(stdout, "still-present", opts.repo, opts.component, version, path, orUnknown(meta.Created), orUnknown(meta.Modified), url)
			exitCode = 1
			continue
		}

		printVersionStatus(stdout, "deleted", opts.repo, opts.component, version, path, orUnknown(meta.Created), orUnknown(meta.Modified), url)
	}

	return exitCode
}

func newRuntime(opts globalOptions) (*runtime, error) {
	opts.baseURL = strings.TrimSpace(opts.baseURL)
	opts.logFile = strings.TrimSpace(opts.logFile)

	if opts.baseURL == "" {
		return nil, fmt.Errorf("Falta --base-url (obligatorio)")
	}
	if opts.debug && opts.logFile == "" {
		return nil, fmt.Errorf("Falta --log-file (obligatorio con --debug)")
	}

	username := os.Getenv("USERNAME_ARTIFACTORY")
	if username == "" {
		username = os.Getenv("JFROG_USER")
	}
	jfrogToken := os.Getenv("TOKEN_ARTIFACTORY")
	if jfrogToken == "" {
		jfrogToken = os.Getenv("JFROG_TOKEN")
	}
	if username == "" || jfrogToken == "" {
		missing := []string{}
		if username == "" {
			missing = append(missing, "USERNAME_ARTIFACTORY")
		}
		if jfrogToken == "" {
			missing = append(missing, "TOKEN_ARTIFACTORY")
		}
		return nil, fmt.Errorf("Faltan parametros: %s", joinComma(missing))
	}

	logger, closer, err := setupLogger(opts.debug, opts.logFile)
	if err != nil {
		return nil, fmt.Errorf("No se pudo preparar el logger: %w", err)
	}

	return &runtime{
		client: artifactory.NewClient(opts.baseURL, username, jfrogToken, 0, logger),
		logger: logger,
		closer: closer,
		opts:   opts,
	}, nil
}

func closeRuntime(rt *runtime) {
	if rt == nil || rt.closer == nil {
		return
	}
	_ = rt.closer()
}

func bindGlobalFlags(fs *flag.FlagSet, opts *globalOptions) {
	fs.StringVar(&opts.baseURL, "base-url", "", "URL base de Artifactory (obligatorio)")
	fs.StringVar(&opts.logFile, "log-file", "", "Ruta del fichero de logs (requerido con --debug)")
	fs.BoolVar(&opts.debug, "debug", false, "Activa logs DEBUG (requiere --log-file)")
	fs.BoolVar(&opts.allowDelete, "allow-delete", false, "Habilita borrados (por defecto: solo lectura)")
}

func findCommand(args []string) (string, []string) {
	expectValue := false
	for i, arg := range args {
		if expectValue {
			expectValue = false
			continue
		}

		switch arg {
		case "--base-url", "--log-file":
			expectValue = true
			continue
		}

		if strings.HasPrefix(arg, "--base-url=") || strings.HasPrefix(arg, "--log-file=") {
			continue
		}
		if strings.HasPrefix(arg, "-") {
			continue
		}

		switch arg {
		case commandCheckVersion, commandDeleteVersion:
			rest := make([]string, 0, len(args)-1)
			rest = append(rest, args[:i]...)
			rest = append(rest, args[i+1:]...)
			return arg, rest
		default:
			return "", nil
		}
	}
	return "", nil
}

func normalizeValues(values []string) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		out = append(out, v)
	}
	return out
}

func joinPath(basePath, seg string) string {
	base := strings.Trim(strings.TrimSpace(basePath), "/")
	s := strings.Trim(strings.TrimSpace(seg), "/")
	if base == "" {
		return s
	}
	if s == "" {
		return base
	}
	return base + "/" + s
}

func orUnknown(value string) string {
	if strings.TrimSpace(value) == "" {
		return "?"
	}
	return value
}

func printVersionStatus(w io.Writer, status, repo, component, version, path, created, modified, url string) {
	fmt.Fprintf(
		w,
		"status=%q repo=%q component=%q version=%q path=%q created=%q modified=%q url=%q\n",
		status,
		repo,
		component,
		version,
		path,
		created,
		modified,
		url,
	)
}

func printRootUsage(w io.Writer) {
	fmt.Fprintln(w, "Uso:")
	fmt.Fprintln(w, "  jfrog-artifacts-tui --base-url <url> [opciones-globales]")
	fmt.Fprintln(w, "  jfrog-artifacts-tui [opciones-globales] check-version --repo <repo> --component <component> [--base-path <path>] <version>...")
	fmt.Fprintln(w, "  jfrog-artifacts-tui [opciones-globales] delete-version --repo <repo> --component <component> [--base-path <path>] --allow-delete --yes <version>...")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcomandos:")
	fmt.Fprintf(w, "  %s    Comprueba si una o varias versiones existen\n", commandCheckVersion)
	fmt.Fprintf(w, "  %s   Borra una o varias versiones y verifica su ausencia\n", commandDeleteVersion)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Opciones globales:")
	fmt.Fprintln(w, "  --base-url       URL base de Artifactory")
	fmt.Fprintln(w, "  --allow-delete   Habilita borrados")
	fmt.Fprintln(w, "  --log-file       Fichero de log (obligatorio con --debug)")
	fmt.Fprintln(w, "  --debug          Activa logs DEBUG")
}

func printCheckVersionUsage(w io.Writer) {
	fmt.Fprintln(w, "Uso:")
	fmt.Fprintln(w, "  jfrog-artifacts-tui [opciones-globales] check-version --repo <repo> --component <component> [--base-path <path>] <version>...")
	fmt.Fprintln(w, "  jfrog-artifacts-tui [opciones-globales] check-version --repo <repo> --component <component> [--base-path <path>] --version <v1> --version <v2>")
}

func printDeleteVersionUsage(w io.Writer) {
	fmt.Fprintln(w, "Uso:")
	fmt.Fprintln(w, "  jfrog-artifacts-tui [opciones-globales] delete-version --repo <repo> --component <component> [--base-path <path>] --allow-delete --yes <version>...")
	fmt.Fprintln(w, "  jfrog-artifacts-tui [opciones-globales] delete-version --repo <repo> --component <component> [--base-path <path>] --allow-delete --yes --version <v1> --version <v2>")
}
