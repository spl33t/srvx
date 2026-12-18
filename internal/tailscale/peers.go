package tailscale

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/cli"
	"github.com/spl33t/srvx/srvx-go/internal/platform"
	"github.com/spl33t/srvx/srvx-go/internal/project"
	"golang.org/x/term"
)

type Peer struct {
	HostName, DNSName, OS string
	TailscaleIPs          []string
	Online                bool
}

func Program() (string, error) {
	switch runtime.GOOS {
	case "windows":
		return platform.FindProgram("tailscale.exe", filepath.Join(os.Getenv("ProgramFiles"), "Tailscale", "tailscale.exe"))
	case "darwin":
		return platform.FindProgram("tailscale", "/Applications/Tailscale.app/Contents/MacOS/Tailscale")
	default:
		return platform.FindProgram("tailscale")
	}
}

func peers(ctx context.Context) ([]Peer, error) {
	exe, err := Program()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	data, err := exec.CommandContext(ctx, exe, "status", "--json").Output()
	if err != nil {
		return nil, fmt.Errorf("статус Tailscale: %w", err)
	}
	var response struct {
		BackendState string
		Peer         map[string]Peer
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	if response.BackendState != "Running" {
		return nil, fmt.Errorf("Tailscale: %s. Войдите в tailnet", response.BackendState)
	}
	out := make([]Peer, 0, len(response.Peer))
	for _, item := range response.Peer {
		out = append(out, item)
	}
	slices.SortFunc(out, func(x, y Peer) int {
		if x.Online != y.Online {
			return bit(y.Online) - bit(x.Online)
		}
		if (x.OS == "linux") != (y.OS == "linux") {
			return bit(y.OS == "linux") - bit(x.OS == "linux")
		}
		return strings.Compare(strings.ToLower(x.HostName), strings.ToLower(y.HostName))
	})
	return out, nil
}

func (p Peer) IPv4() string {
	for _, ip := range p.TailscaleIPs {
		if addr, err := netip.ParseAddr(ip); err == nil && addr.Is4() {
			return ip
		}
	}
	return ""
}

func (p Peer) Address() string {
	if p.OS == "windows" && p.IPv4() != "" {
		return p.IPv4()
	}
	return cmp.Or(strings.TrimSuffix(p.DNSName, "."), cmp.Or(p.IPv4(), p.HostName))
}

func Check(ctx context.Context, server string) (Peer, error) {
	all, err := peers(ctx)
	if err != nil {
		return Peer{}, err
	}
	for _, p := range all {
		names := append([]string{p.HostName, p.DNSName, p.Address()}, p.TailscaleIPs...)
		for _, name := range names {
			if strings.EqualFold(strings.TrimSuffix(name, "."), strings.TrimSuffix(server, ".")) {
				if !p.Online {
					return Peer{}, fmt.Errorf("узел %s сейчас offline", server)
				}
				return p, nil
			}
		}
	}
	return Peer{}, fmt.Errorf("узел %s не найден в tailnet", server)
}

// CheckConfigured checks the configured server when Tailscale is enabled.
func CheckConfigured(ctx context.Context, cfg project.Config, feedback io.Writer) error {
	if !cfg.Tailscale {
		fmt.Fprintln(feedback, "[*] Проверка Tailscale отключена в конфиге. Используем указанный адрес сервера.")
		return nil
	}
	fmt.Fprintln(feedback, "[*] Проверяем доступность сервера через Tailscale...")
	if _, err := Check(ctx, cfg.Server); err != nil {
		return err
	}
	fmt.Fprintln(feedback, "[OK] Сервер доступен через Tailscale.")
	return nil
}

func Choose(ctx context.Context, a *cli.IO) (Peer, error) {
	if !term.IsTerminal(int(a.In.Fd())) {
		return Peer{}, nil
	}
	all, err := peers(ctx)
	if err != nil {
		return Peer{}, nil
	}
	all = slices.DeleteFunc(all, func(p Peer) bool {
		return (p.OS != "windows" && p.OS != "linux") || !project.ValidHost(p.Address())
	})
	if len(all) == 0 {
		return Peer{}, nil
	}
	shown := all
	defaultChoice := ""
	for i, p := range all {
		if !p.Online {
			continue
		}
		if defaultChoice != "" {
			defaultChoice = ""
			break
		}
		defaultChoice = strconv.Itoa(i + 1)
	}
	fallback := defaultChoice
	for range 20 {
		for i, p := range shown {
			state := "offline"
			if p.Online {
				state = "online"
			}
			fmt.Fprintf(a.Out, "  [%d] %-16s %-8s %-8s %s\n", i+1, p.HostName, p.OS, state, p.Address())
		}
		fmt.Fprintf(a.Out, "  [%d] Ввести адрес вручную\n", len(shown)+1)
		raw, err := a.Prompt("Номер или часть имени узла Tailscale", fallback)
		if err != nil {
			return Peer{}, err
		}
		if i, err := strconv.Atoi(raw); err == nil {
			if i == len(shown)+1 {
				return Peer{}, nil
			}
			if i > 0 && i <= len(shown) {
				return shown[i-1], nil
			}
			continue
		}
		if raw == "" {
			shown, fallback = all, defaultChoice
			continue
		}
		shown = nil
		for _, p := range all {
			if strings.Contains(strings.ToLower(p.HostName+" "+p.Address()+" "+p.DNSName), strings.ToLower(raw)) {
				shown = append(shown, p)
			}
		}
		fallback = ""
		if len(shown) == 1 {
			return shown[0], nil
		}
		if len(shown) == 0 {
			fmt.Fprintln(a.Out, "Узел не найден.")
			shown, fallback = all, defaultChoice
		}
	}
	return Peer{}, nil
}

func bit(value bool) int {
	if value {
		return 1
	}
	return 0
}
