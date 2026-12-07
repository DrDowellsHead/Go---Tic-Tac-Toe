package httpapi

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/google/uuid"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/domain"
)

// gameResponse определяет JSON-представление игровой партии.
//
// Эта структура отделена от domain.Game, чтобы изменения
// внутренней игровой модели не приводили автоматически
// к изменениям внешнего HTTP API.
type gameResponse struct {
	ID         uuid.UUID         `json:"id"`
	Board      [3][3]domain.Cell `json:"board"`
	Turn       domain.Cell       `json:"turn"`
	Status     domain.GameStatus `json:"status"`
	WinnerCell domain.Cell       `json:"winner_cell"`
}

// toGameResponse преобразует доменную модель в HTTP-ответ.
//
// Поля копируются по значению. В частности, массив Board
// копируется целиком, поэтому ответ не разделяет с исходной
// структурой память игрового поля.
func toGameResponse(game domain.Game) gameResponse {
	return gameResponse{
		ID:         game.ID,
		Board:      game.Board,
		Turn:       game.Turn,
		Status:     game.Status,
		WinnerCell: game.WinnerCell,
	}
}

// writeJSON преобразует переданное значение в JSON
// и отправляет его клиенту с указанным HTTP-статусом.
//
// Сначала выполняется сериализация, а затем записываются
// заголовки и тело ответа. Это позволяет вернуть HTTP 500,
// если подготовить JSON не удалось.
func writeJSON(
	w http.ResponseWriter,
	status int,
	value any,
) {
	data, err := json.Marshal(value)
	if err != nil {
		http.Error(
			w,
			"internal server error",
			http.StatusInternalServerError,
		)
		return
	}

	// Указываем формат ответа до записи HTTP-статуса.
	// После отправки заголовков изменить статус уже нельзя.
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	// Записываем готовые JSON-байты в HTTP-ответ.
	//
	// Ошибку записи фиксируем в журнале, поскольку ответ
	// уже мог быть частично отправлен клиенту.
	if _, err := w.Write(data); err != nil {
		log.Printf("response write error: %v", err)
	}
}
