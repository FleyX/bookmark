package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// The scratch image has no shell or curl. Probe a database-backed API.
func healthcheck(ctx context.Context, origin string) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/bookmark/api/common/config/global", nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var result struct {
		Code int `json:"code"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&result) != nil || result.Code != 1 {
		return errors.New("站点未就绪")
	}
	return nil
}
