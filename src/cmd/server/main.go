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
	"github.com/DrDowellsHead/Go---Tic-Tac-Toe/internal/service"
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

	// Создаём репозиторий игр с общим пулом PostgreSQL.
	games := repository.NewGameRepository(pool)

	// Создаём репозиторий пользователей.
	//
	// Оба репозитория получают указатель на один пул соединений.
	// Каждый репозиторий самостоятельно выполняет свои SQL-запросы.
	users := repository.NewUserRepository(pool)

	// Создаём сервис пользователей.
	//
	// UserService получает готовый репозиторий через интерфейс
	// userStore, которому UserRepository удовлетворяет автоматически.
	userService := service.NewUserService(users)

	// Создаём сервис авторизации.
	//
	// AuthService использует UserService для регистрации
	// и проверки учётных данных пользователей.
	authService := service.NewAuthService(userService)

	// Передаём игровые и авторизационные зависимости HTTP-слою.
	//
	// HTTP-обработчик не создаёт репозитории и сервисы сам.
	handler := httpapi.NewHandler(games, authService)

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
