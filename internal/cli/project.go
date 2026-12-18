package cli

import (
	"errors"
	"strings"
)

// ParseProject extracts the global project selector before dispatching any
// command. Opaque command/script arguments and everything after -- stay literal.
func ParseProject(args []string) (dir string, rest []string, err error) {
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		name, value, inline := strings.Cut(arg, "=")
		if name == "--project" {
			if dir != "" {
				return "", nil, errors.New("--project можно указать только один раз")
			}
			if !inline {
				if i+1 == len(args) || strings.HasPrefix(args[i+1], "-") {
					return "", nil, errors.New("--project требует путь к папке проекта")
				}
				i++
				value = args[i]
			}
			if strings.TrimSpace(value) == "" {
				return "", nil, errors.New("--project требует непустой путь к папке проекта")
			}
			dir = value
			continue
		}
		rest = append(rest, arg)
		// --exec/-e carry a single literal command, and --run-file a literal
		// filename. Their values may themselves be named --project.
		switch strings.ToLower(arg) {
		case "--exec", "-e", "--run-file":
			if i+1 < len(args) {
				i++
				rest = append(rest, args[i])
			}
		}
	}
	return dir, rest, nil
}
