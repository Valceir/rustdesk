package main

import "time"

// windowsEvent é o formato que o painel espera receber.
type windowsEvent struct {
	ID      int    `json:"id"`
	Level   string `json:"level"`
	LogName string `json:"logName"`
	Source  string `json:"source"`
	Time    string `json:"time"`
	Message string `json:"message"`
	EventID int    `json:"eventId"`
}

// reportEventLog envia os eventos coletados para o endpoint /api/agent/eventlog.
func (a *agent) reportEventLog(token, id string, events []windowsEvent) {
	body := map[string]any{"id": id, "ok": true, "events": events}
	for i := 0; i < 5; i++ {
		err := a.call("POST", "/api/agent/eventlog", token, body, nil)
		if err == nil {
			return
		}
		logf("envio eventlog %s: %v", id, err)
		time.Sleep(time.Duration(i+1) * 10 * time.Second)
	}
}

// reportEventLogError envia um erro para o endpoint /api/agent/eventlog.
func (a *agent) reportEventLogError(token, id, errMsg string) {
	body := map[string]any{"id": id, "ok": false, "error": errMsg}
	for i := 0; i < 5; i++ {
		err := a.call("POST", "/api/agent/eventlog", token, body, nil)
		if err == nil {
			return
		}
		logf("envio erro eventlog %s: %v", id, err)
		time.Sleep(time.Duration(i+1) * 10 * time.Second)
	}
}
