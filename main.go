package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

// Структуры для парсинга JSON от API. Rates - карта курсов валют
type ExchangeRates struct {
	Rates map[string]float64 `json:"rates"`
	Base  string             `json:"base"`
	Date  string             `json:"date"`
}

type BotConfig struct {
	TelegramToken string
}

var (
	bot         *tgbotapi.BotAPI
	chatIDs     = make(map[int64]bool)
	apiURL      = "https://api.exchangerate-api.com/v4/latest/RUB"
	currencyMap = map[string]string{
		"USD": "🇺🇸 Доллар США",
		"EUR": "🇪🇺 Евро",
		"KRW": "🇰🇷 Корейская вона",
	}
)

func main() {
	config := BotConfig{
		TelegramToken: "8456502671:AAFc0rU1KoCOCdXghkeczPQd7gK9y26sDPA",
	}

	var err error
	bot, err = tgbotapi.NewBotAPI(config.TelegramToken)
	if err != nil {
		log.Panic(err)
	}

	bot.Debug = true
	log.Printf("Authorized on account %s", bot.Self.UserName)

	// Запускаем горутину для ежедневных уведомлений
	go startDailyNotifications()

	// Настраиваем обновления
	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)

	// Обрабатываем входящие сообщения
	for update := range updates {
		if update.Message == nil {
			continue
		}

		chatID := update.Message.Chat.ID

		// Сохраняем chatID для рассылки
		chatIDs[chatID] = true

		if update.Message.IsCommand() {
			switch update.Message.Command() {
			case "start":
				sendWelcomeMessage(chatID)
			case "rates":
				sendCurrentRates(chatID)
			case "help":
				sendHelpMessage(chatID)
			default:
				sendUnknownCommand(chatID)
			}
		} else {
			sendHelpMessage(chatID)
		}
	}
}

// Приветственное сообщение
func sendWelcomeMessage(chatID int64) {
	msg := tgbotapi.NewMessage(chatID,
		`🤖 Добро пожаловать в бот курсов валют!

Я буду отправлять вам ежедневные обновления курсов валют в 20:00, а также вы можете запросить текущие курсы в любое время.

Доступные команды:
/rates - получить текущие курсы валют
/help - показать справку

Отслеживаемые валюты:
🇺🇸 Доллар США (USD)
🇪🇺 Евро (EUR) 
🇰🇷 Корейская вона (KRW)`)

	bot.Send(msg)
}

// Отправка текущих курсов
func sendCurrentRates(chatID int64) {
	rates, err := getExchangeRates()
	if err != nil {
		msg := tgbotapi.NewMessage(chatID, "❌ Не удалось получить курсы валют. Попробуйте позже.")
		bot.Send(msg)
		return
	}

	message := "💱 *Текущие курсы валют:*\n\n"

	// USD к RUB (1 USD в RUB)
	if usdRate, exists := rates.Rates["USD"]; exists {
		message += fmt.Sprintf("%s: *%.4f RUB*\n", currencyMap["USD"], 1/usdRate)
	}

	// EUR к RUB (1 EUR в RUB)
	if eurRate, exists := rates.Rates["EUR"]; exists {
		message += fmt.Sprintf("%s: *%.4f RUB*\n", currencyMap["EUR"], 1/eurRate)
	}

	// RUB к KRW (1 KRW в RUB)
	if krwRate, exists := rates.Rates["KRW"]; exists {
		message += fmt.Sprintf("%s: *%.6f KRW*\n", currencyMap["KRW"], 1/krwRate)
	}

	message += fmt.Sprintf("\n📅 Данные на: %s", rates.Date)

	msg := tgbotapi.NewMessage(chatID, message)
	msg.ParseMode = "Markdown"
	bot.Send(msg)
}

// Отправка справки
func sendHelpMessage(chatID int64) {
	msg := tgbotapi.NewMessage(chatID,
		`📖 *Справка по командам:*

/start - начать работу с ботом
/rates - получить текущие курсы валют
/help - показать эту справку

Бот автоматически отправляет ежедневные обновления в 20:00.`)

	msg.ParseMode = "Markdown"
	bot.Send(msg)
}

// Отправка сообщения о неизвестной команде
func sendUnknownCommand(chatID int64) {
	msg := tgbotapi.NewMessage(chatID, "❌ Неизвестная команда. Используйте /help для просмотра доступных команд.")
	bot.Send(msg)
}

// Получение курсов валют от API
func getExchangeRates() (*ExchangeRates, error) {
	resp, err := http.Get(apiURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var rates ExchangeRates
	err = json.NewDecoder(resp.Body).Decode(&rates)
	if err != nil {
		return nil, err
	}

	return &rates, nil
}

// Запуск ежедневных уведомлений
func startDailyNotifications() {
	for {
		now := time.Now()

		// Вычисляем время до следующей 20:00
		next := time.Date(now.Year(), now.Month(), now.Day(), 20, 0, 0, 0, now.Location())
		if now.After(next) {
			next = next.Add(24 * time.Hour)
		}

		duration := next.Sub(now)

		// Ждем до 20:00
		time.Sleep(duration)

		// Отправляем уведомления всем пользователям
		sendDailyRatesToAll()

		// Ждем 24 часа перед следующей отправкой
		time.Sleep(24 * time.Hour)
	}
}

// Отправка ежедневных курсов всем пользователям
func sendDailyRatesToAll() {
	rates, err := getExchangeRates()
	if err != nil {
		log.Printf("Ошибка при получении курсов для рассылки: %v", err)
		return
	}

	message := "🌅 *Ежедневное обновление курсов валют:*\n\n"

	if usdRate, exists := rates.Rates["USD"]; exists {
		message += fmt.Sprintf("%s: *%.4f RUB*\n", currencyMap["USD"], 1/usdRate)
	}

	if eurRate, exists := rates.Rates["EUR"]; exists {
		message += fmt.Sprintf("%s: *%.4f RUB*\n", currencyMap["EUR"], 1/eurRate)
	}

	if krwRate, exists := rates.Rates["KRW"]; exists {
		message += fmt.Sprintf("%s: *%.6f KRW*\n", currencyMap["KRW"], 1/krwRate)
	}

	message += fmt.Sprintf("\n📅 Данные на: %s", rates.Date)

	// Отправляем сообщение всем зарегистрированным пользователям
	for chatID := range chatIDs {
		msg := tgbotapi.NewMessage(chatID, message)
		msg.ParseMode = "Markdown"
		bot.Send(msg)

		// Небольшая задержка чтобы не превысить лимиты Telegram
		time.Sleep(100 * time.Millisecond)
	}

	log.Printf("Ежедневные курсы отправлены %d пользователям", len(chatIDs))
}
