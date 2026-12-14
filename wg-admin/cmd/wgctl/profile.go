package main

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"wg-admin/internal/service"
	"wg-admin/internal/validation"
	"wg-admin/internal/wg"
)

const privateToken = "__WGCTL_PRIVATE_KEY__"
const addressToken = "__WGCTL_ADDRESS__"
const serverToken = "__WGCTL_SERVER_PUBLIC_KEY__"

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

type ticket struct {
	Private, Template, Server string
	Archive                   bool
}
type issued struct {
	Profile string `json:"profile"`
	QR      []byte `json:"qr_png_base64"`
	Archive string `json:"archive_path,omitempty"`
	Public  string `json:"public_key"`
}

func validateTemplate(text string) error {
	required := map[string]string{"[Interface]/PrivateKey": privateToken, "[Interface]/Address": addressToken, "[Peer]/PublicKey": serverToken}
	section := ""
	sections := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			if (line != "[Interface]" && line != "[Peer]") || sections[line] {
				return errors.New("неверные секции шаблона")
			}
			sections[line] = true
			section = line
			continue
		}
		field, value, ok := strings.Cut(line, "=")
		if !ok {
			return errors.New("неверная строка шаблона")
		}
		field = strings.TrimSpace(field)
		slot := section + "/" + field
		if token, exists := required[slot]; exists {
			if strings.TrimSpace(value) != token || strings.Count(text, token) != 1 {
				return errors.New("неверный маркер шаблона")
			}
			delete(required, slot)
		} else if strings.EqualFold(field, "PrivateKey") || strings.EqualFold(field, "PublicKey") || strings.EqualFold(field, "Address") {
			return errors.New("неожиданное поле ключа или адреса в шаблоне")
		}
	}
	if len(required) != 0 {
		return errors.New("в шаблоне отсутствуют обязательные маркеры")
	}
	return nil
}

func publicKey(private string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(private)
	if err != nil {
		return "", errors.New("повреждён ключ выдачи")
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func newPrivate() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	raw[0] &= 248
	raw[31] &= 127
	raw[31] |= 64
	return base64.StdEncoding.EncodeToString(raw), nil
}

func (t ticket) render(address string) string {
	return strings.NewReplacer(privateToken, t.Private, addressToken, address, serverToken, t.Server).Replace(t.Template)
}
func qr(text string) ([]byte, error) {
	cmd := exec.Command("qrencode", "-8", "-m2", "-t", "PNG", "-o", "-")
	cmd.Stdin = strings.NewReader(text)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("qrencode: %w", err)
	}
	return out, nil
}

func secureDir(path string) error {
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("нужен собственный закрытый каталог (0700): %s", path)
	}
	return nil
}

func secretRead(path string) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	st, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return nil, errors.New("небезопасный файл профиля")
	}
	return readLimited(file)
}

func publish(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".wgctl-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(file.Name(), path)
}

func (a *app) issue(name string, archive bool, deliver func(issued) error) error {
	if !validName.MatchString(name) {
		return errors.New("имя: 1–64 символа A–Z, a–z, 0–9, точка, дефис или подчёркивание; первый символ — буква или цифра")
	}
	if err := secureDir(a.state); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(a.state, ".issue.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("уже выполняется выдача профиля")
	}
	pending := filepath.Join(a.state, name+".pending")
	dest := filepath.Join(a.state, name+".conf")
	saved, err := secretRead(pending)
	fresh := os.IsNotExist(err)
	if err != nil && !fresh {
		return err
	}
	var t ticket
	if fresh {
		if _, err := os.Lstat(dest); err == nil {
			return errors.New("архив с этим именем уже существует")
		} else if !os.IsNotExist(err) {
			return err
		}
		template, err := os.ReadFile(a.template)
		if err != nil {
			return err
		}
		t.Template = string(template)
		if err := validateTemplate(t.Template); err != nil {
			return err
		}
		t.Private, err = newPrivate()
		if err != nil {
			return err
		}
		t.Archive = archive
	} else {
		if json.Unmarshal(saved, &t) != nil {
			return errors.New("повреждена запись незавершённой выдачи")
		}
		if t.Archive != archive {
			return errors.New("повторите команду с исходным режимом архива")
		}
		if err := validateTemplate(t.Template); err != nil {
			return err
		}
	}
	public, err := publicKey(t.Private)
	if err != nil {
		return err
	}
	var status wg.InterfaceStatus
	if err := a.api.call("/interface/status", nil, &status); err != nil {
		return err
	}
	if status.State != "UP" || validation.ValidatePublicKey(status.PublicKey) != nil {
		return errors.New("интерфейс не готов")
	}
	if !fresh && t.Server != status.PublicKey {
		return errors.New("ключ сервера изменился во время выдачи")
	}
	t.Server = status.PublicKey
	peers, err := a.api.peers()
	if err != nil {
		return err
	}
	var peer *service.PeerDTO
	for index := range peers {
		p := &peers[index]
		if p.Description == name && p.PublicKey != public {
			return errors.New("имя уже занято другим пиром")
		}
		if p.PublicKey == public {
			if p.Description != name {
				return errors.New("имя зарегистрированного ключа изменилось")
			}
			peer = p
		}
	}
	if fresh {
		if _, err := qr(t.render("10.0.0.1/32")); err != nil {
			return err
		}
		data, err := json.Marshal(t)
		if err != nil {
			return err
		}
		if err := publish(pending, data); err != nil {
			return err
		}
	}
	retry := func(err error) error {
		return fmt.Errorf("выдача не завершена: %w; повторите client add с тем же именем и флагами", err)
	}
	if peer == nil {
		if err := a.api.call("/peer/add", map[string]string{"public_key": public, "description": name}, nil); err != nil {
			return retry(err)
		}
		peers, err = a.api.peers()
		if err != nil {
			return retry(err)
		}
		peer, err = findPeer(peers, public)
		if err != nil || peer == nil || peer.PublicKey != public {
			return retry(errors.New("не удалось прочитать назначенный адрес"))
		}
	}
	addresses, err := clientAddresses(peer.AllowedIPs)
	if err != nil {
		return retry(err)
	}
	profile := t.render(addresses)
	code, err := qr(profile)
	if err != nil {
		return retry(err)
	}
	result := issued{Profile: profile, QR: code, Public: public}
	if archive {
		if err := savePair(dest, profile, code); err != nil {
			return retry(err)
		}
		result.Archive = dest
	}
	if err := deliver(result); err != nil {
		return retry(err)
	}
	return os.Remove(pending)
}

func clientAddresses(ips []string) (string, error) {
	if len(ips) < 1 || len(ips) > 2 {
		return "", errors.New("ожидался один адрес или пара IPv4 и IPv6")
	}
	var addresses []string
	var firstIs4 bool
	for i, raw := range ips {
		prefix, err := netip.ParsePrefix(raw)
		if err != nil || prefix.Bits() != prefix.Addr().BitLen() || prefix.Addr().Is4In6() {
			return "", errors.New("некорректный адрес клиента")
		}
		if i == 1 && firstIs4 == prefix.Addr().Is4() {
			return "", errors.New("ожидалась пара IPv4 и IPv6")
		}
		firstIs4 = prefix.Addr().Is4()
		addresses = append(addresses, prefix.String())
	}
	return strings.Join(addresses, ", "), nil
}
