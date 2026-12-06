package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/domain"
)

// ErrGameNotFound означает, что в базе данных отсутствует игра
// с указанным идентификатором.
//
// Это отдельное значение ошибки, позволяющее вызывающему коду
// отличать отсутствие игры от проблем подключения к PostgreSQL
// и других внутренних ошибок.
var ErrGameNotFound = errors.New("game not found")

// ErrInvalidMove означает, что запрошенный ход нарушает правила игры.
//
// Например, клетка уже занята, координаты выходят за пределы доски
// или партия завершена. Эта ошибка позволяет вызывающему коду
// отличать нарушение игровых правил от сбоя PostgreSQL.
var ErrInvalidMove = errors.New("invalid game move")

// GameRepository отвечает за сохранение и получение игровых данных
// из PostgreSQL. Он изолирует SQL-запросы от игровой логики,
// чтобы доменная модель Game не зависела от способа хранения данных.
type GameRepository struct {
	// pool содержит указатель на общий пул соединений с PostgreSQL.
	// Репозиторий использует существующий пул, а не создаёт
	// новое подключение при каждом обращении к базе данных.
	pool *pgxpool.Pool
}

// NewGameRepository создаёт репозиторий для работы с играми.
//
// Функция принимает уже созданный пул соединений. Передаётся указатель,
// поэтому новый объект pgxpool.Pool не создаётся. За управление временем
// жизни пула отвечает код, который его первоначально создал.
func NewGameRepository(pool *pgxpool.Pool) *GameRepository {
	return &GameRepository{
		pool: pool,
	}
}

// Create создаёт новую игру и сохраняет её первоначальное состояние
// в PostgreSQL.
//
// UUID игры генерируется на стороне PostgreSQL. После выполнения
// INSERT метод получает созданный идентификатор, записывает его
// в доменную модель и возвращает заполненную структуру Game.
//
// Если сохранение не удалось, метод возвращает нулевое значение Game
// и ошибку с описанием операции, на которой произошёл сбой.
func (r *GameRepository) Create(
	ctx context.Context,
) (domain.Game, error) {

	// Создаём игру с пустой доской, первым ходом X
	// и состоянием InProgress.
	//
	// На этом этапе ID ещё содержит нулевой UUID, поскольку
	// настоящий идентификатор будет сгенерирован PostgreSQL.
	game := domain.NewGame()

	// Преобразуем двумерный массив доски в JSON.
	//
	// json.Marshal возвращает срез байтов []byte. Для пустой доски
	// результат будет содержать текст [[0,0,0],[0,0,0],[0,0,0]].
	//
	// Преобразование необходимо, поскольку поле board в PostgreSQL
	// имеет тип JSONB, а в доменной модели доска представлена
	// массивом [3][3]Cell.
	boardJSON, err := json.Marshal(game.Board)
	if err != nil {
		// Оператор %w сохраняет исходную ошибку внутри новой.
		// Благодаря этому вызывающий код сможет определить причину
		// сбоя с помощью errors.Is или errors.As.
		return domain.Game{}, fmt.Errorf(
			"marshal game board: %w", err,
		)
	}

	// Подготавливаем переменную для UUID, возвращаемого PostgreSQL.
	//
	// Тип pgtype.UUID используется только на уровне взаимодействия
	// с базой данных. Он содержит 16 байтов идентификатора и поле
	// Valid, позволяющее отличать действительное значение от SQL NULL.
	var dbID pgtype.UUID

	// Выполняем INSERT и сразу получаем идентификатор новой строки.
	//
	// Параметры $1, $2, $3 и $4 передаются драйверу отдельно
	// от SQL-запроса. Это позволяет не собирать SQL конкатенацией
	// строк и защищает значения параметров от SQL-инъекций.
	//
	// Приведение $1::jsonb указывает PostgreSQL, что переданная
	// строка должна быть интерпретирована как значение JSONB.
	//
	// RETURNING id возвращает UUID, созданный PostgreSQL
	// с помощью значения DEFAULT gen_random_uuid().
	//
	// QueryRow подготавливает получение одной строки результата,
	// а Scan считывает возвращённый UUID в переменную dbID.
	err = r.pool.QueryRow(
		ctx,
		`INSERT INTO games (board, turn, status, winner)
         VALUES ($1::jsonb, $2, $3, $4)
         RETURNING id`,
		string(boardJSON),
		int16(game.Turn),
		int16(game.Status),
		int16(game.WinnerCell),
	).Scan(&dbID)

	if err != nil {
		// Добавляем к исходной ошибке название операции.
		// Это поможет отличить сбой INSERT от ошибок
		// сериализации, подключения и других операций.
		return domain.Game{}, fmt.Errorf(
			"create game in database: %w", err,
		)
	}

	// Проверяем, что база данных действительно вернула UUID.
	//
	// В нашей схеме столбец id объявлен как PRIMARY KEY,
	// поэтому NULL не допускается. Проверка дополнительно
	// защищает код от неожиданного нарушения этого контракта.
	if !dbID.Valid {
		return domain.Game{}, fmt.Errorf(
			"database returned NULL game ID",
		)
	}

	// Преобразуем UUID драйвера в UUID доменной модели.
	//
	// Оба типа используют массив из 16 байтов, поэтому
	// можно выполнить преобразование без промежуточной строки.
	//
	// В результате доменная модель не зависит от pgtype.UUID
	// и может использоваться независимо от PostgreSQL.
	game.ID = uuid.UUID(dbID.Bytes)

	// Возвращаем значение Game, а не указатель на него.
	//
	// Оператор * разыменовывает указатель game. При возврате
	// структуры по значению вызывающий код получает собственное
	// значение Game, включая массив игрового поля.
	return *game, nil
}

