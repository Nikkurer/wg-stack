package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"

	"wg-admin/internal/ippool"
	"wg-admin/internal/service"
	"wg-admin/internal/wg"
)

const usage = `wgctl [--json] [--socket PATH] [--template PATH] [--archive-dir DIR] КОМАНДА
  tui | status | ip | drift
  client list [поиск]
  client add ИМЯ [--archive | --no-archive] [--out новый.conf]
  client export ИМЯ [--out новый.conf] | client qr ИМЯ
  client update ИМЯ_ИЛИ_КЛЮЧ --description ОПИСАНИЕ
  client remove ИМЯ_ИЛИ_КЛЮЧ --yes
По умолчанию add выдаёт конфигурацию и QR без архивирования. --out не перезаписывает файлы.
`

type app struct {
	api             client
	state, template string
	out             io.Writer
	json            bool
	interactive     bool
}

func readLimited(reader io.Reader) ([]byte, error) {
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if len(data) > limit {
		return nil, errors.New("файл слишком большой")
	}
	return data, err
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "wgctl:", err)
		os.Exit(1)
	}
}

func run(args []string, out, stderr io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	state := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(state) {
		state = filepath.Join(home, ".local", "state")
	}
	flags := flag.NewFlagSet("wgctl", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	socket := flags.String("socket", "/run/wg-admin/wg-admin.sock", "Unix-сокет")
	template := flags.String("template", "/etc/wgctl/client.conf.tpl", "шаблон клиента")
	archive := flags.String("archive-dir", filepath.Join(state, "wgctl"), "личный архив")
	asJSON := flags.Bool("json", false, "вывод JSON")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	abs, err := filepath.Abs(*archive)
	if err != nil {
		return err
	}
	a := app{api: unixClient(*socket), state: abs, template: *template, out: out, json: *asJSON}
	defer a.api.http.CloseIdleConnections()
	return a.command(flags.Args())
}

func safe(s string) string {
	return strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			return '�'
		}
		return c
	}, s)
}
func (a *app) data(value any) error {
	encoder := json.NewEncoder(a.out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func (a *app) command(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "help":
		_, err := fmt.Fprint(a.out, usage)
		return err
	case "tui":
		if len(args) != 1 || a.json {
			return errors.New("tui не принимает параметры")
		}
		return a.tui()
	case "client":
		return a.clientCommand(args[1:])
	}
	if len(args) != 1 {
		return errors.New(usage)
	}
	switch args[0] {
	case "status":
		var result wg.InterfaceStatus
		if err := a.api.call("/interface/status", nil, &result); err != nil {
			return err
		}
		if a.json {
			return a.data(result)
		}
		_, err := fmt.Fprintf(a.out, "%s: %s · пиров: %d\nПубличный ключ: %s\n", safe(result.Name), safe(result.State), len(result.Peers), safe(result.PublicKey))
		return err
	case "ip":
		var result ippool.AllocatedReport
		if err := a.api.call("/ip/allocated", nil, &result); err != nil {
			return err
		}
		if a.json {
			return a.data(result)
		}
		fmt.Fprintf(a.out, "Пул: %s · сервер: %s\n", safe(result.Pool), safe(strings.Join(result.Server, ", ")))
		for _, peer := range result.Peers {
			fmt.Fprintf(a.out, "%s  %s  %s\n", safe(peer.Description), safe(strings.Join(peer.AllowedIPs, ", ")), safe(peer.PublicKey))
		}
		return nil
	case "drift":
		var result service.DriftReport
		if err := a.api.call("/peer/drift", nil, &result); err != nil {
			return err
		}
		if !a.json && result.InSync {
			_, err := fmt.Fprintln(a.out, "Расхождений нет")
			return err
		}
		return a.data(result)
	default:
		return errors.New(usage)
	}
}

func (a *app) list(query string) error {
	peers, err := a.api.peers()
	if err != nil {
		return err
	}
	rows := []service.PeerDTO{}
	for _, peer := range peers {
		if strings.Contains(strings.ToLower(peer.Description+" "+peer.PublicKey+" "+strings.Join(peer.AllowedIPs, " ")), strings.ToLower(query)) {
			rows = append(rows, peer)
		}
	}
	if a.json {
		return a.data(rows)
	}
	table := tabwriter.NewWriter(a.out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(table, "ИМЯ\tАДРЕС\tHANDSHAKE\tRX / TX (байт)\tПУБЛИЧНЫЙ КЛЮЧ")
	for _, p := range rows {
		last := "—"
		if p.LatestHandshake != nil {
			last = time.Unix(*p.LatestHandshake, 0).Local().Format("02.01 15:04")
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%d / %d\t%s\n", safe(p.Description), safe(strings.Join(p.AllowedIPs, ",")), last, p.TransferRx, p.TransferTx, safe(p.PublicKey))
	}
	return table.Flush()
}

func (a *app) clientCommand(args []string) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	action := args[0]
	if action == "list" {
		switch len(args) {
		case 1:
			return a.list("")
		case 2:
			return a.list(args[1])
		}
		return errors.New(usage)
	}
	if len(args) < 2 {
		return errors.New(usage)
	}
	id := args[1]
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	switch action {
	case "add":
		archive := flags.Bool("archive", false, "")
		noArchive := flags.Bool("no-archive", false, "")
		out := flags.String("out", "", "")
		if err := flags.Parse(args[2:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || (*archive && *noArchive) {
			return errors.New(usage)
		}
		return a.issue(id, *archive, func(result issued) error {
			if *out != "" {
				if err := savePair(*out, result.Profile, result.QR); err != nil {
					return err
				}
			}
			if a.json {
				return a.data(result)
			}
			var text strings.Builder
			if result.Archive != "" {
				fmt.Fprintf(&text, "Архив: %s\n", safe(result.Archive))
			}
			if *out == "" {
				fmt.Fprintln(&text, result.Profile)
			}
			if err := a.showText(text.String()); err != nil {
				return err
			}
			return a.showPNG(result.QR)
		})
	case "export", "qr":
		if !validName.MatchString(id) {
			return errors.New("некорректное имя архива")
		}
		out := flags.String("out", "", "")
		if err := flags.Parse(args[2:]); err != nil {
			return err
		}
		if flags.NArg() != 0 || (action == "qr" && *out != "") {
			return errors.New(usage)
		}
		if err := secureDir(a.state); err != nil {
			return err
		}
		data, err := secretRead(filepath.Join(a.state, id+".conf"))
		if err != nil {
			return err
		}
		text := string(data)
		if action == "qr" || *out != "" {
			code, err := qr(text)
			if err != nil {
				return err
			}
			if *out != "" {
				return savePair(*out, text, code)
			}
			if a.json {
				return a.data(map[string][]byte{"qr_png_base64": code})
			}
			return a.showPNG(code)
		}
		if a.json {
			return a.data(map[string]string{action: text})
		}
		return a.showText(text)
	case "update", "remove":
		payload := map[string]string{}
		switch action {
		case "remove":
			yes := flags.Bool("yes", false, "")
			if err := flags.Parse(args[2:]); err != nil {
				return err
			}
			if !*yes {
				return errors.New("для удаления нужен --yes")
			}
		case "update":
			description := flags.String("description", "", "")
			if err := flags.Parse(args[2:]); err != nil {
				return err
			}
			if flags.NFlag() == 0 || safe(*description) != *description {
				return errors.New("укажите --description без управляющих символов")
			}
			payload["description"] = *description
		}
		if flags.NArg() != 0 {
			return errors.New(usage)
		}
		peers, err := a.api.peers()
		if err != nil {
			return err
		}
		peer, err := findPeer(peers, id)
		if err != nil {
			return err
		}
		if peer == nil {
			return errors.New("пир не найден")
		}
		payload["public_key"] = peer.PublicKey
		if err := a.api.call("/peer/"+action, payload, nil); err != nil {
			return err
		}
		if a.json {
			return a.data(map[string]string{"status": "ok"})
		}
		_, err = fmt.Fprintln(a.out, "Готово")
		return err
	default:
		return errors.New(usage)
	}
}

func saveOutput(path, profile string) error {
	err := publish(path, []byte(profile))
	if os.IsExist(err) {
		previous, readErr := secretRead(path)
		if readErr == nil && string(previous) == profile {
			return nil
		}
	}
	return err
}
