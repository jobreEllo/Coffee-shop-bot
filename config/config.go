package config

import (
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	BotToken string
	AdminIDs map[int64]bool
}

// Load читает .env файл и возвращает заполненный конфиг
func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️ Файл .env не найден. Чтение переменных из системного окружения.")
	}

	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		log.Fatal("❌ BOT_TOKEN не задан в окружении")
	}

	adminIDsRaw := os.Getenv("ADMIN_IDS")
	adminIDs := make(map[int64]bool)

	if adminIDsRaw != "" {
		ids := strings.Split(adminIDsRaw, ",")
		for _, idStr := range ids {
			id, err := strconv.ParseInt(idStr, 10, 64)
			if err != nil {
				log.Printf("⚠️ Ошибка парсинга ID админа '%s': %v\n", idStr, err)
				continue
			}
			adminIDs[id] = true
		}
	}

	if len(adminIDs) == 0 {
		log.Println("⚠️ Внимание: Список ADMIN_IDS пуст. Никто не сможет начислять баллы.")
	}

	return &Config{
		BotToken: token,
		AdminIDs: adminIDs,
	}
}
