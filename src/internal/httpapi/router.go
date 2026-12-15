package httpapi

import (
	"fmt"
	"net/http"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/repository"
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/service"
)

// Handler объединяет HTTP-обработчики и зависимости приложения.
//
// Игровые запросы обрабатываются через GameRepository.
// Запросы регистрации и авторизации передаются AuthService.
//
// Сам Handler не создаёт соединений с PostgreSQL
// и не выполняет хеширование паролей.
type Handler struct {
	games *repository.GameRepository
	auth  *service.AuthService
}

// NewHandler создаёт HTTP-обработчик с готовыми зависимостями.
//
// Репозиторий и сервис авторизации создаются за пределами
// HTTP-слоя и передаются в конструктор через указатели.
//
// Handler сохраняет эти указатели для последующих запросов.
func NewHandler(
	games *repository.GameRepository,
	auth *service.AuthService,
) *Handler {
	return &Handler{
		games: games,
		auth:  auth,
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
	// Перед созданием игры проверяем учётные данные пользователя.
	mux.Handle(
		"POST /games",
		h.requireAuth(http.HandlerFunc(h.createGame)),
	)
	// Разрешаем регистрацию нового пользователя без авторизации.
	mux.HandleFunc("POST /auth/signup", h.signUp)
	// Разрешаем проверку учётных данных пользователя.
	//
	// Логин и пароль передаются в заголовке Authorization.
	mux.HandleFunc("POST /auth/login", h.login)
	mux.Handle(
		"GET /games/{id}",
		h.requireAuth(http.HandlerFunc(h.getGame)),
	)
	// Перед выполнением хода проверяем учётные данные пользователя.
	mux.Handle(
		"POST /games/current/moves",
		h.requireAuth(http.HandlerFunc(h.makeMove)),
	)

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
