package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/datasource"
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/httpapi"
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/repository"
)

// main является точкой входа серверного приложения.
//
// Функция получает конфигурацию, создаёт необходимые
// зависимости и запускает HTTP-сервер.
//
// Игровые правила, SQL-запросы и обработка HTTP-запросов
// находятся в соответствующих пакетах и здесь не реализуются.
func main() {
	// Получаем адрес подключения к PostgreSQL из окружения.
	// Строку подключения не храним непосредственно в коде.
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is not set")
	}

	// Ограничиваем время первоначальной проверки соединения.
	// Контекст передаётся в datasource.Connect.
	ctx, cancel := context.WithTimeout(
		context.Background(),
		5*time.Second,
	)

	// Создаём общий пул соединений с PostgreSQL.
	pool, err := datasource.Connect(ctx, dsn)
	cancel()

	if err != nil {
		log.Fatal("PostgreSQL connection failed: ", err)
	}

	// Закрываем пул при обычном выходе из функции main.
	// При принудительном завершении через log.Fatal
	// отложенные вызовы defer не выполняются.
	defer pool.Close()

	log.Println("Connected to PostgreSQL")

	// Создаём репозиторий и передаём ему общий пул.
	// Репозиторий отвечает за взаимодействие с PostgreSQL.
	games := repository.NewGameRepository(pool)

	// Создаём HTTP-обработчик и внедряем в него репозиторий.
	// Обработчик отвечает за HTTP-запросы и ответы.
	handler := httpapi.NewHandler(games)

	// Запускаем HTTP-сервер с маршрутизатором приложения.
	// Вся регистрация маршрутов находится в пакете httpapi.
	log.Println("Server started on http://127.0.0.1:8000")

	if err := http.ListenAndServe(
		"127.0.0.1:8000",
		handler.Routes(),
	); err != nil {
		log.Fatal("HTTP server stopped: ", err)
	}
}
