package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/google/uuid"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/datasource"
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/domain"
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/repository"
)

// app хранит зависимости HTTP-приложения.
//
// Обработчики запросов получают доступ к PostgreSQL через
// GameRepository. Само приложение не хранит игровые партии
// в оперативной памяти.
type app struct {
	games *repository.GameRepository
}

type moveRequest struct {
	Row *int `json:"row"`
	Col *int `json:"col"`
}

// gameResponse описывает JSON, возвращаемый клиенту.
//
// Доменная модель Game используется для хранения состояния
// и выполнения игровых правил. Эта структура определяет
// внешний формат HTTP-ответа независимо от доменной модели.
type gameResponse struct {
	ID         uuid.UUID         `json:"id"`
	Board      [3][3]domain.Cell `json:"board"`
	Turn       domain.Cell       `json:"turn"`
	Status     domain.GameStatus `json:"status"`
	WinnerCell domain.Cell       `json:"winner_cell"`
}

// toGameResponse преобразует доменную модель в HTTP-ответ.
//
// Массив Board копируется по значению. Изменение полученной
// структуры ответа не изменит исходную игровую модель.
func toGameResponse(game domain.Game) gameResponse {
	return gameResponse{
		ID:         game.ID,
		Board:      game.Board,
		Turn:       game.Turn,
		Status:     game.Status,
		WinnerCell: game.WinnerCell,
	}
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

	// Создаём репозиторий и передаём ему уже работающий пул
	// соединений PostgreSQL.
	//
	// Репозиторий не создаёт собственный пул. Он получает указатель
	// на тот же pgxpool.Pool, который ранее был создан в main().
	//
	// Такой способ передачи готового компонента называется
	// внедрением зависимостей (Dependency Injection).
	application := &app{
		games: repository.NewGameRepository(pool),
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", healthHandler)

	// Создаём новую игру.
	mux.HandleFunc("POST /games", application.createGame)

	// Получаем определённую игру по её UUID.
	mux.HandleFunc("GET /games/{id}", application.getGame)

	// Выполняем ход в игре с указанным UUID.
	mux.HandleFunc("POST /games/{id}/moves", application.makeMove)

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

// createGame создаёт новую игру в PostgreSQL.
//
// Репозиторий создаёт первоначальное состояние партии,
// сохраняет его в базе данных и возвращает настоящий UUID.
func (a *app) createGame(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Передаём контекст HTTP-запроса в репозиторий.
	//
	// Если клиент отменит запрос, контекст позволит
	// драйверу PostgreSQL прекратить ожидающую операцию.
	game, err := a.games.Create(r.Context())
	if err != nil {
		// Подробности внутренней ошибки записываем в журнал.
		// Клиенту не раскрываем технические сведения о базе.
		log.Printf("create game: %v", err)

		writeJSON(
			w,
			http.StatusInternalServerError,
			map[string]string{"error": "failed to create game"},
		)
		return
	}

	// Возвращаем созданную игру вместе с UUID.
	writeJSON(
		w,
		http.StatusCreated,
		toGameResponse(game),
	)
}

// getGame возвращает состояние игры по UUID из адреса запроса.
//
// Если UUID некорректен, клиент получает HTTP 400.
// Если игра не существует, возвращается HTTP 404.
// Ошибки работы с PostgreSQL приводят к HTTP 500.
func (a *app) getGame(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Получаем строковый идентификатор из маршрута.
	// Преобразуем его в типизированный uuid.UUID.
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "invalid game ID"},
		)
		return
	}

	// Загружаем состояние игры непосредственно из PostgreSQL.
	game, err := a.games.Get(r.Context(), id)

	if errors.Is(err, repository.ErrGameNotFound) {
		writeJSON(
			w,
			http.StatusNotFound,
			map[string]string{"error": "game not found"},
		)
		return
	}

	if err != nil {
		log.Printf("get game %s: %v", id, err)

		writeJSON(
			w,
			http.StatusInternalServerError,
			map[string]string{"error": "failed to get game"},
		)
		return
	}

	writeJSON(
		w,
		http.StatusOK,
		toGameResponse(game),
	)
}

// makeMove обрабатывает запрос на выполнение хода.
//
// Метод проверяет UUID и JSON-запрос, после чего передаёт
// координаты в репозиторий. Репозиторий загружает игру,
// выполняет доменную логику в транзакции и сохраняет результат.
func (a *app) makeMove(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Определяем, в какой именно игре нужно выполнить ход.
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "invalid game ID"},
		)
		return
	}

	var req moveRequest

	// Ограничиваем размер тела запроса одним килобайтом.
	// Запрещаем неизвестные поля JSON, чтобы обнаруживать
	// опечатки в именах параметров.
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

	// Указатели позволяют отличать пропущенный параметр
	// от координаты со значением 0.
	if req.Row == nil || req.Col == nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "row and col are required"},
		)
		return
	}

	// Репозиторий выполняет ход внутри транзакции PostgreSQL.
	//
	// Внутри GameRepository.Move вызывается доменный метод
	// Game.Move, который проверяет правила игры.
	game, err := a.games.Move(
		r.Context(),
		id,
		*req.Row,
		*req.Col,
	)

	if errors.Is(err, repository.ErrGameNotFound) {
		writeJSON(
			w,
			http.StatusNotFound,
			map[string]string{"error": "game not found"},
		)
		return
	}

	if errors.Is(err, repository.ErrInvalidMove) {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": err.Error()},
		)
		return
	}

	if err != nil {
		log.Printf("move game %s: %v", id, err)

		writeJSON(
			w,
			http.StatusInternalServerError,
			map[string]string{"error": "failed to make move"},
		)
		return
	}

	// Возвращаем состояние, которое было успешно сохранено.
	writeJSON(
		w,
		http.StatusOK,
		toGameResponse(game),
	)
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
