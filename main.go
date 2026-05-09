package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"sync"
	"time"
)

type NotifyRequest struct {
	IdempotencyKey string `json:"idempotency_key"`
	Channel        string `json:"channel"`
	Recipient      string `json:"recipient"`
	Message        string `json:"message"`
}

type NotifyResponse struct {
	Status string `json:"status"`
}

type GatewayLog struct {
	Time           string `json:"time"`
	Method         string `json:"method"`
	Path           string `json:"path"`
	IdempotencyKey string `json:"idempotency_key"`
	Channel        string `json:"channel"`
	Recipient      string `json:"recipient"`
	ResponseStatus string `json:"response_status"`
	HTTPStatus     int    `json:"http_status"`
}

var (
	processed = make(map[string]bool)
	mu        sync.Mutex
)

func main() {
	port := os.Getenv("GATEWAY_PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/notify", handleNotify)

	addr := ":" + port
	log.Printf(`{"time":"%s","level":"info","msg":"mock-gateway starting","port":"%s"}`,
		time.Now().UTC().Format(time.RFC3339), port)

	if err := http.ListenAndServe(addr, nil); err != nil {
		log.Fatal(err)
	}
}

func handleNotify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req NotifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	// Simulate 20% transient failure
	if rand.Float32() < 0.20 {
		logRequest(r, req, "transient_failure", http.StatusServiceUnavailable)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		json.NewEncoder(w).Encode(map[string]string{"error": "service unavailable"})
		return
	}

	mu.Lock()
	alreadyProcessed := processed[req.IdempotencyKey]
	if !alreadyProcessed {
		processed[req.IdempotencyKey] = true
	}
	mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	var resp NotifyResponse
	if alreadyProcessed {
		resp.Status = "duplicate"
		logRequest(r, req, "duplicate", http.StatusOK)
	} else {
		resp.Status = "accepted"
		logRequest(r, req, "accepted", http.StatusOK)
	}

	json.NewEncoder(w).Encode(resp)
}

func logRequest(r *http.Request, req NotifyRequest, responseStatus string, httpStatus int) {
	entry := GatewayLog{
		Time:           time.Now().UTC().Format(time.RFC3339),
		Method:         r.Method,
		Path:           r.URL.Path,
		IdempotencyKey: req.IdempotencyKey,
		Channel:        req.Channel,
		Recipient:      req.Recipient,
		ResponseStatus: responseStatus,
		HTTPStatus:     httpStatus,
	}
	data, _ := json.Marshal(entry)
	fmt.Println(string(data))
}
