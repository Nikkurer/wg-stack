package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"

	"wg-admin/internal/service"
)

type client struct{ http *http.Client }

func unixClient(socket string) client {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}}
	return client{&http.Client{Transport: transport, Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c client) call(path string, payload, result any) error {
	method := http.MethodGet
	var body bytes.Buffer
	if payload != nil {
		method = http.MethodPost
		if err := json.NewEncoder(&body).Encode(payload); err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, "http://localhost"+path, &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var envelope struct {
		Status, Message string
		Data            json.RawMessage
	}
	if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
		return fmt.Errorf("%s: HTTP %d: некорректный ответ", path, resp.StatusCode)
	}
	if resp.StatusCode != 200 || envelope.Status != "ok" {
		return fmt.Errorf("%s: HTTP %d: %q", path, resp.StatusCode, envelope.Message)
	}
	if result != nil {
		return json.Unmarshal(envelope.Data, result)
	}
	return nil
}

func (c client) peers() ([]service.PeerDTO, error) {
	var list struct{ Peers []service.PeerDTO }
	err := c.call("/peer/list", nil, &list)
	return list.Peers, err
}

func findPeer(peers []service.PeerDTO, id string) (*service.PeerDTO, error) {
	for index := range peers {
		if peers[index].PublicKey == id {
			return &peers[index], nil
		}
	}
	var found *service.PeerDTO
	for index := range peers {
		if peers[index].Description == id {
			if found != nil {
				return nil, fmt.Errorf("имя неоднозначно; укажите публичный ключ")
			}
			found = &peers[index]
		}
	}
	return found, nil
}
