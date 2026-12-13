package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/domain"
)

// ErrInvalidLogin означает, что логин не соответствует
// правилам регистрации пользователей.
var ErrInvalidLogin = errors.New("invalid login")

// ErrInvalidPassword означает, что пароль не соответствует
// правилам регистрации пользователей.
var ErrInvalidPassword = errors.New("invalid password")

// userStore описывает операции с пользователями,
// которые необходимы сервисному слою.
//
// Это интерфейс, а не структура для хранения данных.
// Конкретная реализация находится в UserRepository.
//
// Интерфейс объявлен здесь, поскольку именно UserService
// определяет, какие возможности хранилища ему требуются.
type userStore interface {
	Create(
		ctx context.Context,
		login string,
		passwordHash string,
	) (domain.User, error)

	GetByLogin(
		ctx context.Context,
		login string,
	) (domain.User, error)

	GetByID(
		ctx context.Context,
		id uuid.UUID,
	) (domain.User, error)
}

// UserService организует операции с учётными записями.
//
// Сервис отвечает за проверку регистрационных данных
// и безопасную подготовку пароля перед сохранением.
//
// Самостоятельно SQL-запросы он не выполняет.
type UserService struct {
	store userStore
}

// NewUserService создаёт сервис пользователей.
//
// В качестве зависимости передаётся объект, который
// реализует интерфейс userStore.
//
// Например, это может быть существующий UserRepository.
func NewUserService(store userStore) *UserService {
	return &UserService{
		store: store,
	}
}

// Register регистрирует нового пользователя.
//
// Метод проверяет логин и пароль, вычисляет bcrypt-хеш
// и передаёт подготовленные данные в репозиторий.
//
// Исходный пароль не сохраняется в базе данных.
//
// При успешной регистрации возвращается nil.
// При ошибке возвращается причина неудачи.
func (s *UserService) Register(
	ctx context.Context,
	login string,
	password string,
) error {

	// Проверяем длину логина по количеству символов Unicode.
	//
	// Дополнительно запрещаем пробельные символы по краям.
	// Это соответствует ограничениям нашей модели данных
	// и позволяет обнаружить некорректный логин заранее.
	loginLength := utf8.RuneCountInString(login)

	if loginLength < 3 ||
		loginLength > 64 ||
		strings.TrimSpace(login) != login {

		return fmt.Errorf(
			"%w: login must contain 3 to 64 characters without surrounding whitespace",
			ErrInvalidLogin,
		)
	}

	// Для пароля проверяем минимальное количество символов
	// и максимальную длину в байтах.
	//
	// len(password) возвращает количество байтов, а не
	// символов Unicode. Это существенно для bcrypt,
	// который ограничивает пароль 72 байтами.
	if utf8.RuneCountInString(password) < 8 ||
		len(password) > 72 {

		return fmt.Errorf(
			"%w: password must contain at least 8 characters and no more than 72 bytes",
			ErrInvalidPassword,
		)
	}

	// Создаём bcrypt-хеш исходного пароля.
	//
	// Функция использует случайную соль и вычислительную
	// стоимость bcrypt.DefaultCost.
	//
	// Результат представляет собой срез байтов,
	// содержащий хеш и параметры, необходимые для проверки.
	passwordHash, err := bcrypt.GenerateFromPassword(
		[]byte(password),
		bcrypt.DefaultCost,
	)

	if err != nil {
		return fmt.Errorf(
			"hash user password: %w", err,
		)
	}

	// Сохраняем логин и вычисленный хеш в PostgreSQL.
	//
	// Репозиторий не получает исходный пароль.
	// Если логин уже занят, он вернёт соответствующую ошибку.
	_, err = s.store.Create(
		ctx,
		login,
		string(passwordHash),
	)

	if err != nil {
		return fmt.Errorf(
			"register user: %w", err,
		)
	}

	return nil
}

// GetByLogin получает зарегистрированного пользователя
// по его логину.
//
// Метод понадобится сервису авторизации для получения
// сохранённого хеша пароля.
func (s *UserService) GetByLogin(
	ctx context.Context,
	login string,
) (domain.User, error) {
	return s.store.GetByLogin(ctx, login)
}

// GetByID получает зарегистрированного пользователя
// по его UUID.
//
// Возвращаемая модель содержит PasswordHash.
// HTTP-слой не должен отправлять это поле клиенту.
func (s *UserService) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.User, error) {
	return s.store.GetByID(ctx, id)
}
