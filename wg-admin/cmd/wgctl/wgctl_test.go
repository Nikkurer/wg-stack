package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wg-admin/internal/service"
)

const fixture = `[Interface]
PrivateKey = __WGCTL_PRIVATE_KEY__
Address = __WGCTL_ADDRESS__
DNS = 10.245.80.1
HeaderProtectionKey = synthetic
[Peer]
PublicKey = __WGCTL_SERVER_PUBLIC_KEY__
Endpoint = example.test:443
AllowedIPs = 0.0.0.0/0
`

type roundTrip func(*http.Request) (*http.Response, error)

func (send roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return send(req) }

func TestIssueAndRecover(t *testing.T) {
	for _, archive := range []bool{false, true} {
		t.Run(fmt.Sprint("archive=", archive), func(t *testing.T) {
			root := t.TempDir()
			template := filepath.Join(root, "template")
			if err := os.WriteFile(template, []byte(fixture), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "qrencode"), []byte("#!/bin/sh\n[ \"$*\" = '-8 -m2 -t PNG -o -' ] || exit 1\ncat\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "mcat"), []byte("#!/bin/sh\n[ \"$*\" = '-i -P -e png' ] || exit 1\ncat\n"), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", root+":"+os.Getenv("PATH"))
			private, _ := newPrivate()
			server, _ := publicKey(private)
			var peers []service.PeerDTO
			adds := 0
			api := client{&http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
				response := httptest.NewRecorder()
				var data any
				switch req.URL.Path {
				case "/interface/status":
					data = map[string]string{"state": "UP", "public_key": server}
				case "/peer/list":
					data = map[string]any{"peers": peers}
				case "/peer/add":
					var body map[string]string
					if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
						t.Fatal(err)
					}
					if len(body) != 2 || req.Method != "POST" {
						t.Fatal("unexpected registration payload")
					}
					peers = append(peers, service.PeerDTO{PublicKey: body["public_key"], Description: body["description"], AllowedIPs: []string{"10.245.80.2/32", "fd66::2/128"}})
					adds++
					return nil, errors.New("simulated lost response")
				default:
					t.Fatalf("unexpected path: %s", req.URL.Path)
				}
				json.NewEncoder(response).Encode(map[string]any{"status": "ok", "data": data})
				return response.Result(), nil
			})}}
			var out bytes.Buffer
			a := app{api: api, state: filepath.Join(root, "state"), out: &out, template: template}
			args := []string{"add", "alice"}
			if archive {
				args = append(args, "--archive")
			}
			if err := a.clientCommand(args); err == nil {
				t.Fatal("loss of response not reported")
			}
			pending := filepath.Join(a.state, "alice.pending")
			info, err := os.Stat(pending)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatal("missing private recovery ticket")
			}
			if err := a.clientCommand(args); err != nil {
				t.Fatal(err)
			}
			if adds != 1 || !strings.Contains(out.String(), "10.245.80.2/32, fd66::2/128") || strings.Contains(out.String(), "__WGCTL_") {
				t.Fatal("bad resumed issuance")
			}
			if _, err := os.Stat(pending); !os.IsNotExist(err) {
				t.Fatal("ticket not removed")
			}
			path := filepath.Join(a.state, "alice.conf")
			if archive {
				raw, err := secretRead(path)
				if err != nil || !strings.Contains(out.String(), "Архив: "+path) {
					t.Fatal("archive not reported")
				}
				line := strings.Split(string(raw), "\n")[1]
				pub, err := publicKey(strings.TrimPrefix(line, "PrivateKey = "))
				if err != nil || pub != peers[0].PublicKey {
					t.Fatal("wrong key pair")
				}
				out.Reset()
				if err := a.clientCommand([]string{"qr", "alice"}); err != nil || out.String() != string(raw) {
					t.Fatal("qr payload not equal to archive")
				}
				png, err := secretRead(filepath.Join(a.state, "alice.png"))
				if err != nil || !bytes.Equal(png, raw) {
					t.Fatal("отсутствует парный QR в архиве")
				}
				copyPath := filepath.Join(root, "copy.conf")
				if err := a.clientCommand([]string{"export", "alice", "--out", copyPath}); err != nil {
					t.Fatal(err)
				}
				png, err = secretRead(filepath.Join(root, "copy.png"))
				if err != nil || !bytes.Equal(png, raw) {
					t.Fatal("отсутствует QR при экспорте")
				}
			} else if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("default retained a profile")
			}
			if err := a.clientCommand(args); err == nil || adds != 1 {
				t.Fatal("duplicate client accepted")
			}
		})
	}
}

func TestProtectedViewers(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", root+":"+os.Getenv("PATH"))
	t.Setenv("TMPDIR", root)
	for name, script := range map[string]string{"less": "[ \"$1\" = --mouse ] && cat", "mcat": "[ \"$1\" = -I ] && cat \"$2\""} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	a := app{out: &out, interactive: true}
	if err := a.showText("conf"); err != nil {
		t.Fatal(err)
	}
	if err := a.showPNG([]byte("png")); err != nil {
		t.Fatal(err)
	}
	if out.String() != "confpng" {
		t.Fatal("неверный вывод просмотрщика")
	}
	if matches, _ := filepath.Glob(filepath.Join(root, "wgctl-qr-*")); len(matches) > 0 {
		t.Fatal("остался временный PNG")
	}
	conf := filepath.Join(root, "sample.conf")
	if err := savePair(conf, "config", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := savePair(conf, "config", []byte("two")); err == nil {
		t.Fatal("существующий PNG перезаписан")
	}
}

func TestUnsafePathsAndTemplates(t *testing.T) {
	for _, text := range []string{strings.Replace(fixture, privateToken, "real-key", 1), fixture + "\n[Interface]\nPrivateKey = unexpected\n", strings.Replace(fixture, addressToken, serverToken, 1)} {
		if validateTemplate(text) == nil {
			t.Fatal("invalid template accepted")
		}
	}
	a := app{out: io.Discard}
	if err := a.clientCommand([]string{"add", "../unsafe"}); err == nil {
		t.Fatal("path traversal")
	}
	if err := a.clientCommand([]string{"add", "ok", "--archive", "--no-archive"}); err == nil {
		t.Fatal("conflicting flags")
	}
	path := filepath.Join(t.TempDir(), "dest")
	if err := saveOutput(path, "one"); err != nil {
		t.Fatal(err)
	}
	if err := saveOutput(path, "two"); err == nil {
		t.Fatal("overwrote file")
	}
	if err := os.Symlink(path, path+".link"); err != nil {
		t.Fatal(err)
	}
	if _, err := secretRead(path + ".link"); err == nil {
		t.Fatal("followed symlink")
	}
}

func TestClientAddresses(t *testing.T) {
	for _, ips := range [][]string{nil, {"10.0.0.0/24"}, {"::/0"}, {"fd66::1/128", "fd66::2/128"}, {"10.0.0.1/32", "10.0.0.2/32"}} {
		if _, err := clientAddresses(ips); err == nil {
			t.Fatal(ips)
		}
	}
	for _, ip := range []string{"10.0.0.1/32", "fd66::1/128"} {
		if got, err := clientAddresses([]string{ip}); err != nil || got != ip {
			t.Fatal(got, err)
		}
	}
}
