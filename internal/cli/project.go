package cli

import (
	"errors"
	"strings"
)

// ParseProject extracts the global project selector before dispatching any
// command. Opaque command/script arguments and everything after -- stay literal.
func ParseProject(args []string, list []Command) (dir string, rest []string, err error) {
	var command Command
	rest = make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		name, value, inline := strings.Cut(arg, "=")
		if name == projectFlag.Name {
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
		if len(rest) == 0 {
			command, _ = Find(list, arg)
		}
		rest = append(rest, arg)
		if command.flag(arg).Literal && i+1 < len(args) {
			i++
			rest = append(rest, args[i])
		}
	}
	return dir, rest, nil
}
