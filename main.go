package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"coffee_bot/bot"
	"coffee_bot/config"
	"coffee_bot/database"

	tele "gopkg.in/telebot.v3"
)

func main() {
	// Инициализация конфигурации
	cfg := config.Load()

	// Подключение к БД
	db, err := database.Init("./coffee.db")
	if err != nil {
		log.Fatalf("Ошибка подключения к БД: %v", err)
	}
	// Отложенное корректное закрытие БД при падении panic (для Graceful Shutdown)
	defer db.Close()

	// Настройка Telebot
	pref := tele.Settings{
		Token:  cfg.BotToken,
		Poller: &tele.LongPoller{Timeout: 10 * time.Second},
	}

	tb, err := tele.NewBot(pref)
	if err != nil {
		log.Fatalf("Ошибка создания бота: %v", err)
	}

	// Создаем экземпляр нашего бота со всеми хэндлерами
	_ = bot.New(tb, db, cfg)

	// Graceful Shutdown (Безопасное выключение)
	go func() {
		log.Println("🚀 Бот успешно запущен!")
		tb.Start()
	}()

	// Ждем сигнал от ОС (Ctrl+C или systemctl stop)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Println("\nПолучен сигнал остановки. Начинаем Graceful Shutdown...")

	// Корректно завершаем лонгполлинг телеграма
	tb.Stop()
	// БД закроется благодаря defer db.Close() при выходе из main

	log.Println("✅ Бот безопасно выключен.")
}
