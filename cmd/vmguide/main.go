package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"victoria-guide/internal/world"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("use gateway, controller, or exporter")
	}
	switch os.Args[1] {
	case "gateway":
		log.Fatal(newGateway().serve())
	case "controller":
		log.Fatal(newController().serve())
	case "exporter":
		serveExporter()
	default:
		log.Fatal("unknown mode")
	}
}
func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
func jsonReply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func decodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 16<<10)
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}
func serveExporter() {
	startUnix, err := strconv.ParseInt(os.Getenv("LAB_START_UNIX"), 10, 64)
	if err != nil {
		log.Fatal(err)
	}
	w := world.New(os.Getenv("LAB_KEY"), os.Getenv("LAB_LESSON"), time.Unix(startUnix, 0))
	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", func(out http.ResponseWriter, r *http.Request) {
		out.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = fmt.Fprint(out, w.Prometheus(time.Now()))
	})
	mux.HandleFunc("/health", func(out http.ResponseWriter, r *http.Request) { _, _ = out.Write([]byte("ok")) })
	log.Fatal(http.ListenAndServe(":9100", mux))
}
