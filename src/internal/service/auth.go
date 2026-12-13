package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// ErrInvalidCredentials означает, что введённый пароль
// не соответствует сохранённому хешу пользователя.
var ErrInvalidCredentials = errors.New("invalid credentials")

// SignUpRequest содержит данные новой регистрации.
//
// Login является именем пользователя.
// Password содержит исходный пароль, который необходимо
// проверить и захешировать до сохранения в PostgreSQL.
//
// Эта структура описывает входные данные регистрации.
// Она не является записью пользователя в базе данных.
type SignUpRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

// AuthService организует регистрацию и аутентификацию.
//
// Сервис не выполняет SQL-запросы самостоятельно.
// Для работы с пользователями он использует UserService.
type AuthService struct {
	users *UserService
}

// NewAuthService создаёт сервис авторизации.
//
// Функция получает указатель на уже созданный UserService.
// Новый UserService внутри конструктора не создаётся.
func NewAuthService(users *UserService) *AuthService {
	return &AuthService{
		users: users,
	}
}

// Register регистрирует нового пользователя.
//
// Проверку регистрационных данных, хеширование пароля
// и обращение к репозиторию выполняет UserService.
//
// Метод возвращает nil при успешной регистрации.
// При неудаче сохраняется исходная причина ошибки.
func (a *AuthService) Register(
	ctx context.Context,
	req SignUpRequest,
) error {
	return a.users.Register(
		ctx,
		req.Login,
		req.Password,
	)
}

// Authenticate проверяет логин и пароль пользователя.
//
// Метод получает пользователя вместе с сохранённым хешем
// и сравнивает его с введённым паролем при помощи bcrypt.
//
// При успешной проверке возвращается UUID пользователя.
// При неправильном пароле возвращается ErrInvalidCredentials.
//
// Ошибки чтения пользователя сохраняются для последующей
// обработки, чтобы не скрывать сбои PostgreSQL.
func (a *AuthService) Authenticate(
	ctx context.Context,
	login string,
	password string,
) (uuid.UUID, error) {

	// Получаем пользователя по логину.
	//
	// UserService обращается к UserRepository,
	// который выполняет SELECT в PostgreSQL.
	user, err := a.users.GetByLogin(ctx, login)
	if err != nil {
		return uuid.Nil, fmt.Errorf(
			"load user for authentication: %w", err,
		)
	}

	// Проверяем введённый пароль по сохранённому хешу.
	//
	// Библиотека bcrypt извлекает параметры из хеша
	// и выполняет проверку исходного пароля.
	//
	// Введённый пароль не сохраняется в PostgreSQL.
	err = bcrypt.CompareHashAndPassword(
		[]byte(user.PasswordHash),
		[]byte(password),
	)

	if err != nil {
		// Неправильный пароль является обычной ошибкой
		// аутентификации, а не внутренним сбоем сервера.
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return uuid.Nil, ErrInvalidCredentials
		}

		// Другие ошибки могут означать, например,
		// некорректный формат сохранённого хеша.
		return uuid.Nil, fmt.Errorf(
			"verify password hash: %w", err,
		)
	}

	// Пароль подтверждён. Возвращаем UUID пользователя,
	// который был получен из PostgreSQL.
	return user.ID, nil
}
