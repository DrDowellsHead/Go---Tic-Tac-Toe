
-- Создаём таблицу зарегистрированных пользователей.
-- IF NOT EXISTS предотвращает ошибку, если таблица уже существует.
CREATE TABLE IF NOT EXISTS users (
    -- Каждый пользователь получает UUID, который генерирует PostgreSQL.
    -- PRIMARY KEY запрещает NULL и повторение идентификаторов.
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- Храним логин пользователя.
    -- NOT NULL запрещает отсутствие значения.
    login TEXT NOT NULL,

    -- Сохраняем хеш пароля, а не исходный пароль.
    -- Проверка запрещает записывать пустую строку вместо хеша.
    password_hash TEXT NOT NULL,

    -- PostgreSQL автоматически проставляет дату создания записи.
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Дату обновления будем изменять явно при изменении пользователя.
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- Ограничиваем длину логина от 3 до 64 символов.
    CONSTRAINT users_login_length_check
        CHECK (char_length(login) BETWEEN 3 AND 64),

    -- Запрещаем пробелы по краям логина.
    CONSTRAINT users_login_trim_check
        CHECK (login = btrim(login)),

    -- Запрещаем пустой хеш пароля.
    CONSTRAINT users_password_hash_check
        CHECK (password_hash <> '')
);

-- Создаём уникальный индекс для поиска пользователя по логину.
--
-- lower(login) приводит логин к нижнему регистру при сравнении.
-- Поэтому Ivan и ivan не смогут принадлежать двум разным пользователям.
CREATE UNIQUE INDEX IF NOT EXISTS users_login_lower_unique
    ON users (lower(login));
