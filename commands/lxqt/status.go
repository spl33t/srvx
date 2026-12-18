package lxqt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sshcmd "github.com/spl33t/srvx/srvx-go/commands/ssh"
	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
)

const statusCommand = "systemctl show --property=Id --property=LoadState --property=ActiveState lxqt-vnc.service lxqt-novnc.service"

type unitStatus struct {
	load, active string
}

type serviceStatus struct {
	vnc, novnc unitStatus
}

func (s serviceStatus) ready() bool {
	return s.vnc.active == "active" && s.novnc.active == "active" &&
		s.vnc.load != "not-found" && s.novnc.load != "not-found"
}

func checkServices(ctx context.Context, cfg project.Config) (serviceStatus, error) {
	var output bytes.Buffer
	if err := sshcmd.Probe(ctx, cfg, statusCommand, &output); err != nil {
		return serviceStatus{}, err
	}
	return parseServiceStatus(output.String())
}

func parseServiceStatus(output string) (serviceStatus, error) {
	units := make(map[string]unitStatus)
	properties := make(map[string]string)
	for _, line := range append(strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n"), "") {
		line = strings.TrimSpace(line)
		if line == "" {
			if id := properties["Id"]; id != "" {
				units[id] = unitStatus{load: properties["LoadState"], active: properties["ActiveState"]}
			}
			clear(properties)
		} else if key, value, ok := strings.Cut(line, "="); ok {
			properties[key] = value
		}
	}
	status := serviceStatus{vnc: units["lxqt-vnc.service"], novnc: units["lxqt-novnc.service"]}
	if status.vnc.load == "" || status.vnc.active == "" || status.novnc.load == "" || status.novnc.active == "" {
		return serviceStatus{}, errors.New("systemctl не вернул состояние обеих служб LXQt/noVNC")
	}
	return status, nil
}

func checkPort(ctx context.Context, cfg project.Config) error {
	conn, err := platform.DialTCP(ctx, cfg.Server, 6080, 4*time.Second)
	if err == nil {
		_ = conn.Close()
	}
	return err
}

func desktopReady(ctx context.Context, a *cli.IO, cfg project.Config, actions desktopActions) (bool, error) {
	fmt.Fprintln(a.Out, "Проверка сервисов lxqt-vnc / lxqt-novnc по SSH...")
	status, err := actions.services(ctx, cfg)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err == nil {
		if status.ready() {
			fmt.Fprintln(a.Out, "[OK] Сервисы lxqt-vnc / lxqt-novnc активны.")
			return true, nil
		}
		switch {
		case status.vnc.load == "not-found" && status.novnc.load == "not-found":
			fmt.Fprintln(a.Out, "[!] LXQt / noVNC не установлен (службы не найдены).")
		case status.vnc.load == "not-found" || status.novnc.load == "not-found":
			fmt.Fprintln(a.Out, "[!] Установка LXQt / noVNC неполная: одна из служб не найдена.")
		default:
			fmt.Fprintln(a.Out, "[!] Службы LXQt / noVNC установлены, но рабочий стол не запущен.")
		}
		fmt.Fprintf(a.Out, "  lxqt-vnc.service: %s / %s\n  lxqt-novnc.service: %s / %s\n",
			status.vnc.load, status.vnc.active, status.novnc.load, status.novnc.active)
		fmt.Fprintln(a.Out, "Диагностика на сервере: systemctl status lxqt-vnc.service lxqt-novnc.service --no-pager")
		return false, nil
	}
	if errors.Is(err, sshcmd.ErrNoCredentials) {
		fmt.Fprintf(a.Out, "[*] Проверка по SSH пропущена: %v\n", err)
	} else {
		fmt.Fprintf(a.Err, "[!] Не удалось проверить службы по SSH: %v\n", err)
	}
	fmt.Fprintln(a.Out, "[*] Запасная проверка по порту 6080...")
	err = actions.port(ctx, cfg)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if err == nil {
		fmt.Fprintln(a.Out, "[OK] Порт 6080 доступен. Открываем noVNC; состояние служб по SSH не подтверждено.")
		return true, nil
	}
	fmt.Fprintf(a.Err, "[!] Порт 6080 недоступен: %v\n", err)
	fmt.Fprintln(a.Out, "[!] Не удалось подтвердить готовность LXQt / noVNC. Это не означает, что он не установлен.")
	return false, nil
}
