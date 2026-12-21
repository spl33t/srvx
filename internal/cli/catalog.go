package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"

	"github.com/spl33t/srvx/srvx-go/commands"
	"github.com/spl33t/srvx/srvx-go/internal/targets"
)

type Entry struct {
	ID              string   `json:"id"`
	Label           string   `json:"label"`
	Description     string   `json:"description"`
	Aliases         []string `json:"aliases"`
	Order           int      `json:"order"`
	Menu            bool     `json:"menu"`
	Default         bool     `json:"default"`
	NeedsConfig     bool     `json:"needsConfig"`
	OptionalConfig  bool     `json:"optionalConfig"`
	NeedsSSHUser    bool     `json:"needsSSHUser"`
	Platforms       []string `json:"platforms"`
	ServerPlatforms []string `json:"serverPlatforms"`
}

func List(ids []string) ([]Entry, error) {
	list := make([]Entry, 0, len(ids))
	names := make(map[string]string, len(ids))
	defaultID := ""
	for _, id := range ids {
		entry, err := readContract(id)
		if err != nil {
			return nil, err
		}
		if entry.Default {
			if defaultID != "" {
				return nil, fmt.Errorf("команды %q и %q обе указаны как команды по умолчанию", defaultID, id)
			}
			defaultID = id
		}
		for _, name := range append([]string{entry.ID}, entry.Aliases...) {
			key := strings.ToLower(name)
			if first, ok := names[key]; ok {
				return nil, fmt.Errorf("команды %q и %q используют имя %q", first, id, name)
			}
			names[key] = id
		}
		list = append(list, entry)
	}
	slices.SortFunc(list, func(a, b Entry) int {
		if a.Order != b.Order {
			return a.Order - b.Order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return list, nil
}

func readContract(id string) (Entry, error) {
	file := id + "/command.json"
	data, err := commands.Contracts.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return Entry{
			ID: id, Label: id, Order: 100, Menu: true,
			Platforms: targets.Systems(),
		}, nil
	}
	if err != nil {
		return Entry{}, err
	}
	var entry Entry
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if !json.Valid(data) {
		return Entry{}, fmt.Errorf("%s содержит некорректный JSON", file)
	}
	if err := decoder.Decode(&entry); err != nil {
		return Entry{}, fmt.Errorf("%s: %w", file, err)
	}
	if entry.ID != id || entry.Label == "" || entry.Description == "" {
		return Entry{}, fmt.Errorf("%s должен содержать id каталога, label и description", file)
	}
	if len(entry.Platforms) == 0 {
		return Entry{}, fmt.Errorf("%s должен содержать непустой массив platforms", file)
	}
	if err := validatePlatforms(file, "platforms", entry.Platforms, targets.Systems()); err != nil {
		return Entry{}, err
	}
	if err := validatePlatforms(file, "serverPlatforms", entry.ServerPlatforms, []string{"windows", "linux"}); err != nil {
		return Entry{}, err
	}
	return entry, nil
}

func validatePlatforms(file, field string, values, supported []string) error {
	for i, value := range values {
		if !slices.Contains(supported, value) || slices.Contains(values[:i], value) {
			return fmt.Errorf("%s содержит недопустимое или повторное значение %q в %s", file, value, field)
		}
	}
	return nil
}

func (e Entry) SupportsClient(os string) bool {
	return slices.Contains(e.Platforms, os)
}

func (e Entry) SupportsServer(os string) bool {
	return len(e.ServerPlatforms) == 0 || slices.Contains(e.ServerPlatforms, os)
}

func IsHelp(value string) bool {
	return strings.EqualFold(value, "--help") || strings.EqualFold(value, "-h") || value == "/?"
}

func WriteHelp(out io.Writer, list []Entry) {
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
		if len(entry.Platforms) < len(targets.Systems()) {
			fmt.Fprintf(out, " [клиент %s]", strings.Join(entry.Platforms, ", "))
		}
		if len(entry.ServerPlatforms) > 0 {
			fmt.Fprintf(out, " [сервер %s]", strings.Join(entry.ServerPlatforms, ", "))
		}
		fmt.Fprintln(out)
	}
}
