package main

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Product struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Quantity  int     `json:"quantity"`
	Price     float64 `json:"price"`
	Version   int64   `json:"version"`
	UpdatedAt string  `json:"updated_at"`
	DeviceID  string  `json:"device_id"`
}

type SyncRequest struct {
	DeviceID string    `json:"device_id"`
	Products []Product `json:"products"`
}

type SyncResponse struct {
	Products []Product `json:"products"`
	Message  string    `json:"message"`
}

var (
	mu sync.RWMutex
	inventory = map[string]Product{
		"P001": {
			ID: "P001", Name: "Android Phone", Quantity: 100,
			Price: 250, Version: 1,
			UpdatedAt: time.Now().UTC().Format(time.RFC3339), DeviceID: "server",
		},
		"P002": {
			ID: "P002", Name: "Laptop", Quantity: 50,
			Price: 700, Version: 1,
			UpdatedAt: time.Now().UTC().Format(time.RFC3339), DeviceID: "server",
		},
	}
)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func enableCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
}

func inventoryHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	if r.Method == http.MethodGet {
		mu.RLock()
		products := make([]Product, 0, len(inventory))
		for _, p := range inventory {
			products = append(products, p)
		}
		mu.RUnlock()
		writeJSON(w, http.StatusOK, products)
		return
	}

	if r.Method == http.MethodPost {
		var p Product
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if p.ID == "" || p.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id and name are required"})
			return
		}

		mu.Lock()
		if _, exists := inventory[p.ID]; exists {
			mu.Unlock()
			writeJSON(w, http.StatusConflict, map[string]string{"error": "product already exists"})
			return
		}
		p.Version = 1
		p.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		inventory[p.ID] = p
		mu.Unlock()

		writeJSON(w, http.StatusCreated, p)
		return
	}

	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

func productHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	id := strings.TrimPrefix(r.URL.Path, "/inventory/")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing product id"})
		return
	}

	if r.Method == http.MethodGet {
		mu.RLock()
		p, ok := inventory[id]
		mu.RUnlock()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "product not found"})
			return
		}
		writeJSON(w, http.StatusOK, p)
		return
	}

	if r.Method == http.MethodPut {
		var incoming Product
		if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}

		mu.Lock()
		current, ok := inventory[id]
		if !ok {
			mu.Unlock()
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "product not found"})
			return
		}

		// Last-Write-Wins:
		// If the incoming update has an older timestamp, keep the server version.
		if incoming.UpdatedAt == "" || incoming.UpdatedAt >= current.UpdatedAt {
			incoming.ID = id
			incoming.Version = current.Version + 1
			incoming.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			inventory[id] = incoming
			current = incoming
		}
		mu.Unlock()

		writeJSON(w, http.StatusOK, current)
		return
	}

	if r.Method == http.MethodDelete {
		mu.Lock()
		delete(inventory, id)
		mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"message": "product deleted"})
		return
	}

	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

func syncHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "use POST"})
		return
	}

	var req SyncRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}

	mu.Lock()
	for _, incoming := range req.Products {
		current, exists := inventory[incoming.ID]

		// If the product is new, accept it.
		if !exists {
			incoming.Version = 1
			incoming.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			incoming.DeviceID = req.DeviceID
			inventory[incoming.ID] = incoming
			continue
		}

		// Last-Write-Wins using the client timestamp.
		if incoming.UpdatedAt != "" && incoming.UpdatedAt > current.UpdatedAt {
			incoming.Version = current.Version + 1
			incoming.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			incoming.DeviceID = req.DeviceID
			inventory[incoming.ID] = incoming
		}
	}
	mu.Unlock()

	mu.RLock()
	all := make([]Product, 0, len(inventory))
	for _, p := range inventory {
		all = append(all, p)
	}
	mu.RUnlock()

	writeJSON(w, http.StatusOK, SyncResponse{
		Products: all,
		Message:  "Synchronization completed successfully",
	})
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	enableCORS(w)
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "online",
		"service": "GoSync Inventory Sync Server",
	})
}

func main() {
	http.HandleFunc("/health", healthHandler)
	http.HandleFunc("/inventory", inventoryHandler)
	http.HandleFunc("/inventory/", productHandler)
	http.HandleFunc("/sync", syncHandler)

	log.Println("GoSync server running at http://localhost:8080")
	log.Println("GET  /inventory")
	log.Println("POST /inventory")
	log.Println("PUT  /inventory/{id}")
	log.Println("DELETE /inventory/{id}")
	log.Println("POST /sync")

	log.Fatal(http.ListenAndServe(":8080", nil))
}
