package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/repository"
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/service"
)

// Метод signUp обрабатывает HTTP-запрос регистрации.
//
// Он преобразует JSON в структуру SignUpRequest, вызывает
// AuthService и возвращает соответствующий HTTP-ответ.
//
// Проверка допустимости логина и пароля, создание bcrypt-хеша
// и запись пользователя в PostgreSQL выполняются
// в уже существующих сервисном и репозиторном слоях.
func (h *Handler) signUp(
	w http.ResponseWriter,
	r *http.Request,
) {
	var req service.SignUpRequest

	// Ограничиваем размер тела запроса одним килобайтом.
	//
	// Для регистрации достаточно короткого JSON-документа.
	// Это ограничение не позволяет читать произвольно
	// большие тела запросов в память приложения.
	decoder := json.NewDecoder(
		http.MaxBytesReader(w, r.Body, 1024),
	)

	// Запрещаем неизвестные имена полей.
	//
	// Например, поле "pasword" вместо "password"
	// должно приводить к ошибке входных данных.
	decoder.DisallowUnknownFields()

	// Преобразуем JSON в SignUpRequest.
	//
	// Метод Decode заполняет поля req данными,
	// полученными из тела HTTP-запроса.
	if err := decoder.Decode(&req); err != nil {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "invalid JSON"},
		)
		return
	}

	// Проверяем, что тело запроса содержит ровно
	// одно JSON-значение.
	//
	// После первого документа Decode должен вернуть io.EOF,
	// означающий отсутствие дополнительных данных.
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "expected one JSON object"},
		)
		return
	}

	// Передаём данные регистрации сервису авторизации.
	//
	// AuthService вызывает UserService, который проверяет
	// данные, хеширует пароль и обращается к UserRepository.
	err := h.auth.Register(r.Context(), req)

	// Некорректный логин является ошибкой данных клиента.
	if errors.Is(err, service.ErrInvalidLogin) {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "invalid login"},
		)
		return
	}

	// Некорректный пароль также не является сбоем сервера.
	if errors.Is(err, service.ErrInvalidPassword) {
		writeJSON(
			w,
			http.StatusBadRequest,
			map[string]string{"error": "invalid password"},
		)
		return
	}

	// Репозиторий возвращает ErrLoginTaken, если PostgreSQL
	// отклонил INSERT из-за уникального индекса логина.
	//
	// Код 409 Conflict показывает, что регистрация
	// конфликтует с уже существующей учётной записью.
	if errors.Is(err, repository.ErrLoginTaken) {
		writeJSON(
			w,
			http.StatusConflict,
			map[string]string{"error": "login is already taken"},
		)
		return
	}

	// Остальные ошибки считаем внутренними.
	//
	// Подробности записываем в журнал для диагностики.
	// Исходный пароль и сохранённый хеш не журналируем.
	if err != nil {
		log.Printf("register user: %v", err)

		writeJSON(
			w,
			http.StatusInternalServerError,
			map[string]string{"error": "registration failed"},
		)
		return
	}

	// Отсутствие ошибки означает успешную регистрацию.
	//
	// Возвращаем HTTP 201 Created без пользовательского
	// пароля, хеша и других внутренних данных.
	writeJSON(
		w,
		http.StatusCreated,
		map[string]bool{"success": true},
	)
}

// writeUnauthorized отправляет HTTP 401 при отсутствии
// корректных учётных данных пользователя.
//
// Заголовок WWW-Authenticate сообщает HTTP-клиенту,
// что для доступа требуется Basic Authentication.
//
// Клиенту возвращается одинаковое сообщение независимо
// от того, отсутствует пользователь или неверен пароль.
// Это не позволяет непосредственно определить существование
// логина по содержимому HTTP-ответа.
func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set(
		"WWW-Authenticate",
		`Basic realm="Tic-Tac-Toe", charset="UTF-8"`,
	)

	writeJSON(
		w,
		http.StatusUnauthorized,
		map[string]string{
			"error": "invalid credentials",
		},
	)
}

// login обрабатывает запрос на вход пользователя.
//
// Обработчик извлекает учётные данные из HTTP-заголовка
// Authorization и передаёт их сервису авторизации.
//
// При успешной проверке возвращается UUID пользователя.
// При неправильных учётных данных возвращается HTTP 401.
//
// Проверка пароля выполняется внутри AuthService,
// а чтение пользователя из PostgreSQL — через UserRepository.
func (h *Handler) login(
	w http.ResponseWriter,
	r *http.Request,
) {
	// BasicAuth извлекает логин и пароль из HTTP-заголовка
	// Authorization, использующего схему Basic.
	//
	// ok равен true, если заголовок имеет допустимый формат
	// Basic Authentication и содержит пару login:password.
	//
	// Сам BasicAuth не проверяет пароль по базе данных.
	login, password, ok := r.BasicAuth()

	if !ok {
		// Отсутствие корректного заголовка означает,
		// что клиент не предоставил необходимые данные.
		writeUnauthorized(w)
		return
	}

	// Передаём логин и пароль сервису авторизации.
	//
	// AuthService получает пользователя из PostgreSQL
	// через UserService и UserRepository.
	//
	// Затем сервис сравнивает введённый пароль
	// с сохранённым bcrypt-хешем.
	userID, err := h.auth.Authenticate(
		r.Context(),
		login,
		password,
	)

	// Отсутствие пользователя и неправильный пароль
	// должны приводить к одинаковому HTTP-ответу.
	//
	// errors.Is находит соответствующую ошибку даже тогда,
	// когда она была обёрнута через fmt.Errorf с %w.
	if errors.Is(err, repository.ErrUserNotFound) ||
		errors.Is(err, service.ErrInvalidCredentials) {

		writeUnauthorized(w)
		return
	}

	// Остальные ошибки означают, что проверка завершилась
	// с техническим сбоем, например из-за недоступности БД.
	//
	// Не следует превращать такие ошибки в HTTP 401,
	// поскольку клиент не обязательно ввёл неверный пароль.
	if err != nil {
		log.Printf("authenticate user: %v", err)

		writeJSON(
			w,
			http.StatusInternalServerError,
			map[string]string{
				"error": "authentication failed",
			},
		)
		return
	}

	// Отсутствие ошибки означает, что пароль подтверждён.
	//
	// Возвращаем UUID пользователя, полученный из базы.
	// Сам пароль и его хеш в HTTP-ответ не включаем.
	writeJSON(
		w,
		http.StatusOK,
		map[string]string{
			"user_id": userID.String(),
		},
	)
}
