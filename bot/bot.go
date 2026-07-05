package bot

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"coffee_bot/config"
	"coffee_bot/database"

	tele "gopkg.in/telebot.v3"
)

// AdminState используется для FSM баристы
type AdminState struct {
	Phone  string
	Action string // "add" или "sub"
}

type Bot struct {
	*tele.Bot
	db           *database.DB
	cfg          *config.Config
	adminStates  map[int64]*AdminState
	stateMutex   sync.RWMutex
	aboutPhotoID string // Кэш ID картинки "О нас"
}

// Клавиатуры
var (
	userMenu    = &tele.ReplyMarkup{ResizeKeyboard: true}
	btnPoints   = userMenu.Text("☕ Мои баллы")
	btnAbout    = userMenu.Text("ℹ️ О нас")
	btnContacts = userMenu.Text("📍 Контакты")

	// Отдельное меню для администраторов (с кнопкой поиска)
	adminMainMenu   = &tele.ReplyMarkup{ResizeKeyboard: true}
	btnSearchClient = adminMainMenu.Text("🔍 Найти клиента")

	contactMenu    = &tele.ReplyMarkup{ResizeKeyboard: true}
	btnSendContact = contactMenu.Contact("📱 Отправить номер телефона")

	adminMenu = &tele.ReplyMarkup{}
)

func New(b *tele.Bot, db *database.DB, cfg *config.Config) *Bot {
	userMenu.Reply(
		userMenu.Row(btnPoints),
		userMenu.Row(btnAbout, btnContacts),
	)

	// Собираем меню админа (те же кнопки + поиск сверху)
	adminMainMenu.Reply(
		adminMainMenu.Row(btnSearchClient),
		adminMainMenu.Row(btnPoints),
		adminMainMenu.Row(btnAbout, btnContacts),
	)

	contactMenu.Reply(contactMenu.Row(btnSendContact))

	bot := &Bot{
		Bot:         b,
		db:          db,
		cfg:         cfg,
		adminStates: make(map[int64]*AdminState),
	}

	bot.setupHandlers()
	return bot
}

func (b *Bot) setupHandlers() {
	b.Handle("/start", b.handleStart)
	b.Handle(tele.OnContact, b.handleContact)
	b.Handle(&btnPoints, b.handleMyPoints)
	b.Handle(&btnAbout, b.handleAbout)
	b.Handle(&btnContacts, b.handleContacts)

	// Обработчик админской кнопки
	b.Handle(&btnSearchClient, b.handleSearchPrompt)

	// Обработка текстовых сообщений (поиск телефона или ввод баллов баристой)
	b.Handle(tele.OnText, b.handleText)

	// Inline коллбэки для баристы
	b.Handle("\fadd_points", b.handleInlineAddPoints)
	b.Handle("\fsub_points", b.handleInlineSubPoints)
}

// getMenu возвращает нужную клавиатуру в зависимости от прав пользователя
func (b *Bot) getMenu(userID int64) *tele.ReplyMarkup {
	if b.cfg.AdminIDs[userID] {
		return adminMainMenu
	}
	return userMenu
}

func (b *Bot) handleStart(c tele.Context) error {
	user, err := b.db.GetUserByTgID(c.Sender().ID)
	if err != nil {
		log.Printf("Ошибка БД при /start: %v", err)
		return c.Send("❌ Произошла ошибка. Попробуйте позже.")
	}

	if user != nil {
		return c.Send(fmt.Sprintf("С возвращением! Ваш баланс: %d баллов.", user.Points), b.getMenu(c.Sender().ID))
	}

	return c.Send("👋 Добро пожаловать в нашу кофейню!\nДля регистрации и получения бонусных баллов, пожалуйста, поделитесь вашим номером телефона, нажав на кнопку ниже.", contactMenu)
}

