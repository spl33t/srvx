package cli

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spl33t/srvx/srvx-go/internal/targets"
)

type ClientOS = targets.OS

const (
	WindowsClient = targets.Windows
	MacClient     = targets.Darwin
	LinuxClient   = targets.Linux
)

// ServerOS has no macOS variant. It cannot be passed as a client OS.
type ServerOS uint8

const (
	WindowsServer ServerOS = iota + 1
	LinuxServer
)

func (os ServerOS) String() string {
	switch os {
	case WindowsServer:
		return targets.Windows.String()
	case LinuxServer:
		return targets.Linux.String()
	}
	return ""
}

func platformNames[T fmt.Stringer](systems []T) []string {
	names := make([]string, len(systems))
	for i, os := range systems {
		names[i] = os.String()
	}
	return names
}

func (m Meta) ClientNames() []string {
	if m.Clients == nil {
		return targets.Systems()
	}
	return platformNames(m.Clients)
}
func (m Meta) ServerNames() []string { return platformNames(m.Servers) }

func List(registry map[string]Command) ([]Command, error) {
	list := make([]Command, 0, len(registry))
	names := make(map[string]string, len(registry))
	defaultID := ""
	for id, entry := range registry {
		entry.ID = id
		if entry.Prepare == nil || entry.Label == "" || entry.Description == "" || entry.Project > NoProject {
			return nil, fmt.Errorf("commands/%s/command.go: проверьте Run, Label, Description и Project", id)
		}
		if entry.Clients != nil && len(entry.Clients) == 0 {
			return nil, fmt.Errorf("команда %q не поддерживает ни одну ОС клиента", id)
		}
		if err := validatePlatforms(id, "Clients", entry.ClientNames()); err != nil {
			return nil, err
		}
		if err := validatePlatforms(id, "Servers", entry.ServerNames()); err != nil {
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

func validatePlatforms(file, field string, values []string) error {
	for i, value := range values {
		if value == "" || slices.Contains(values[:i], value) {
			return fmt.Errorf("%s содержит недопустимое или повторное значение %q в %s", file, value, field)
		}
	}
	return nil
}

func (e Command) SupportsClient(os string) bool {
	return slices.Contains(e.ClientNames(), os)
}

func (e Command) SupportsServer(os string) bool {
	return len(e.Servers) == 0 || slices.Contains(e.ServerNames(), os)
}

func IsHelp(value string) bool {
	return (syntax{}).matches(helpFlag, value)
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
		if entry.Clients != nil && len(entry.Clients) < len(targets.Systems()) {
			fmt.Fprintf(out, " [клиент %s]", strings.Join(entry.ClientNames(), ", "))
		}
		if len(entry.Servers) > 0 {
			fmt.Fprintf(out, " [сервер %s]", strings.Join(entry.ServerNames(), ", "))
		}
		fmt.Fprintln(out)
	}
}