// scanGame преобразует одну строку результата SQL-запроса
// в доменную структуру Game.
//
// Функция используется внутри репозитория и не экспортируется
// за пределы пакета.
//
// Она не выполняет SQL-запрос самостоятельно, а получает объект
// pgx.Row, представляющий результат запроса, созданного вызывающим кодом.
//
// Если чтение или преобразование данных завершается ошибкой,
// функция возвращает нулевое значение Game и соответствующую ошибку.
func scanGame(row pgx.Row) (domain.Game, error) {
	var game domain.Game

	// Подготавливаем переменные для получения значений из PostgreSQL.
	//
	// UUID сначала читается в тип драйвера pgtype.UUID.
	// Доска будет прочитана как текст JSON.
	// Числовые поля SMALLINT читаются в переменные int16.
	var dbID pgtype.UUID
	var boardJSON string
	var turn, status, winner int16

	// Scan записывает значения столбцов в переданные переменные.
	//
	// Порядок аргументов Scan должен точно соответствовать порядку
	// столбцов в SELECT-запросе, который передаёт сюда результат.
	//
	// Оператор & передаёт адрес переменной, чтобы драйвер мог
	// записать в неё прочитанное значение.
	err := row.Scan(
		&dbID,
		&boardJSON,
		&turn,
		&status,
		&winner,
	)

	if err != nil {
		return domain.Game{}, err
	}

	// Проверяем, что база вернула действительное значение UUID.
	//
	// Столбец id объявлен как PRIMARY KEY и не допускает NULL.
	// Если NULL всё же встретился, это нарушение ожидаемой схемы.
	if !dbID.Valid {
		return domain.Game{},
			errors.New("database returned NULL game ID")
	}

	// Преобразуем JSON-представление доски обратно в массив Go.
	//
	// json.Unmarshal читает JSON из среза байтов и записывает
	// значения клеток непосредственно в массив game.Board.
	if err := json.Unmarshal(
		[]byte(boardJSON),
		&game.Board,
	); err != nil {
		return domain.Game{},
			fmt.Errorf("decode game board: %w", err)
	}

	// Переносим остальные значения в доменную модель.
	//
	// UUID преобразуется из типа драйвера в независимый тип uuid.UUID.
	// Числовые значения приводятся к соответствующим типам
	// Cell и GameStatus, определённым в пакете domain.
	game.ID = uuid.UUID(dbID.Bytes)
	game.Turn = domain.Cell(turn)
	game.Status = domain.GameStatus(status)
	game.WinnerCell = domain.Cell(winner)

	return game, nil
}

// Get получает игру из PostgreSQL по её UUID.
//
// Метод принимает типизированный идентификатор uuid.UUID.
// Благодаря этому репозиторий не занимается разбором строковых
// идентификаторов, полученных из HTTP-запросов.
//
// Если запись отсутствует, возвращается ErrGameNotFound.
// Все остальные ошибки дополняются контекстом операции.
func (r *GameRepository) Get(
	ctx context.Context,
	id uuid.UUID,
) (domain.Game, error) {

	// Преобразуем UUID доменной модели в тип драйвера PostgreSQL.
	//
	// Valid устанавливается в true, поскольку переданный UUID
	// представляет конкретное значение, а не SQL NULL.
	dbID := pgtype.UUID{
		Bytes: [16]byte(id),
		Valid: true,
	}

	// Выполняем SELECT для поиска игры по первичному ключу.
	//
	// PostgreSQL использует индекс первичного ключа games_pkey
	// для поиска подходящей записи, когда выбран индексный план.
	//
	// board::text преобразует JSONB в текстовое представление,
	// которое затем будет разобрано стандартным пакетом encoding/json.
	//
	// Порядок столбцов соответствует порядку аргументов
	// Scan внутри вспомогательной функции scanGame.
	game, err := scanGame(
		r.pool.QueryRow(
			ctx,
			`SELECT id, board::text, turn, status, winner
             FROM games
             WHERE id = $1`,
			dbID,
		),
	)

	// Отсутствие строки не является аварией PostgreSQL.
	//
	// pgx возвращает специальную ошибку ErrNoRows.
	// Мы преобразуем её в ошибку нашего репозитория,
	// которую позднее сможет обработать HTTP-слой.
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Game{}, fmt.Errorf(
			"get game %s: %w", id, ErrGameNotFound,
		)
	}

	// Остальные ошибки означают, что операция чтения
	// или преобразования данных не была выполнена успешно.
	if err != nil {
		return domain.Game{}, fmt.Errorf(
			"get game %s: %w", id, err,
		)
	}

	return game, nil
}