func (b *Bot) handleContact(c tele.Context) error {
	contact := c.Message().Contact

	// ЗАЩИТА ОТ ФРОДА: Проверяем, что ID контакта совпадает с ID отправителя
	if contact.UserID != c.Sender().ID {
		log.Printf("ФРОД: Юзер %d попытался отправить чужой контакт", c.Sender().ID)
		return c.Send("❌ Вы не можете использовать чужой номер телефона. Пожалуйста, отправьте свой контакт через кнопку.")
	}

	phone := normalizePhone(contact.PhoneNumber)

	err := b.db.CreateUser(c.Sender().ID, phone)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return c.Send("✅ Ваш номер уже зарегистрирован в системе!", b.getMenu(c.Sender().ID))
		}
		log.Printf("Ошибка создания пользователя: %v", err)
		return c.Send("❌ Ошибка при регистрации. Попробуйте позже.")
	}

	log.Printf("Новый клиент зарегистрирован: %s (ID: %d)", phone, c.Sender().ID)
	return c.Send("🎉 Вы успешно зарегистрированы! Теперь вы можете копить баллы.", b.getMenu(c.Sender().ID))
}

func (b *Bot) handleMyPoints(c tele.Context) error {
	user, err := b.db.GetUserByTgID(c.Sender().ID)
	if err != nil || user == nil {
		return c.Send("Сначала нужно зарегистрироваться /start", tele.RemoveKeyboard)
	}
	return c.Send(fmt.Sprintf("☕ Ваш текущий баланс: *%d баллов*\n\n1 балл = 1 рубль.", user.Points), tele.ModeMarkdown)
}

func (b *Bot) handleAbout(c tele.Context) error {
	caption := "🏪 Мы - лучшая кофейня на районе!\nВарим с любовью, используем только спешелти зерно."

	// Кэширование file_id
	if b.aboutPhotoID != "" {
		photo := &tele.Photo{File: tele.File{FileID: b.aboutPhotoID}, Caption: caption}
		return c.Send(photo)
	}

	if _, err := os.Stat("demo_about.jpg"); os.IsNotExist(err) {
		return c.Send(caption)
	}

	photo := &tele.Photo{File: tele.FromDisk("demo_about.jpg"), Caption: caption}
	msg, err := b.Send(c.Recipient(), photo)
	if err == nil && msg.Photo != nil {
		b.aboutPhotoID = msg.Photo.FileID
		log.Println("✅ File ID для картинки 'О нас' успешно закэширован")
	}
	return err
}

func (b *Bot) handleContacts(c tele.Context) error {
	return c.Send("📍 *Наш адрес:*\nул. Пушкина, д. Колотушкина\n\n⏰ *Время работы:*\nПн-Вс: 08:00 - 22:00", tele.ModeMarkdown)
}

// handleSearchPrompt подсказывает админу, что делать дальше
func (b *Bot) handleSearchPrompt(c tele.Context) error {
	if !b.cfg.AdminIDs[c.Sender().ID] {
		return nil // Игнорируем нажатие, если это не админ
	}
	b.clearAdminState(c.Sender().ID)
	return c.Send("👨‍🍳 Отправьте номер телефона клиента в этот чат (например: 89991234567)")
}

// handleText обрабатывает логику Баристы (Поиск клиента и FSM)
func (b *Bot) handleText(c tele.Context) error {
	if !b.cfg.AdminIDs[c.Sender().ID] {
		return c.Send("Я не понимаю эту команду. Воспользуйтесь меню кнопок.")
	}

	text := strings.TrimSpace(c.Text())
	adminID := c.Sender().ID

	b.stateMutex.RLock()
	state, exists := b.adminStates[adminID]
	b.stateMutex.RUnlock()

	if exists {
		return b.processTransaction(c, state, text)
	}

	phone := normalizePhone(text)
	if len(phone) < 10 {
		return c.Send("❌ Неверный формат телефона.")
	}

	client, err := b.db.GetUserByPhone(phone)
	if err != nil {
		return c.Send("❌ Ошибка при поиске в БД.")
	}
	if client == nil {
		return c.Send(fmt.Sprintf("❌ Клиент с номером +%s не найден.", phone))
	}

	btnAdd := adminMenu.Data("➕ Начислить", "add_points", client.Phone)
	btnSub := adminMenu.Data("➖ Списать", "sub_points", client.Phone)
	menu := &tele.ReplyMarkup{}
	menu.Inline(menu.Row(btnAdd, btnSub))

	return c.Send(fmt.Sprintf("👤 Клиент: +%s\n☕ Баланс: %d баллов", client.Phone, client.Points), menu)
}

