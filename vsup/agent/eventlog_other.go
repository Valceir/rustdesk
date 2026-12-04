//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"errors"
)

func runEventLog(_ context.Context, _ json.RawMessage) ([]windowsEvent, error) {
	return nil, errors.New("Event Log só está disponível no Windows")
}