// Move выполняет ход в указанной игре и сохраняет новое состояние
// в PostgreSQL в пределах одной транзакции.
//
// Перед изменением доски метод блокирует соответствующую строку
// с помощью SELECT FOR UPDATE. Это предотвращает ситуацию,
// когда два одновременных запроса читают одно старое состояние
// и затем перезаписывают результаты друг друга.
//
// При ошибке изменения не сохраняются. После успешного COMMIT
// метод возвращает актуальное состояние игры.
func (r *GameRepository) Move(
	ctx context.Context,
	id uuid.UUID,
	row, col int,
) (domain.Game, error) {

	// Начинаем транзакцию PostgreSQL.
	//
	// Все последующие операции через tx относятся к одной
	// транзакции и выполняются с выделенным ей соединением.
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Game{}, fmt.Errorf(
			"begin game move transaction: %w", err,
		)
	}

	// Гарантируем попытку отката при любом выходе из метода.
	//
	// Если транзакция уже успешно завершена через Commit,
	// Rollback вернёт ошибку закрытой транзакции.
	// Эту ожидаемую ошибку можно игнорировать.
	defer tx.Rollback(context.Background())

	// Преобразуем доменный UUID в тип драйвера PostgreSQL.
	dbID := pgtype.UUID{
		Bytes: [16]byte(id),
		Valid: true,
	}

	// Читаем игру и блокируем её строку до завершения транзакции.
	//
	// Другой запрос, использующий FOR UPDATE для той же строки,
	// будет ожидать освобождения блокировки.
	game, err := scanGame(
		tx.QueryRow(
			ctx,
			`SELECT id, board::text, turn, status, winner
              FROM games
              WHERE id = $1
              FOR UPDATE`,
			dbID,
		),
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Game{}, fmt.Errorf(
			"move game %s: %w", id, ErrGameNotFound,
		)
	}

	if err != nil {
		return domain.Game{}, fmt.Errorf(
			"lock game %s: %w", id, err,
		)
	}

	// Применяем игровые правила к загруженному состоянию.
	//
	// Метод доменной модели проверяет координаты, занятость
	// клетки и статус игры, а затем определяет результат хода.
	if err := game.Move(row, col); err != nil {
		return domain.Game{}, fmt.Errorf(
			"%w: %w", ErrInvalidMove, err,
		)
	}

	// Преобразуем обновлённую доску в JSON для PostgreSQL.
	boardJSON, err := json.Marshal(game.Board)
	if err != nil {
		return domain.Game{}, fmt.Errorf(
			"encode updated game board: %w", err,
		)
	}

	// Сохраняем всю изменившуюся игровую информацию.
	//
	// updated_at изменяем явно, поскольку DEFAULT NOW()
	// выполняется только при первоначальной вставке строки.
	tag, err := tx.Exec(
		ctx,
		`UPDATE games
          SET board = $2::jsonb,
              turn = $3,
              status = $4,
              winner = $5,
              updated_at = NOW()
          WHERE id = $1`,
		dbID,
		string(boardJSON),
		int16(game.Turn),
		int16(game.Status),
		int16(game.WinnerCell),
	)

	if err != nil {
		return domain.Game{}, fmt.Errorf(
			"update game %s: %w", id, err,
		)
	}

	// Проверяем, что UPDATE действительно изменил одну строку.
	//
	// SELECT FOR UPDATE ранее нашёл эту игру, поэтому другое
	// количество обновлённых строк нарушает наши ожидания.
	if tag.RowsAffected() != 1 {
		return domain.Game{}, fmt.Errorf(
			"update game %s: expected one affected row, got %d",
			id,
			tag.RowsAffected(),
		)
	}

	// Подтверждаем все изменения и освобождаем блокировку строки.
	//
	// До успешного Commit нельзя считать ход сохранённым.
	if err := tx.Commit(ctx); err != nil {
		return domain.Game{}, fmt.Errorf(
			"commit game move %s: %w", id, err,
		)
	}

	return game, nil
}
