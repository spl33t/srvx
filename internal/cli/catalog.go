package cli

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/targets"
)

func List(registry map[string]Command) ([]Command, error) {
	list := make([]Command, 0, len(registry))
	names := make(map[string]string, len(registry))
	defaultID := ""
	for id, entry := range registry {
		entry.ID = id
		if entry.Run == nil || entry.Label == "" || entry.Description == "" || entry.Project > NoProject {
			return nil, fmt.Errorf("commands/%s/command.go: проверьте Run, Label, Description и Project", id)
		}
		if entry.Platforms == nil {
			entry.Platforms = targets.Systems()
		}
		if len(entry.Platforms) == 0 {
			return nil, fmt.Errorf("команда %q не поддерживает ни одну ОС клиента", id)
		}
		if err := validatePlatforms(id, "Platforms", entry.Platforms, targets.Systems()); err != nil {
			return nil, err
		}
		if err := validatePlatforms(id, "ServerPlatforms", entry.ServerPlatforms, []string{"windows", "linux"}); err != nil {
			return nil, err
		}
		if err := entry.validateFlags(); err != nil {
			return nil, err
		}
		if entry.Default {
			if defaultID != "" {
				return nil, fmt.Errorf("команды %q и %q обе указаны как команды по умолчанию", defaultID, id)
			}
			defaultID = id
		}
		for _, name := range append([]string{id}, entry.Aliases...) {
			key := strings.ToLower(name)
			if key == "" || strings.ContainsAny(key, " \t\r\n=") || key == "help" || IsHelp(key) || key == projectFlag.Name || key == "--" || strings.HasPrefix(key, "__") {
				return nil, fmt.Errorf("команда %q использует недопустимое имя %q", id, name)
			}
			if first, ok := names[key]; ok {
				return nil, fmt.Errorf("команды %q и %q используют имя %q", first, id, name)
			}
			names[key] = id
		}
		list = append(list, entry)
	}
	slices.SortFunc(list, func(a, b Command) int {
		return cmp.Or(cmp.Compare(a.Order, b.Order), strings.Compare(a.ID, b.ID))
	})
	return list, nil
}

func Find(list []Command, name string) (Command, bool) {
	for _, cmd := range list {
		if strings.EqualFold(name, cmd.ID) || slices.ContainsFunc(cmd.Aliases, func(alias string) bool {
			return strings.EqualFold(name, alias)
		}) {
			return cmd, true
		}
	}
	return Command{}, false
}

func validatePlatforms(file, field string, values, supported []string) error {
	for i, value := range values {
		if !slices.Contains(supported, value) || slices.Contains(values[:i], value) {
			return fmt.Errorf("%s содержит недопустимое или повторное значение %q в %s", file, value, field)
		}
	}
	return nil
}

func (e Command) SupportsClient(os string) bool {
	return e.Platforms == nil || slices.Contains(e.Platforms, os)
}

func (e Command) SupportsServer(os string) bool {
	return len(e.ServerPlatforms) == 0 || slices.Contains(e.ServerPlatforms, os)
}

func IsHelp(value string) bool {
	return (Command{}).matches(helpFlag, value)
}

func WriteHelp(out io.Writer, list []Command) {
	fmt.Fprintln(out, "Использование: srvx [--project <папка>] <команда> [параметры]")
	fmt.Fprintln(out, "Общий параметр --project <папка> выбирает проект для любой команды.")
	fmt.Fprintln(out, "Без --project используется SRVX_PROJECT, затем PROJECT_DIR или текущая папка.")
	for _, entry := range list {
		names := strings.Join(append([]string{entry.ID}, entry.Aliases...), ", ")
		if entry.Description == "" {
			fmt.Fprintf(out, "  %s", names)
		} else {
			fmt.Fprintf(out, "  %-36s %s", names, entry.Description)
		}
		if entry.Platforms != nil && len(entry.Platforms) < len(targets.Systems()) {
			fmt.Fprintf(out, " [клиент %s]", strings.Join(entry.Platforms, ", "))
		}
		if len(entry.ServerPlatforms) > 0 {
			fmt.Fprintf(out, " [сервер %s]", strings.Join(entry.ServerPlatforms, ", "))
		}
		fmt.Fprintln(out)
	}
}
