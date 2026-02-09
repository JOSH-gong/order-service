package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aurora/order-service/internal/http/handler"
	"github.com/aurora/order-service/internal/service"
)

func main() {
	mux := http.NewServeMux()

	// health check
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// wiring: service -> handler
	var svc service.OrderService = service.NewMemoryOrderService()
	serviceType := "memory"
	if dsn := strings.TrimSpace(os.Getenv("DB_DSN")); dsn != "" {
		redisAddr := strings.TrimSpace(os.Getenv("REDIS_ADDR"))
		if redisAddr == "" {
			redisAddr = "127.0.0.1:6379"
		}

		cacheTTL := 60 * time.Second
		if rawTTL := strings.TrimSpace(os.Getenv("CACHE_TTL_SECONDS")); rawTTL != "" {
			ttlSeconds, err := strconv.Atoi(rawTTL)
			if err != nil || ttlSeconds <= 0 {
				log.Printf("invalid CACHE_TTL_SECONDS=%q, using default 60", rawTTL)
			} else {
				cacheTTL = time.Duration(ttlSeconds) * time.Second
			}
		}

		mysqlSvc, err := service.NewMySQLOrderService(dsn, redisAddr, cacheTTL)
		if err != nil {
			log.Fatalf("failed to initialize mysql service: %v", err)
		}
		svc = mysqlSvc
		serviceType = "mysql"
		log.Printf("cache redis_addr=%s cache_ttl=%s", redisAddr, cacheTTL)
	}
	log.Printf("order service=%s", serviceType)

	h := handler.NewOrderHandler(svc)

	// routes
	mux.HandleFunc("/orders", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			h.Create(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})

	mux.HandleFunc("/orders/", func(w http.ResponseWriter, r *http.Request) {
		// /orders/{id} or /orders/{id}/cancel
		if strings.HasSuffix(r.URL.Path, "/cancel") {
			if r.Method == http.MethodPost {
				h.Cancel(w, r)
				return
			}
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		if r.Method == http.MethodGet {
			h.Get(w, r)
			return
		}
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	})

	addr := ":8080"
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
