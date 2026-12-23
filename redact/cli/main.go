// File: "main.go"

package redactcli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/version"
	"github.com/azorg/xlog"
)

// IO carries standard streams for testable CLI execution.
type IO struct {
	// Stdin is the input stream.
	Stdin io.Reader

	// Stdout is the output stream.
	Stdout io.Writer

	// Stderr is the diagnostic stream.
	Stderr io.Writer
}

// Main runs the redact command dispatcher and returns a process exit code.
func Main(args []string, streams IO) int {
	if streams.Stdin == nil {
		streams.Stdin = os.Stdin
	}
	if streams.Stdout == nil {
		streams.Stdout = os.Stdout
	}
	if streams.Stderr == nil {
		streams.Stderr = os.Stderr
	}
	argv := args
	if len(argv) > 0 {
		argv = argv[1:]
	}
	cliArgs, logArgs := extractLogArgs(argv)
	logger, logErr := newLogger(logArgs, streams)
	if logErr != nil {
		fmt.Fprintf(streams.Stderr, "redact: %v\n", logErr)
		return 2
	}
	opts, err := parseArgs(cliArgs)
	if err != nil {
		return fail(logger, err)
	}
	if opts.helpShort || opts.helpFull {
		cmd := opts.helpCommand
		if cmd == "" && (opts.mode == "mask" || opts.mode == "restore") {
			cmd = opts.mode
		}
		if !helpCommandKnown(cmd) {
			return fail(logger, fmt.Errorf("unknown help command %q", cmd))
		}
		mode := "full"
		if opts.helpShort {
			mode = "short"
		}
		printHelp(streams.Stdout, cmd, mode)
		return 0
	}
	if opts.mode == "help" {
		if !helpCommandKnown(opts.helpCommand) {
			return fail(logger, fmt.Errorf("unknown help command %q", opts.helpCommand))
		}
		printHelp(streams.Stdout, opts.helpCommand, "full")
		return 0
	}
	if opts.mode == "version" {
		fmt.Fprintf(streams.Stdout, "redact %s\n", version.BuildInfo())
		return 0
	}
	if opts.dictionary == "" {
		opts.dictionary = strings.TrimSpace(os.Getenv("WE_REDACT_DICTIONARY"))
	}
	if err := preparePaths(&opts); err != nil {
		return fail(logger, err)
	}
	if opts.mode == "mask" || opts.mode == "restore" {
		if opts.dictionary == "" {
			return fail(logger, errors.New("dictionary is required (use -d FILE or WE_REDACT_DICTIONARY)"))
		}
		if sameFilePath(opts.output, opts.dictionary) {
			return fail(logger, errors.New("output and dictionary must be different files"))
		}
		for _, file := range opts.files {
			if sameFilePath(file, opts.dictionary) {
				return fail(logger, errors.New("dictionary must not overwrite an input file"))
			}
		}
	}
	switch opts.mode {
	case "mask":
		return runMask(opts, streams, logger)
	case "restore":
		return runRestore(opts, streams, logger)
	case "render":
		return runRender(opts, streams, logger)
	default:
		return fail(logger, fmt.Errorf("unsupported mode %q", opts.mode))
	}
}

func fail(logger *xlog.Logger, err error) int {
	logError(logger, "redact failed", "error", err)
	return 2
}

func preparePaths(opts *options) error {
	opts.workDir = expandUserPath(opts.workDir)
	if opts.workDir != "" {
		if err := os.Chdir(opts.workDir); err != nil {
			return errors.New("cannot change working directory")
		}
	}
	opts.configPath = expandUserPath(opts.configPath)
	if opts.agentDir == "" {
		if env := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); env != "" {
			opts.agentDir = expandUserPath(env)
		}
	}
	opts.agentDir = expandUserPath(opts.agentDir)
	opts.dictionary = expandUserPath(opts.dictionary)
	opts.output = expandUserPath(opts.output)
	for i, file := range opts.files {
		if file != "-" {
			opts.files[i] = expandUserPath(file)
		}
	}
	if opts.agentDir != "" {
		if err := os.Setenv("WE_AGENT_DIR", opts.agentDir); err != nil {
			return errors.New("cannot set agent directory")
		}
	}
	return nil
}

func runMask(opts options, streams IO, logger *xlog.Logger) int {
	cfg, err := loadConfig(opts)
	if err != nil {
		return fail(logger, fmt.Errorf("configuration: %w", err))
	}
	engine, err := redact.NewChecked(applyOptions(cfg, opts))
	if err != nil {
		return fail(logger, fmt.Errorf("configuration: %w", err))
	}
	entries, err := loadDictionary(opts.dictionary, opts.dictFormat, false)
	if err != nil {
		return fail(logger, err)
	}
	if err := engine.ImportVault(entries); err != nil {
		return fail(logger, err)
	}
	input, err := readInputs(opts.files, streams.Stdin)
	if err != nil {
		return fail(logger, err)
	}
	masked := engine.MaskForProvider(string(input))
	out := []byte(masked)
	if opts.render {
		out = renderBytes(masked, opts, outputTTY(opts.output, streams.Stdout))
	}
	if err := writeOutput(opts.output, out, streams.Stdout); err != nil {
		return fail(logger, err)
	}
	if err := writeDictionary(opts.dictionary, opts.dictFormat, engine.Style(), engine.Vault()); err != nil {
		return fail(logger, err)
	}
	return 0
}

func runRestore(opts options, streams IO, logger *xlog.Logger) int {
	entries, err := loadDictionary(opts.dictionary, opts.dictFormat, true)
	if err != nil {
		return fail(logger, err)
	}
	input, err := readInputs(opts.files, streams.Stdin)
	if err != nil {
		return fail(logger, err)
	}
	restored, unresolved := restoreText(string(input), entries)
	if opts.strict && unresolved > 0 {
		return fail(logger, errors.New("unresolved placeholder tokens remain (--strict)"))
	}
	out := []byte(restored)
	if opts.render {
		out = renderBytes(restored, opts, outputTTY(opts.output, streams.Stdout))
	}
	if err := writeOutput(opts.output, out, streams.Stdout); err != nil {
		return fail(logger, err)
	}
	if unresolved > 0 {
		logError(logger, "unresolved placeholder tokens preserved", "count", unresolved)
		return 1
	}
	return 0
}

func runRender(opts options, streams IO, logger *xlog.Logger) int {
	input, err := readInputs(opts.files, streams.Stdin)
	if err != nil {
		return fail(logger, err)
	}
	out := renderBytes(string(input), opts, outputTTY(opts.output, streams.Stdout))
	if err := writeOutput(opts.output, out, streams.Stdout); err != nil {
		return fail(logger, err)
	}
	return 0
}

func sameFilePath(a, b string) bool {
	if a == "" || b == "" || a == "-" || b == "-" {
		return false
	}
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return filepath.Clean(absA) == filepath.Clean(absB)
}

// EOF: "main.go"
