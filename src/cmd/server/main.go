package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/datasource"
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/domain"
)

type app struct {
	mu   sync.Mutex
	game *domain.Game
}

type moveRequest struct {
	Row *int `json:"row"`
	Col *int `json:"col"`
}

func main() {
	// Обращение к env DATEBASE. Никаких env в коде.
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	// Если в течение пяти секунд не произошло подключение, то ожидание завершается.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	// Создание подключения
	pool, err := datasource.Connect(ctx, dsn)
	cancel()

	if err != nil {
		log.Fatal("PostgreSQL connection failed: ", err)
	}

	defer pool.Close()

	log.Println("Connected to PostgreSQL")

	application := &app{}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("POST /games", application.createGame)
	mux.HandleFunc("GET /games/current", application.getGame)
	mux.HandleFunc("POST /games/current/moves", application.makeMove)

	fmt.Println("Server started on http://127.0.0.1:8000")

	err = http.ListenAndServe("127.0.0.1:8000", mux)
	if err != nil {
		log.Fatal(err)
	}
}

func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	fmt.Fprintln(w, "OK")
}

func (a *app) createGame(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()

	a.game = domain.NewGame()
	snapshot := *a.game

	a.mu.Unlock()

	writeJSON(w, http.StatusCreated, snapshot)
}

func (a *app) getGame(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()

	if a.game == nil {
		a.mu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "game not found"})
		return
	}

	snapshot := *a.game
	a.mu.Unlock()

	writeJSON(w, http.StatusOK, snapshot)
}

func (a *app) makeMove(w http.ResponseWriter, r *http.Request) {
	var req moveRequest

	decoder := json.NewDecoder(
		http.MaxBytesReader(w, r.Body, 1024),
	)

	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "invalid JSON"},
		)
		return
	}

	if req.Row == nil || req.Col == nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "row and col are required"},
		)
		return
	}

	a.mu.Lock()

	if a.game == nil {
		a.mu.Unlock()

		writeJSON(
			w,
			http.StatusNotFound,
			map[string]string{"error": "game not found"},
		)
		return
	}

	err := a.game.Move(*req.Row, *req.Col)
	snapshot := *a.game

	a.mu.Unlock()

	if err != nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": err.Error()},
		)
		return
	}

	writeJSON(w, http.StatusOK, snapshot)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(w, "internal server error",
			http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if _, err := w.Write(data); err != nil {
		log.Printf("response write error: %v", err)
	}
}
