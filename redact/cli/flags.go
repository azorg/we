// File: "flags.go"

package redactcli

import (
	"fmt"
	"strconv"
	"strings"
)

// options holds parsed command-line options.
type options struct {
	// mode is mask, restore, render, help or version.
	mode string

	// explicitMode reports whether a mode word or service command was given
	// explicitly (an implicit mask does not count).
	explicitMode bool

	// helpShort requests the short -h/--h help.
	helpShort bool

	// helpFull requests the full -help/--help help.
	helpFull bool

	// helpCommand selects help for a mode.
	helpCommand string

	// files are input file operands; "-" means stdin.
	files []string

	// output is the output file path; "-" or empty means stdout.
	output string

	// dictionary is the reversible dictionary path.
	dictionary string

	// dictFormat is yaml or json; empty selects by extension.
	dictFormat string

	// configPath is an explicit we-compatible configuration file.
	configPath string

	// agentDir overrides WE_AGENT_DIR.
	agentDir string

	// workDir changes the working directory before processing.
	workDir string

	// strict makes unresolved restore tokens an error.
	strict bool

	// render enables Markdown rendering only when explicitly set.
	render bool

	// color is auto, always or never.
	color string

	// colorSet reports whether --color/--no-color was supplied.
	colorSet bool

	// noColor is the --no-color alias.
	noColor bool

	// width is the render width in cells.
	width int

	// widthSet reports whether --width was supplied.
	widthSet bool

	// mermaid is off, final or streaming.
	mermaid string

	// mermaidSet reports whether --mermaid was supplied.
	mermaidSet bool

	// style overrides redaction.style when styleSet is true.
	style    string
	styleSet bool

	// entities overrides redaction.entities when entitiesSet is true.
	entities    []string
	entitiesSet bool

	// allow appends literals to redaction.allowlist.
	allow []string

	// tags merges VALUE=KIND entries into redaction.tags.
	tags map[string]string

	// markers overrides redaction.markers.enabled when non-nil.
	markers *bool

	// markerPrefix, markerClose and markerEscape override markers fields.
	markerPrefix *string
	markerClose  *string
	markerEscape *string
}

// parseArgs parses command arguments (without argv[0]).
func parseArgs(args []string) (options, error) {
	opts := options{color: "auto", mermaid: "final", tags: map[string]string{}}
	modeSet := false
	endOpts := false
	helpFor := ""

	setMode := func(mode string) error {
		if modeSet {
			return fmt.Errorf("unexpected mode %q", mode)
		}
		opts.mode = mode
		opts.explicitMode = true
		modeSet = true
		return nil
	}

	addPositional := func(arg string) error {
		if helpFor == "help" {
			if opts.helpCommand != "" {
				return fmt.Errorf("help accepts at most one command")
			}
			switch arg {
			case "mask", "restore", "help", "version":
				opts.helpCommand = arg
				return nil
			default:
				return fmt.Errorf("unknown help command %q", arg)
			}
		}
		if !modeSet {
			if !endOpts {
				switch arg {
				case "mask", "restore":
					return setMode(arg)
				case "help":
					opts.mode = "help"
					opts.explicitMode = true
					helpFor = "help"
					modeSet = true
					return nil
				case "version":
					opts.mode = "version"
					opts.explicitMode = true
					modeSet = true
					return nil
				}
			}
			opts.mode = "mask"
			modeSet = true
		}
		if opts.mode == "help" {
			if opts.helpCommand != "" {
				return fmt.Errorf("help accepts at most one command")
			}
			opts.helpCommand = arg
			return nil
		}
		if opts.mode == "version" {
			return fmt.Errorf("version accepts no operands")
		}
		opts.files = append(opts.files, arg)
		return nil
	}

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !endOpts && arg == "--" {
			endOpts = true
			continue
		}
		argPrefix := "--"
		if !endOpts && strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && len(arg) > 2 {
			if name, _, _ := splitLong("-" + arg); isLongOption(name) {
				arg = "-" + arg
				argPrefix = "-"
			}
		}
		if !endOpts && strings.HasPrefix(arg, "--") && len(arg) > 2 {
			name, value, hasValue := splitLong(arg)
			next := func() (string, error) {
				if hasValue {
					return value, nil
				}
				if i+1 >= len(args) {
					return "", fmt.Errorf("option %s%s requires a value", argPrefix, name)
				}
				i++
				return args[i], nil
			}
			switch name {
			case "h":
				opts.helpShort = true
			case "help":
				opts.helpFull = true
			case "version":
				opts.mode = "version"
				opts.explicitMode = true
				modeSet = true
			case "output":
				v, err := next()
				if err != nil {
					return opts, err
				}
				opts.output = v
			case "dictionary":
				v, err := next()
				if err != nil {
					return opts, err
				}
				opts.dictionary = v
			case "dict-format":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if err := setDictFormat(&opts, v); err != nil {
					return opts, err
				}
			case "config":
				v, err := next()
				if err != nil {
					return opts, err
				}
				opts.configPath = v
			case "agent-dir":
				v, err := next()
				if err != nil {
					return opts, err
				}
				opts.agentDir = v
			case "workdir":
				v, err := next()
				if err != nil {
					return opts, err
				}
				opts.workDir = v
			case "strict":
				opts.strict = true
			case "render":
				opts.render = true
			case "color":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if err := setColor(&opts, v); err != nil {
					return opts, err
				}
			case "no-color":
				opts.noColor = true
				opts.color = "never"
				opts.colorSet = true
			case "width":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if err := setWidth(&opts, v); err != nil {
					return opts, err
				}
			case "mermaid":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if err := setMermaid(&opts, v); err != nil {
					return opts, err
				}
			case "style":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if v != "surrogate" && v != "placeholder" {
					return opts, fmt.Errorf("invalid style (use surrogate|placeholder)")
				}
				opts.style = v
				opts.styleSet = true
			case "entities":
				v, err := next()
				if err != nil {
					return opts, err
				}
				opts.entities = splitList(v)
				opts.entitiesSet = true
			case "allow":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if v == "" {
					return opts, fmt.Errorf("--allow requires a non-empty value")
				}
				opts.allow = append(opts.allow, v)
			case "tag":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if err := addTag(&opts, v); err != nil {
					return opts, err
				}
			case "markers":
				t := true
				opts.markers = &t
			case "no-markers":
				f := false
				opts.markers = &f
			case "marker-prefix":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if v == "" {
					return opts, fmt.Errorf("--marker-prefix requires a non-empty value")
				}
				opts.markerPrefix = &v
			case "marker-close":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if v == "" {
					return opts, fmt.Errorf("--marker-close requires a non-empty value")
				}
				opts.markerClose = &v
			case "marker-escape":
				v, err := next()
				if err != nil {
					return opts, err
				}
				if v == "" {
					return opts, fmt.Errorf("--marker-escape requires a non-empty value")
				}
				opts.markerEscape = &v
			default:
				return opts, fmt.Errorf("unknown option --%s", name)
			}
			continue
		}
		if !endOpts && strings.HasPrefix(arg, "-") && arg != "-" {
			if arg == "-h" {
				opts.helpShort = true
				continue
			}
			if arg == "-help" {
				opts.helpFull = true
				continue
			}
			if arg == "-v" || arg == "-version" {
				opts.mode = "version"
				opts.explicitMode = true
				modeSet = true
				continue
			}
			if len(arg) >= 2 {
				short := arg[1]
				switch short {
				case 'o', 'd', 'w', 'C':
					v := arg[2:]
					if strings.HasPrefix(v, "=") {
						v = v[1:]
					}
					if v == "" {
						if i+1 >= len(args) {
							return opts, fmt.Errorf("option -%c requires a value", short)
						}
						i++
						v = args[i]
					}
					switch short {
					case 'o':
						opts.output = v
					case 'd':
						opts.dictionary = v
					case 'C':
						opts.workDir = v
					case 'w':
						if err := setWidth(&opts, v); err != nil {
							return opts, err
						}
					}
					continue
				}
			}
			return opts, fmt.Errorf("unknown option %s", arg)
		}
		if err := addPositional(arg); err != nil {
			return opts, err
		}
	}
	if opts.helpShort || opts.helpFull {
		cmd := opts.helpCommand
		if cmd == "" && (opts.mode == "mask" || opts.mode == "restore") {
			cmd = opts.mode
		}
		if cmd != "" {
			opts.helpCommand = cmd
		}
		return opts, nil
	}
	if opts.mode == "help" {
		return opts, nil
	}
	if opts.mode == "version" {
		return opts, nil
	}
	if !opts.explicitMode {
		if opts.render {
			opts.mode = "render"
		} else if opts.mode == "" {
			opts.mode = "mask"
		}
	}
	if opts.mode == "" {
		opts.mode = "mask"
	}
	if opts.strict && opts.mode != "restore" {
		return opts, fmt.Errorf("--strict is only valid with restore")
	}
	if (opts.colorSet || opts.noColor || opts.widthSet || opts.mermaidSet) && !opts.render {
		return opts, fmt.Errorf("render options require --render")
	}
	return opts, nil
}

