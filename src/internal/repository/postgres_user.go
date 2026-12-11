package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/domain"
)

// ErrLoginTaken означает, что пользователь с таким логином
// уже зарегистрирован.
//
// Репозиторий возвращает эту ошибку вместо технической ошибки
// PostgreSQL, чтобы остальные компоненты приложения могли
// корректно обработать попытку повторной регистрации.
var ErrLoginTaken = errors.New("login is already taken")

// UserRepository отвечает за сохранение и получение
// учётных записей пользователей из PostgreSQL.
//
// Репозиторий выполняет операции с данными, но не проверяет
// пароли и не принимает решения об авторизации пользователя.
type UserRepository struct {
	// Храним указатель на существующий пул соединений.
	//
	// Один пул может использоваться несколькими репозиториями.
	// Это не означает, что все запросы используют одно
	// физическое соединение с PostgreSQL.
	pool *pgxpool.Pool
}

// NewUserRepository создаёт репозиторий пользователей.
//
// Переданный пул не копируется и не создаётся повторно.
// За его закрытие отвечает компонент, который создал пул.
func NewUserRepository(pool *pgxpool.Pool) *UserRepository {
	return &UserRepository{
		pool: pool,
	}
}

// Create сохраняет нового пользователя в PostgreSQL.
//
// Метод принимает логин и заранее вычисленный хеш пароля.
// Исходный пароль передавать в репозиторий нельзя.
//
// PostgreSQL создаёт UUID и устанавливает временные метки.
// Метод читает эти значения и возвращает заполненную модель User.
//
// Если логин уже занят, возвращается ErrLoginTaken.
func (r *UserRepository) Create(
	ctx context.Context,
	login string,
	passwordHash string,
) (domain.User, error) {

	// Создаём доменную модель с известными данными.
	//
	// UUID и временные метки пока имеют нулевые значения.
	// Их мы получим после успешного INSERT.
	user := domain.User{
		Login:        login,
		PasswordHash: passwordHash,
	}

	// pgtype.UUID позволяет получить идентификатор из PostgreSQL
	// и отдельно проверить, не вернул ли сервер SQL NULL.
	var dbID pgtype.UUID

	// Создаём пользователя и сразу запрашиваем значения,
	// установленные базой данных.
	//
	// $1 и $2 являются параметрами SQL-запроса.
	// Значения передаются драйверу отдельно от SQL-текста.
	//
	// RETURNING позволяет прочитать UUID и временные метки
	// без выполнения отдельного SELECT-запроса.
	err := r.pool.QueryRow(
		ctx,
		`INSERT INTO users (login, password_hash)
         VALUES ($1, $2)
         RETURNING id, created_at, updated_at`,
		login,
		passwordHash,
	).Scan(
		&dbID,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		// PostgreSQL возвращает структурированную ошибку PgError.
		//
		// Код 23505 означает нарушение уникальности.
		// Дополнительно проверяем имя индекса, чтобы отличить
		// занятый логин от нарушения другого ограничения.
		var pgErr *pgconn.PgError

		if errors.As(err, &pgErr) &&
			pgErr.Code == "23505" &&
			pgErr.ConstraintName == "users_login_lower_unique" {

			return domain.User{}, fmt.Errorf(
				"create user: %w", ErrLoginTaken,
			)
		}

		// Неизвестную ошибку не скрываем за ErrLoginTaken.
		// Сохраняем её для диагностики вызывающим кодом.
		return domain.User{}, fmt.Errorf(
			"create user in database: %w", err,
		)
	}

	// Столбец id является первичным ключом.
	// Поэтому получение SQL NULL нарушило бы контракт схемы.
	if !dbID.Valid {
		return domain.User{}, errors.New(
			"database returned NULL user ID",
		)
	}

	// Преобразуем массив из 16 байтов в доменный uuid.UUID.
	//
	// Промежуточная строка не требуется, поскольку оба типа
	// представляют UUID в виде массива одинакового размера.
	user.ID = uuid.UUID(dbID.Bytes)

	// Возвращаем пользователя с идентификатором,
	// логином, хешем пароля и временными метками.
	return user, nil
}
