package httpapi

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/google/uuid"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/repository"
)

// moveRequest описывает данные, необходимые для выполнения хода.
//
// Указатели позволяют отличать координату со значением 0
// от полностью отсутствующего поля в JSON-запросе.
type moveRequest struct {
	Row *int `json:"row"`
	Col *int `json:"col"`
}

// createGame обрабатывает запрос на создание новой партии.
//
// HTTP-слой не создаёт игровую модель самостоятельно.
// Он передаёт запрос репозиторию и преобразует полученный
// результат в JSON-ответ.
func (h *Handler) createGame(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Передаём контекст запроса в репозиторий.
	// Если запрос будет отменён, драйвер сможет получить
	// сигнал об отмене выполняемой операции.
	game, err := h.games.Create(r.Context())
	if err != nil {
		// Подробности внутренней ошибки сохраняем в журнале.
		// Клиенту возвращаем сообщение без технических данных БД.
		log.Printf("create game: %v", err)

		writeJSON(
			w,
			http.StatusInternalServerError,
			map[string]string{"error": "failed to create game"},
		)
		return
	}

	writeJSON(
		w,
		http.StatusCreated,
		toGameResponse(game),
	)
}

// getGame возвращает состояние партии по её UUID.
//
// Идентификатор извлекается из URL и проверяется до обращения
// к репозиторию. Ошибки преобразуются в соответствующие
// HTTP-коды: 400, 404 или 500.
func (h *Handler) getGame(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Извлекаем идентификатор из маршрута /games/{id}.
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "invalid game ID"},
		)
		return
	}

	// Получаем актуальное состояние игры из PostgreSQL.
	game, err := h.games.Get(r.Context(), id)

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
// Обработчик отвечает за HTTP-формат, разбор координат
// и преобразование ошибок в HTTP-коды.
//
// Проверка игровых правил и сохранение результата
// выполняются через существующий метод репозитория.
func (h *Handler) makeMove(
	w http.ResponseWriter,
	r *http.Request,
) {
	// Определяем игру, для которой отправлен ход.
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

	// Ограничиваем размер JSON и запрещаем неизвестные поля.
	// Это позволяет отклонять слишком большие запросы
	// и обнаруживать неправильные имена параметров.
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

	// Проверяем присутствие обеих координат.
	// Координата 0 допустима и не должна считаться
	// отсутствующим значением.
	if req.Row == nil || req.Col == nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "row and col are required"},
		)
		return
	}

	// Передаём ход в репозиторий.
	//
	// Репозиторий обеспечивает транзакционное сохранение,
	// а доменная модель проверяет правила игры.
	game, err := h.games.Move(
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

	writeJSON(
		w,
		http.StatusOK,
		toGameResponse(game),
	)
}
