//go:build windows

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// eventLogFilter espelha o EventLogFilter do painel (lib/catalog.ts).
type eventLogFilter struct {
	LogName   []string `json:"logName"`
	Level     []string `json:"level"`
	Source    string   `json:"source"`
	EventID   *int     `json:"eventId"`
	Search    string   `json:"search"`
	Hours     int      `json:"hours"`
	MaxEvents int      `json:"maxEvents"`
}

// levelMap converte os nomes amigáveis do painel para os valores numéricos do Get-WinEvent.
var levelMap = map[string]string{
	"critical": "1",
	"error":    "2",
	"warning":  "3",
	"info":     "4",
}

// runEventLog coleta eventos do Windows Event Log usando PowerShell Get-WinEvent.
func runEventLog(ctx context.Context, args json.RawMessage) ([]windowsEvent, error) {
	var f eventLogFilter
	if len(args) > 0 {
		if err := json.Unmarshal(args, &f); err != nil {
			return nil, fmt.Errorf("filtro inválido: %w", err)
		}
	}

	if f.Hours <= 0 {
		f.Hours = 24
	}
	if f.MaxEvents <= 0 {
		f.MaxEvents = 200
	}
	if f.MaxEvents > 500 {
		f.MaxEvents = 500
	}

	logNames := f.LogName
	if len(logNames) == 0 {
		logNames = []string{"System", "Application"}
	}

	// Monta o script PowerShell
	var ps strings.Builder
	ps.WriteString("$ErrorActionPreference='SilentlyContinue'\n")
	ps.WriteString("$out = @()\n")
	ps.WriteString(fmt.Sprintf("$start = (Get-Date).AddHours(-%d)\n", f.Hours))
	ps.WriteString(fmt.Sprintf("$max = %d\n", f.MaxEvents))

	for _, logName := range logNames {
		if !isValidLogName(logName) {
			continue
		}
		ps.WriteString(fmt.Sprintf("$ht = @{LogName='%s'; StartTime=$start}\n", logName))

		// Filtro por nível
		if len(f.Level) > 0 {
			var levels []string
			for _, l := range f.Level {
				if n, ok := levelMap[l]; ok {
					levels = append(levels, n)
				}
			}
			if len(levels) > 0 {
				ps.WriteString(fmt.Sprintf("$ht['Level'] = @(%s)\n", strings.Join(levels, ",")))
			}
		}

		// Filtro por Event ID
		if f.EventID != nil && *f.EventID > 0 {
			ps.WriteString(fmt.Sprintf("$ht['Id'] = %d\n", *f.EventID))
		}

		// Filtro por provedor (source) — pode ser lista separada por vírgula
		if f.Source != "" {
			sources := strings.Split(f.Source, ",")
			var quoted []string
			for _, s := range sources {
				s = strings.TrimSpace(s)
				if s != "" {
					quoted = append(quoted, fmt.Sprintf("'%s'", escapePSString(s)))
				}
			}
			if len(quoted) > 0 {
				ps.WriteString(fmt.Sprintf("$ht['ProviderName'] = @(%s)\n", strings.Join(quoted, ",")))
			}
		}

		ps.WriteString("$evts = Get-WinEvent -FilterHashtable $ht -MaxEvents $max 2>$null\n")

		// Filtro por keyword (busca no Message)
		if f.Search != "" {
			ps.WriteString(fmt.Sprintf("$evts = $evts | Where-Object { $_.Message -like '*%s*' }\n", escapePSString(f.Search)))
		}

		ps.WriteString("$out += $evts\n")
	}

	// Ordena por tempo (mais recentes primeiro) e limita ao máximo total
	ps.WriteString("$out = $out | Sort-Object TimeCreated -Descending | Select-Object -First $max\n")

	// Converte para JSON — formato que o agente parseia
	ps.WriteString("$result = $out | ForEach-Object {\n")
	ps.WriteString("  @{\n")
	ps.WriteString("    id = $_.RecordId\n")
	ps.WriteString("    level = switch($_.Level){1{'critical'}2{'error'}3{'warning'}4{'info'}default{'info'}}\n")
	ps.WriteString("    logName = $_.LogName\n")
	ps.WriteString("    source = $_.ProviderName\n")
	ps.WriteString("    time = $_.TimeCreated.ToString('o')\n")
	ps.WriteString("    message = if($_.Message.Length -gt 500){$_.Message.Substring(0,500)+'…'}else{$_.Message}\n")
	ps.WriteString("    eventId = $_.Id\n")
	ps.WriteString("  }\n")
	ps.WriteString("}\n")
	ps.WriteString("$result | ConvertTo-Json -Depth 3 -Compress\n")

	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", ps.String())
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		text := decodeConsole(out)
		if text == "" {
			return nil, fmt.Errorf("PowerShell falhou: %v", err)
		}
		return nil, fmt.Errorf("PowerShell falhou: %s", strings.TrimSpace(text))
	}

	text := strings.TrimSpace(decodeConsole(out))
	if text == "" {
		return []windowsEvent{}, nil
	}

	// PowerShell retorna um objeto se for 1 evento, array se for vários
	var events []windowsEvent
	if strings.HasPrefix(text, "[") {
		if err := json.Unmarshal([]byte(text), &events); err != nil {
			return nil, fmt.Errorf("erro ao parsear eventos: %w", err)
		}
	} else if strings.HasPrefix(text, "{") {
		var single windowsEvent
		if err := json.Unmarshal([]byte(text), &single); err != nil {
			return nil, fmt.Errorf("erro ao parsear evento: %w", err)
		}
		events = []windowsEvent{single}
	}
	return events, nil
}

// isValidLogName evita injeção de comando via nome do log.
func isValidLogName(name string) bool {
	for _, c := range name {
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == ' ') {
			return false
		}
	}
	return name != ""
}

// escapePSString escapa aspas simples para uso dentro de strings PowerShell.
func escapePSString(s string) string {
	s = strings.ReplaceAll(s, "'", "''")
	// Remove caracteres perigosos para evitar injeção
	s = strings.Map(func(r rune) rune {
		if r == ';' || r == '`' || r == '$' || r == '(' || r == ')' || r == '{' || r == '}' || r == '|' || r == '&' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, s)
	return s
}
