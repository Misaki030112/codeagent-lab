package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	calc "codeagent-lab/calc"
)

const version = "1.0.0"

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/healthz", handleHealthz)
	mux.HandleFunc("/api/meta", handleMeta)
	mux.HandleFunc("/api/summary", calc.HandleSummary)
	mux.HandleFunc("/api/window-summary", calc.HandleWindowSummary)
	mux.HandleFunc("/api/report", handleReport)

	addr := ":8080"
	fmt.Printf("Listening on %s\n", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func handleHealthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func handleMeta(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"version":    version,
		"build_time": time.Now().UTC().Format(time.RFC3339),
	})
}

func handleReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "only POST is allowed")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 10<<20)
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "missing_file", fmt.Sprintf("failed to read uploaded file: %v", err))
		return
	}
	defer file.Close()

	metric := r.FormValue("metric")
	if metric == "" {
		writeJSONError(w, http.StatusBadRequest, "missing_metric", "query parameter 'metric' is required")
		return
	}

	events, parseErrs := calc.ParseCSVEvents(file)
	if len(events) == 0 && len(parseErrs) > 0 {
		writeJSONError(w, http.StatusBadRequest, "csv_parse_error", fmt.Sprintf("CSV parsing failed: %v", parseErrs[0]))
		return
	}

	dimension := r.FormValue("dimension")
	cfg := buildWindowConfig(r)
	warnings := calc.WarningsFromErrors(parseErrs)

	report := calc.BuildReport(events, warnings, metric, dimension, cfg)
	writeJSON(w, report)
}

func buildWindowConfig(r *http.Request) calc.WindowConfig {
	cfg := calc.DefaultWindowConfig
	if ws := r.FormValue("window_size"); ws != "" {
		if ns, ok := calc.ParseDuration(ws); ok {
			cfg.WindowSize = time.Duration(ns)
		}
	}
	if r.FormValue("fill_empty_windows") == "true" {
		cfg.FillEmptyWindows = true
	}
	if r.FormValue("group_by") == "metric_dimension" {
		cfg.GroupBy = calc.GroupByMetricDimension
	}
	return cfg
}

func writeJSONError(w http.ResponseWriter, code int, errCode, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(calc.APIError{Code: errCode, Message: message})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(v)
}
