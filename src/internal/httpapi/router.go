package httpapi

import (
	"fmt"
	"net/http"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/repository"
)

// Handler объединяет HTTP-обработчики приложения и предоставляет
// им доступ к необходимым зависимостям.
//
// Репозиторий передаётся при создании Handler.
// Благодаря этому HTTP-слой не создаёт соединения с PostgreSQL
// самостоятельно и не управляет временем жизни пула соединений.
type Handler struct {
	games *repository.GameRepository
}

// NewHandler создаёт HTTP-обработчик с готовым репозиторием.
//
// Функция получает указатель на существующий GameRepository.
// Копирование самого репозитория не производится.
func NewHandler(games *repository.GameRepository) *Handler {
	return &Handler{
		games: games,
	}
}

// Routes создаёт маршрутизатор и регистрирует HTTP-маршруты.
//
// Каждый маршрут связывает HTTP-метод и адрес с определённым
// обработчиком. Фигурные скобки в маршруте обозначают
// переменную часть URL, которую можно получить через PathValue.
//
// Метод возвращает http.Handler, поэтому созданный
// маршрутизатор можно непосредственно передать HTTP-серверу.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("POST /games", h.createGame)
	mux.HandleFunc("GET /games/{id}", h.getGame)
	mux.HandleFunc("POST /games/{id}/moves", h.makeMove)

	return mux
}

// healthHandler предоставляет простой HTTP-адрес для проверки
// того, что веб-сервер запущен и способен отвечать на запросы.
//
// Ответ OK не гарантирует доступность PostgreSQL.
// Он подтверждает только работоспособность HTTP-обработчика.
func healthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")

	fmt.Fprintln(w, "OK")
}
