package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/google/uuid"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/repository"
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/service"
)

// contextKey представляет собственный тип ключа
// для хранения дополнительных данных HTTP-запроса.
//
// Отдельный тип предотвращает случайное совпадение ключей,
// используемых разными пакетами приложения.
type contextKey string

// authenticatedUserIDKey используется для хранения UUID
// пользователя, успешно прошедшего аутентификацию.
//
// Ключ не экспортируется за пределы пакета httpapi.
const authenticatedUserIDKey contextKey = "authenticatedUserID"

// userIDFromContext получает UUID авторизованного пользователя
// из контекста HTTP-запроса.
//
// Второе возвращаемое значение показывает, удалось ли
// получить значение нужного типа.
//
// Функция не выполняет запросов к PostgreSQL и не проверяет
// пароль. Она только читает ранее сохранённый UUID.
func userIDFromContext(ctx context.Context) (uuid.UUID, bool) {
	userID, ok := ctx.Value(authenticatedUserIDKey).(uuid.UUID)

	return userID, ok
}

// requireAuth создаёт Middleware для проверки авторизации.
//
// Middleware получает следующий HTTP-обработчик и возвращает
// новый обработчик, который сначала проверяет пользователя.
//
// При успешной проверке UUID пользователя записывается
// в контекст запроса, после чего управление передаётся
// исходному обработчику.
//
// При отсутствии или неправильности учётных данных
// исходный обработчик не вызывается.
func (h *Handler) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		// Извлекаем логин и пароль из заголовка Authorization.
		//
		// BasicAuth проверяет формат заголовка, но не
		// подтверждает правильность самих учётных данных.
		login, password, ok := r.BasicAuth()

		if !ok {
			writeUnauthorized(w)
			return
		}

		// Проверяем учётные данные через уже существующий
		// сервис авторизации.
		//
		// Здесь повторно используется AuthService.Authenticate,
		// а не создаётся новая реализация проверки паролей.
		userID, err := h.auth.Authenticate(
			r.Context(),
			login,
			password,
		)

		// Неизвестный логин и неправильный пароль
		// должны возвращать одинаковый HTTP-ответ.
		if errors.Is(err, repository.ErrUserNotFound) ||
			errors.Is(err, service.ErrInvalidCredentials) {

			writeUnauthorized(w)
			return
		}

		// Технические ошибки не должны маскироваться
		// под неправильные учётные данные.
		if err != nil {
			log.Printf("authenticate request: %v", err)

			writeJSON(
				w,
				http.StatusInternalServerError,
				map[string]string{
					"error": "authentication failed",
				},
			)
			return
		}

		// Создаём новый контекст на основе существующего.
		//
		// В него записываем UUID пользователя, который
		// успешно прошёл проверку учётных данных.
		ctx := context.WithValue(
			r.Context(),
			authenticatedUserIDKey,
			userID,
		)

		// Создаём новую копию HTTP-запроса с обновлённым
		// контекстом.
		//
		// Сам исходный запрос и его контекст не изменяются.
		authenticatedRequest := r.WithContext(ctx)

		// Передаём управление следующему обработчику.
		//
		// Теперь он может получить UUID пользователя
		// через userIDFromContext.
		next.ServeHTTP(w, authenticatedRequest)
	})
}
