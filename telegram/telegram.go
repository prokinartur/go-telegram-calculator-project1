package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// --- СТРУКТУРЫ КЛИЕНТА ---

// Client: Это мой "пульт управления" или "звонилка" для Telegram API.
type Client struct {
	botURL     string       // Базовый адрес API (куда я звоню)
	httpClient *http.Client // Инструмент для отправки HTTP-запросов
}

// --- СТРУКТУРЫ API (ВХОДЯЩИЕ ДАННЫЕ) ---

// UpdatesResponse: Обертка для получения обновлений.
type UpdatesResponse struct {
	Ok     bool     `json:"ok"`
	Result []Update `json:"result"` // Здесь лежат сами сообщения (Update)
}

// Update: Моя основная структура входящих данных.
// ✅ ОБНОВЛЕНО: Теперь включает CallbackQuery для Inline-кнопок
type Update struct {
	ID            int            `json:"update_id"`
	Message       *Message       `json:"message"`        // Если это обычное текстовое сообщение
	CallbackQuery *CallbackQuery `json:"callback_query"` // Если это нажатие на Inline-кнопку
}

// CallbackQuery: Что происходит, когда пользователь нажимает на Inline-кнопку.
type CallbackQuery struct {
	ID      string   `json:"id"`
	Data    string   `json:"data"`    // Сама команда, которую я запрограммировал (например, /start_inline)
	Message *Message `json:"message"` // Сообщение, под которым нажали на кнопку
}

// Message: Структура, которая хранит текст и информацию о чате.
type Message struct {
	Chat Chat   `json:"chat"` // Информация о чате
	Text string `json:"text"` // Текст сообщения от пользователя
}

// Chat: Информация о том, кто отправил сообщение.
type Chat struct {
	ID int64 `json:"id"` // Уникальный ID чата (кто мне пишет)
}

// --- СТРУКТУРЫ КЛАВИАТУР (ИСХОДЯЩИЕ ДАННЫЕ) ---

// ReplyKeyboardMarkup: Моя большая клавиатура ввода (прикреплена внизу).
type ReplyKeyboardMarkup struct {
	Keyboard        [][]KeyboardButton `json:"keyboard"`
	ResizeKeyboard  bool               `json:"resize_keyboard"`
	OneTimeKeyboard bool               `json:"one_time_keyboard"`
}

// KeyboardButton: Отдельная кнопка на ReplyKeyboardMarkup.
type KeyboardButton struct {
	Text string `json:"text"` // Текст на кнопке
}

// ReplyKeyboardRemove: Моя команда для удаления Reply-клавиатуры.
// Использую для showPrice и showContacts, чтобы убрать кнопки.
type ReplyKeyboardRemove struct {
	RemoveKeyboard bool `json:"remove_keyboard"`
}

// InlineKeyboardButton: Моя маленькая, плавающая кнопка.
// Она отправляет CallbackData, а не текст.
type InlineKeyboardButton struct {
	Text         string `json:"text"`                    // Текст на кнопке
	CallbackData string `json:"callback_data,omitempty"` // Что я получу обратно (команда)
}

// InlineKeyboardMarkup: Контейнер для моих плавающих Inline-кнопок.
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

// --- ФУНКЦИИ КЛИЕНТА ---

// NewClient: Создает новый экземпляр Client (Пульт).
func NewClient(token string) *Client {
	botURL := "https://api.telegram.org/bot" + token
	httpClient := &http.Client{}

	return &Client{
		botURL:     botURL,
		httpClient: httpClient,
	}
}

// SendMessageRequest: Структура данных, которую я отправляю в Telegram для сообщения.
type SendMessageRequest struct {
	ChatID      int64       `json:"chat_id"`
	Text        string      `json:"text"`
	ReplyMarkup interface{} `json:"reply_markup,omitempty"` // Здесь лежат мои кнопки
}

// GetUpdates: Запрашивает у Telegram новые сообщения (Update) с указанного offset.
func (c *Client) GetUpdates(offset int) ([]Update, error) {
	url := fmt.Sprintf("%s/getUpdates?offset=%d", c.botURL, offset)
	resp, err := c.httpClient.Get(url)

	if err != nil {
		fmt.Println("ошибка при отправке запроса:", err)
		return nil, err
	}
	defer resp.Body.Close()

	updates := UpdatesResponse{}
	if err := json.NewDecoder(resp.Body).Decode(&updates); err != nil {
		fmt.Println("ошибка при декодировании JSON:", err)
		return nil, err
	}

	if !updates.Ok {
		return nil, fmt.Errorf("ошибка Telegram API: Ok = false")
	}

	return updates.Result, nil
}

// SendMessage: Моя основная функция для отправки текста и кнопок пользователю.
func (c *Client) SendMessage(chatID int64, text string, markup interface{}) error {

	// 1. Создаю запрос
	reqBody := SendMessageRequest{
		ChatID: chatID,
		Text:   text,
	}

	// 2. Добавляю кнопки (если markup не nil)
	if markup != nil {
		reqBody.ReplyMarkup = markup
	}

	// 3. Конвертирую запрос в JSON
	body, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	// 4. Звонок (Использую POST!)
	url := fmt.Sprintf("%s/sendMessage", c.botURL)
	resp, err := c.httpClient.Post(url, "application/json", bytes.NewBuffer(body))

	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("ошибка Telegram API: статус %d", resp.StatusCode)
	}

	return nil
}

// AnswerCallbackQueryRequest: Структура, которую я отправляю, чтобы убрать "часики" с Inline-кнопки.
type AnswerCallbackQueryRequest struct {
	CallbackQueryID string `json:"callback_query_id"`
	Text            string `json:"text"`
	ShowAlert       bool   `json:"show_alert"`
}

// AnswerCallbackQuery: Моя функция для закрытия "часиков" после нажатия Inline-кнопки.
func (c *Client) AnswerCallbackQuery(callbackQueryID string, text string, showAlert bool) error {
	reqBody := AnswerCallbackQueryRequest{
		CallbackQueryID: callbackQueryID,
		Text:            text,
		ShowAlert:       showAlert,
	}

	body, err := json.Marshal(reqBody)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("%s/answerCallbackQuery", c.botURL)
	resp, err := c.httpClient.Post(url, "application/json", bytes.NewBuffer(body))

	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		return fmt.Errorf("ошибка Telegram API при ответе на Callback: статус %d", resp.StatusCode)
	}

	return nil
}