// isLongOption reports whether name is a known long option (with one or two
// leading dashes).
func isLongOption(name string) bool {
	switch name {
	case "h", "help", "version", "output", "dictionary", "dict-format",
		"config", "agent-dir", "workdir", "strict", "render", "color",
		"no-color", "width", "mermaid", "style", "entities", "allow",
		"tag", "markers", "no-markers", "marker-prefix", "marker-close",
		"marker-escape":
		return true
	}
	return false
}

// splitLong splits --name=value into name, value and hasValue.
func splitLong(arg string) (string, string, bool) {
	raw := strings.TrimPrefix(arg, "--")
	if idx := strings.IndexByte(raw, '='); idx >= 0 {
		return raw[:idx], raw[idx+1:], true
	}
	return raw, "", false
}

func setDictFormat(opts *options, v string) error {
	v = strings.ToLower(strings.TrimSpace(v))
	if v != "yaml" && v != "json" {
		return fmt.Errorf("invalid --dict-format (use yaml|json)")
	}
	opts.dictFormat = v
	return nil
}

func setColor(opts *options, v string) error {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "auto", "always", "never":
		opts.color = v
		opts.colorSet = true
		return nil
	default:
		return fmt.Errorf("invalid --color (use auto|always|never)")
	}
}

func setWidth(opts *options, v string) error {
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 0 {
		return fmt.Errorf("invalid --width (use a non-negative integer)")
	}
	opts.width = n
	opts.widthSet = true
	return nil
}

func setMermaid(opts *options, v string) error {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "off", "final", "streaming":
		opts.mermaid = v
		opts.mermaidSet = true
		return nil
	default:
		return fmt.Errorf("invalid --mermaid (use off|final|streaming)")
	}
}

func addTag(opts *options, raw string) error {
	idx := strings.IndexByte(raw, '=')
	if idx <= 0 || idx == len(raw)-1 {
		return fmt.Errorf("invalid --tag (use VALUE=KIND)")
	}
	value := raw[:idx]
	kind := strings.ToUpper(strings.TrimSpace(raw[idx+1:]))
	if value == "" || kind == "" {
		return fmt.Errorf("invalid --tag (use VALUE=KIND)")
	}
	opts.tags[value] = kind
	return nil
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// EOF: "flags.go"
