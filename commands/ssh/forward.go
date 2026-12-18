package sshcmd

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/spl33t/srvx/srvx-go/internal/project"
	"golang.org/x/crypto/ssh"
)

// AuthorizedKey derives only the public part of the configured identity.
// OpenSSH encrypted keys carry a public key, so no passphrase is needed here.
func AuthorizedKey(cfg project.Config) ([]byte, error) {
	data, err := cfg.SSHKey()
	if err != nil {
		return nil, fmt.Errorf("чтение SSH-ключа: %w", err)
	}
	signer, err := ssh.ParsePrivateKey(data)
	if err == nil {
		return ssh.MarshalAuthorizedKey(signer.PublicKey()), nil
	}
	var encrypted *ssh.PassphraseMissingError
	if errors.As(err, &encrypted) && encrypted.PublicKey != nil {
		return ssh.MarshalAuthorizedKey(encrypted.PublicKey), nil
	}
	if public, _, _, _, err := ssh.ParseAuthorizedKey(data); err == nil {
		return ssh.MarshalAuthorizedKey(public), nil
	}
	return nil, errors.New("не удалось извлечь публичный SSH-ключ; используйте ключ в формате OpenSSH")
}

type ForwardTarget struct {
	Address string
	TLS     *tls.Config
}

func (target ForwardTarget) dial(ctx context.Context) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if target.TLS != nil {
		return (&tls.Dialer{NetDialer: dialer, Config: target.TLS}).DialContext(ctx, "tcp", target.Address)
	}
	return dialer.DialContext(ctx, "tcp", target.Address)
}

// ReverseTunnel keeps a key-only reverse forward open until cancellation or a
// transport failure. All SSH connections continue to belong to this package.
func ReverseTunnel(ctx context.Context, cfg project.Config, remote string, local ForwardTarget, output io.Writer, ready func()) error {
	client, err := connect(ctx, cfg, project.Passwords{}, true, true)
	if err != nil {
		return fmt.Errorf("sish: вход по SSH-ключу не удался (пароли отключены): %w", err)
	}
	defer client.Close()
	stop := context.AfterFunc(ctx, func() { _ = client.Close() })
	defer stop()
	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()
	session.Stdout, session.Stderr = output, output
	if err := session.Shell(); err != nil {
		return err
	}
	listener, err := client.ssh.Listen("tcp", remote)
	if err != nil {
		return fmt.Errorf("sish отказал в туннеле %s; адрес может быть занят, выберите --port 8443..8499: %w", remote, err)
	}
	defer listener.Close()
	if ready != nil {
		ready()
	}
	var active sync.WaitGroup
	defer active.Wait()
	for {
		incoming, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				fmt.Fprintln(output, "[OK] Туннель закрыт.")
				return ctx.Err()
			}
			return fmt.Errorf("SSH-туннель прерван: %w", err)
		}
		active.Add(1)
		go func() {
			defer active.Done()
			defer incoming.Close()
			outgoing, err := local.dial(ctx)
			if err != nil {
				fmt.Fprintf(output, "[!] Локальное приложение %s недоступно: %v\n", local.Address, err)
				return
			}
			defer outgoing.Close()
			closePair := context.AfterFunc(ctx, func() { _ = incoming.Close(); _ = outgoing.Close() })
			defer closePair()
			finished := make(chan struct{})
			go func() { _, _ = io.Copy(incoming, outgoing); _ = incoming.Close(); close(finished) }()
			_, _ = io.Copy(outgoing, incoming)
			_ = outgoing.Close()
			<-finished
		}()
	}
}
