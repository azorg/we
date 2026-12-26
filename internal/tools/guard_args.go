// File: "guard_args.go"

package tools

import "strings"

// shellPathCheckArgs returns the command arguments that may be filesystem
// paths for the secret-path guard. Search patterns in grep/rg are not paths;
// pattern files and search paths remain checked. Other commands keep all
// arguments checked as before.
func shellPathCheckArgs(cmdName string, args []string) []string {
	switch cmdName {
	case "grep", "egrep", "fgrep":
		return searchPathArgs(args, false)
	case "rg":
		return searchPathArgs(args, true)
	default:
		return args
	}
}

// searchPathArgs removes grep/rg pattern arguments while keeping option values
// that denote files and all positional paths. A pattern set with -e/--regexp
// means every positional argument is a path; otherwise the first positional
// argument is the pattern.
func searchPathArgs(args []string, ripgrep bool) []string {
	var positional []string
	patternSet := false
	skipNext := false
	longPattern := map[string]bool{"--regexp": true}
	longFile := map[string]bool{"--file": true}
	longValue := map[string]bool{
		"--include": true, "--exclude": true, "--exclude-dir": true,
		"--include-dir": true, "--label": true, "--color": true,
		"--colour": true, "--binary-files": true, "--directories": true,
		"--devices": true, "--max-count": true, "--after-context": true,
		"--before-context": true, "--context": true, "--group-separator": true,
		"--glob": true, "--iglob": true, "--type": true, "--type-not": true,
		"--type-add": true, "--encoding": true, "--max-depth": true,
		"--max-filesize": true, "--threads": true, "--sort": true, "--sortr": true,
		"--replace": true,
	}
	shortValue := map[byte]bool{
		'm': true, 'A': true, 'B': true, 'C': true, 'd': true, 'D': true,
	}
	if ripgrep {
		for _, ch := range []byte{'g', 't', 'T', 'r', 'E', 'j', 'M'} {
			shortValue[ch] = true
		}
		delete(shortValue, 'd')
		delete(shortValue, 'D')
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if skipNext {
			skipNext = false
			continue
		}
		if a == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "--") {
			name, value, hasValue := strings.Cut(a, "=")
			switch {
			case longPattern[name]:
				patternSet = true
				if !hasValue {
					skipNext = true
				}
			case longFile[name]:
				patternSet = true
				if hasValue {
					positional = append(positional, value)
				} else if i+1 < len(args) {
					i++
					positional = append(positional, args[i])
				}
			case longValue[name]:
				if !hasValue {
					skipNext = true
				}
			}
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			for j := 1; j < len(a); j++ {
				ch := a[j]
				switch {
				case ch == 'e':
					patternSet = true
					if j < len(a)-1 {
						j = len(a)
					} else {
						skipNext = true
					}
				case ch == 'f':
					patternSet = true
					if j < len(a)-1 {
						positional = append(positional, a[j+1:])
					} else if i+1 < len(args) {
						i++
						positional = append(positional, args[i])
					}
					j = len(a)
				case shortValue[ch]:
					if j == len(a)-1 {
						skipNext = true
					}
					j = len(a)
				}
			}
			continue
		}
		positional = append(positional, a)
	}
	if !patternSet && len(positional) > 0 {
		positional = positional[1:]
	}
	return positional
}

// EOF: "guard_args.go"