func (b *Bot) handleInlineAddPoints(c tele.Context) error {
	phone := c.Data()
	b.setAdminState(c.Sender().ID, phone, "add")

	c.Edit(c.Message().Text, &tele.ReplyMarkup{})
	return c.Send(fmt.Sprintf("Введите сумму для НАЧИСЛЕНИЯ клиенту +%s:", phone))
}

func (b *Bot) handleInlineSubPoints(c tele.Context) error {
	phone := c.Data()
	b.setAdminState(c.Sender().ID, phone, "sub")

	c.Edit(c.Message().Text, &tele.ReplyMarkup{})
	return c.Send(fmt.Sprintf("Введите сумму для СПИСАНИЯ у клиента +%s:", phone))
}

func (b *Bot) processTransaction(c tele.Context, state *AdminState, amountStr string) error {
	b.clearAdminState(c.Sender().ID)

	amount, err := strconv.Atoi(amountStr)
	if err != nil || amount <= 0 {
		return c.Send("❌ Ошибка: Введите корректное положительное число.")
	}

	txAmount := amount
	if state.Action == "sub" {
		txAmount = -amount
	}

	updatedUser, err := b.db.UpdatePoints(state.Phone, txAmount)
	if err != nil {
		log.Printf("Ошибка транзакции баристы %d: %v", c.Sender().ID, err)
		return c.Send(fmt.Sprintf("❌ Ошибка: %v", err))
	}

	actionTxt := "начислено"
	if state.Action == "sub" {
		actionTxt = "списано"
	}
	c.Send(fmt.Sprintf("✅ Успешно %s %d баллов.\nТекущий баланс клиента: %d", actionTxt, amount, updatedUser.Points))

	userMsg := fmt.Sprintf("🎉 Вам начислено %d баллов! Текущий баланс: %d", amount, updatedUser.Points)
	if state.Action == "sub" {
		userMsg = fmt.Sprintf("☕ Списано %d баллов. Текущий баланс: %d", amount, updatedUser.Points)
	}

	_, err = b.Send(&tele.User{ID: updatedUser.TelegramID}, userMsg)
	if err != nil {
		log.Printf("Не удалось отправить уведомление клиенту %d: %v", updatedUser.TelegramID, err)
	}

	log.Printf("ТРАНЗАКЦИЯ: Админ %d %s %d баллов клиенту %s. Новый баланс: %d", c.Sender().ID, actionTxt, amount, state.Phone, updatedUser.Points)
	return nil
}

func (b *Bot) setAdminState(adminID int64, phone, action string) {
	b.stateMutex.Lock()
	defer b.stateMutex.Unlock()
	b.adminStates[adminID] = &AdminState{Phone: phone, Action: action}
}

func (b *Bot) clearAdminState(adminID int64) {
	b.stateMutex.Lock()
	defer b.stateMutex.Unlock()
	delete(b.adminStates, adminID)
}

func normalizePhone(phone string) string {
	var digits []rune
	for _, r := range phone {
		if unicode.IsDigit(r) {
			digits = append(digits, r)
		}
	}
	res := string(digits)

	if len(res) == 11 && res[0] == '8' {
		res = "7" + res[1:]
	} else if len(res) == 10 {
		res = "7" + res
	}
	return res
}
