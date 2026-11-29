package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func savePair(path, profile string, code []byte) error {
	image := strings.TrimSuffix(path, filepath.Ext(path)) + ".png"
	if image == path {
		return fmt.Errorf("путь к конфигурации совпадает с путём PNG: %s", path)
	}
	if old, err := secretRead(image); err == nil {
		if !bytes.Equal(old, code) {
			return fmt.Errorf("PNG уже существует: %s", image)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := saveOutput(path, profile); err != nil {
		return err
	}
	return saveOutput(image, string(code))
}

func (a *app) showText(text string) error {
	if text == "" {
		return nil
	}
	if !a.interactive {
		_, err := io.WriteString(a.out, text)
		return err
	}
	cmd := exec.Command("less", "--mouse", "-+F", "-+X", "-PПрокрутка: колесо или стрелки; q — дальше")
	cmd.Stdin = strings.NewReader(text)
	cmd.Stdout = a.out
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), "LESS=", "LESSSECURE=1", "LESSHISTFILE=-")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("просмотр профиля (less): %w", err)
	}
	return nil
}

func (a *app) showPNG(code []byte) error {
	var cmd *exec.Cmd
	if a.interactive {
		dir, err := os.MkdirTemp("", "wgctl-qr-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		path := filepath.Join(dir, "qr.png")
		if err := os.WriteFile(path, code, 0600); err != nil {
			return err
		}
		cmd = exec.Command("mcat", "-I", path)
		cmd.Stdin = os.Stdin
	} else {
		cmd = exec.Command("mcat", "-i", "-P", "-e", "png")
		cmd.Stdin = bytes.NewReader(code)
	}
	cmd.Stdout = a.out
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("показ PNG (нужен mcat на VPN-сервере): %w", err)
	}
	return nil
}
