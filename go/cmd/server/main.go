package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"

	calc "codeagent-lab/calc"
)

// resolveWebDir finds the built front-desk page. The default works both when
// the server is started from go/ (../web/static) and from the repo root
// (web/static); -web overrides it.
func resolveWebDir(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	for _, candidate := range []string{"../web/static", "web/static", "static"} {
		if info, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return "../web/static"
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	webDir := flag.String("web", "", "directory with the built front-desk page (default: ../web/static)")
	dataPath := flag.String("data", "wheel-class.json", "JSON file that stores today's sessions and waitlists; empty keeps state in memory only")
	flag.Parse()

	desk, err := calc.NewWheelClassDesk(calc.WheelClassOptions{DataPath: *dataPath})
	if err != nil {
		log.Fatalf("load wheel-class desk: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/window-summary", calc.HandleWindowSummary)
	calc.RegisterWheelClassRoutes(mux, desk)

	dir := resolveWebDir(*webDir)
	if info, err := os.Stat(filepath.Join(dir, "index.html")); err != nil || info.IsDir() {
		log.Printf("front-desk page not found in %s; run `npm run build` in web/ to build it", dir)
	} else {
		mux.Handle("/", http.FileServer(http.Dir(dir)))
	}

	fmt.Printf("Listening on %s\n", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}
