package database

import (
	"database/sql"
	"errors"
	"log"

	_ "modernc.org/sqlite"
)

type User struct {
	ID         int
	TelegramID int64
	Phone      string
	Points     int
	CreatedAt  string
}

type DB struct {
	conn *sql.DB
}

// Init подключается к SQLite и создает таблицы, если их нет
func Init(dsn string) (*DB, error) {
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	if err := conn.Ping(); err != nil {
		return nil, err
	}

	query := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		telegram_id BIGINT UNIQUE NOT NULL,
		phone TEXT UNIQUE NOT NULL,
		points INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	`
	if _, err := conn.Exec(query); err != nil {
		return nil, err
	}

	log.Println("✅ База данных успешно инициализирована")
	return &DB{conn: conn}, nil
}

// Close корректно закрывает соединение с БД
func (db *DB) Close() error {
	log.Println("Остановка БД...")
	return db.conn.Close()
}

func (db *DB) CreateUser(tgID int64, phone string) error {
	query := `INSERT INTO users (telegram_id, phone, points) VALUES (?, ?, 0)`
	_, err := db.conn.Exec(query, tgID, phone)
	return err
}

func (db *DB) GetUserByTgID(tgID int64) (*User, error) {
	return db.getUser(`SELECT id, telegram_id, phone, points, created_at FROM users WHERE telegram_id = ?`, tgID)
}

func (db *DB) GetUserByPhone(phone string) (*User, error) {
	return db.getUser(`SELECT id, telegram_id, phone, points, created_at FROM users WHERE phone = ?`, phone)
}

func (db *DB) getUser(query string, arg interface{}) (*User, error) {
	row := db.conn.QueryRow(query, arg)
	var u User
	err := row.Scan(&u.ID, &u.TelegramID, &u.Phone, &u.Points, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil // Пользователь не найден, не считаем это критической ошибкой
		}
		return nil, err
	}
	return &u, nil
}

// UpdatePoints изменяет баланс через транзакцию для предотвращения гонки данных
func (db *DB) UpdatePoints(phone string, amount int) (*User, error) {
	tx, err := db.conn.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() // Откатится, если не был вызван Commit()

	var currentPoints, id int
	var tgID int64

	err = tx.QueryRow(`SELECT id, telegram_id, points FROM users WHERE phone = ?`, phone).Scan(&id, &tgID, &currentPoints)
	if err != nil {
		return nil, err
	}

	if currentPoints+amount < 0 {
		return nil, errors.New("недостаточно баллов для списания")
	}

	_, err = tx.Exec(`UPDATE users SET points = points + ? WHERE id = ?`, amount, id)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return db.GetUserByPhone(phone)
}
