package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// ErrUserNotFound означает, что пользователь с указанным
// логином или UUID отсутствует в базе данных.
//
// Эта ошибка позволяет вызывающему коду отличать отсутствие
// пользователя от технических ошибок PostgreSQL.
var ErrUserNotFound = errors.New("user not found")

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

// scanUser преобразует строку результата SQL-запроса
// в доменную структуру User.
//
// Функция не выполняет запрос самостоятельно.
// Она получает результат запроса через интерфейс pgx.Row
// и записывает полученные значения в поля структуры.
//
// Порядок аргументов Scan должен соответствовать порядку
// столбцов в SELECT-запросах, использующих эту функцию.
func scanUser(row pgx.Row) (domain.User, error) {
	var user domain.User
	var dbID pgtype.UUID

	// Читаем поля записи непосредственно в переменные
	// и поля структуры User.
	//
	// Оператор & передаёт адрес переменной, позволяя Scan
	// записать в неё значение, полученное от PostgreSQL.
	err := row.Scan(
		&dbID,
		&user.Login,
		&user.PasswordHash,
		&user.CreatedAt,
		&user.UpdatedAt,
	)

	if err != nil {
		// Возвращаем ошибку вызывающему методу.
		//
		// В частности, здесь может возникнуть pgx.ErrNoRows,
		// если запрос не нашёл ни одной записи.
		return domain.User{}, err
	}

	// Проверяем, что первичный ключ не содержит SQL NULL.
	//
	// Это не должно происходить при корректной схеме,
	// поскольку id объявлен как PRIMARY KEY.
	if !dbID.Valid {
		return domain.User{}, errors.New(
			"database returned NULL user ID",
		)
	}

	// Преобразуем UUID драйвера PostgreSQL
	// в UUID, используемый нашей доменной моделью.
	user.ID = uuid.UUID(dbID.Bytes)

	return user, nil
}

// GetByLogin получает пользователя из PostgreSQL по логину.
//
// Поиск не зависит от регистра символов, поскольку в базе
// данных для логинов создан уникальный индекс lower(login).
//
// Метод возвращает пользователя вместе с хешем пароля.
// Этот хеш необходим будущему сервису авторизации.
//
// Если пользователь отсутствует, возвращается ErrUserNotFound.
func (r *UserRepository) GetByLogin(
	ctx context.Context,
	login string,
) (domain.User, error) {

	// Выполняем поиск пользователя по логину.
	//
	// lower(login) позволяет находить одну учётную запись
	// независимо от регистра букв в переданном логине.
	//
	// Порядок столбцов должен совпадать с порядком
	// аргументов Scan внутри функции scanUser.
	user, err := scanUser(
		r.pool.QueryRow(
			ctx,
			`SELECT id, login, password_hash,
                    created_at, updated_at
             FROM users
             WHERE lower(login) = lower($1)`,
			login,
		),
	)

	// QueryRow сообщает об отсутствии результата
	// через ошибку pgx.ErrNoRows при вызове Scan.
	//
	// Преобразуем её в ошибку нашего приложения.
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, fmt.Errorf(
			"get user by login: %w",
			ErrUserNotFound,
		)
	}

	// Сохраняем исходную ошибку для диагностики.
	if err != nil {
		return domain.User{}, fmt.Errorf(
			"get user by login: %w", err,
		)
	}

	return user, nil
}

// GetByID получает пользователя из PostgreSQL по UUID.
//
// Метод принимает тип uuid.UUID, поэтому не занимается
// проверкой или преобразованием строковых идентификаторов.
//
// Если пользователь с таким идентификатором отсутствует,
// возвращается ErrUserNotFound.
func (r *UserRepository) GetByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.User, error) {

	// Преобразуем UUID доменной модели в тип драйвера.
	//
	// Valid равен true, поскольку передаём конкретное
	// значение UUID, а не SQL NULL.
	dbID := pgtype.UUID{
		Bytes: [16]byte(id),
		Valid: true,
	}

	// Получаем запись по первичному ключу.
	//
	// Столбец id индексируется PostgreSQL благодаря PRIMARY KEY.
	// Это позволяет эффективно искать пользователя по UUID.
	user, err := scanUser(
		r.pool.QueryRow(
			ctx,
			`SELECT id, login, password_hash,
                    created_at, updated_at
             FROM users
             WHERE id = $1`,
			dbID,
		),
	)

	// Отсутствие пользователя обрабатываем отдельно
	// от других ошибок базы данных.
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, fmt.Errorf(
			"get user %s: %w",
			id,
			ErrUserNotFound,
		)
	}

	if err != nil {
		return domain.User{}, fmt.Errorf(
			"get user %s: %w",
			id,
			err,
		)
	}

	return user, nil
}
