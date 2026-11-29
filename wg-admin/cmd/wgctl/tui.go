package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

func (a *app) tui() error {
	for _, file := range []*os.File{os.Stdin, os.Stdout} {
		stat, err := file.Stat()
		if err != nil || stat.Mode()&os.ModeCharDevice == 0 {
			return errors.New("tui требует интерактивный терминал")
		}
	}
	in := bufio.NewReader(os.Stdin)
	ask := func(label string) (string, error) {
		fmt.Fprint(a.out, label)
		line, err := in.ReadString('\n')
		return strings.TrimSpace(line), err
	}
	filter := ""
	for {
		fmt.Fprint(a.out, "\nwgctl · Клиенты VPN\n\n")
		if err := a.list(filter); err != nil {
			fmt.Fprintln(a.out, safe(err.Error()))
		}
		fmt.Fprintln(a.out, "\n1 Поиск  2 Добавить  3 Карточка  4 Изменить описание  5 Удалить\n6 Статус  7 Адреса  8 Расхождения  9 Выдать из архива  Enter Обновить  q Выход")
		choice, err := ask("> ")
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch choice {
		case "q", "й":
			return nil
		case "":
			continue
		case "1":
			filter, err = ask("Имя, ключ или адрес (пусто — все): ")
			if err != nil {
				return err
			}
			continue
		case "6", "7", "8":
			err = a.command([]string{map[string]string{"6": "status", "7": "ip", "8": "drift"}[choice]})
		case "2", "3", "4", "5", "9":
			id, readErr := ask("Имя клиента (для существующего пира можно указать ключ): ")
			if readErr != nil {
				return readErr
			}
			if id == "" {
				continue
			}
			switch choice {
			case "2":
				answer, readErr := ask("Сохранить копию в архиве? [д/Н]: ")
				if readErr != nil {
					return readErr
				}
				args := []string{"add", id}
				if yes(answer) {
					args = append(args, "--archive")
				}
				path, readErr := ask("Сохранить выданный .conf в файл (Enter — показать на экране): ")
				if readErr != nil {
					return readErr
				}
				if path != "" {
					args = append(args, "--out", path)
				}
				err = a.profileScreen(args)
				if err == nil {
					continue
				}
			case "3":
				peers, getErr := a.api.peers()
				if getErr != nil {
					err = getErr
					break
				}
				peer, getErr := findPeer(peers, id)
				if getErr != nil {
					err = getErr
				} else if peer == nil {
					err = errors.New("пир не найден")
				} else {
					err = a.data(peer)
				}
			case "4":
				description, readErr := ask("Новое описание: ")
				if readErr != nil {
					return readErr
				}
				err = a.clientCommand([]string{"update", id, "--description", description})
			case "5":
				answer, readErr := ask("Удалить пир с сервера? [д/Н]: ")
				if readErr != nil {
					return readErr
				}
				if !yes(answer) {
					continue
				}
				err = a.clientCommand([]string{"remove", id, "--yes"})
			case "9":
				format, readErr := ask("1 — .conf, 2 — QR: ")
				if readErr != nil {
					return readErr
				}
				switch format {
				case "1":
					err = a.profileScreen([]string{"export", id})
				case "2":
					err = a.profileScreen([]string{"qr", id})
				default:
					continue
				}
				if err == nil {
					continue
				}
			}
		default:
			continue
		}
		if err != nil {
			fmt.Fprintln(a.out, "Ошибка:", safe(err.Error()))
		}
		if _, err := ask("\nEnter — вернуться к списку: "); err != nil {
			return err
		}
	}
}

func (a app) profileScreen(args []string) error {
	a.interactive = true
	return a.clientCommand(args)
}

func yes(answer string) bool {
	switch strings.ToLower(answer) {
	case "д", "да", "y", "yes":
		return true
	}
	return false
}
