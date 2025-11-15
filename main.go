package main

import (
	"database/sql"
	"log"
	"os"
	"time"

	// Это мои два основных внутренних модуля, которые я использую
	"go-telegram-template/processor"
	"go-telegram-template/telegram"

	"github.com/joho/godotenv"
)

// main: Это главная функция, которая запускает моего бота.
func main() {
	// 1. Загрузка секретов (Пароли, Токены)
	// Я загружаю файл .env, чтобы получить токен Telegram и пароль от БД.
	err := godotenv.Load()
	if err != nil {
		log.Fatalf("ошибка загрузки файла .env: %s", err)
	}

	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		log.Fatalf("BOT_TOKEN не установлен в .env")
	}

	// Я ЧИТАЮ СТРОКУ ПОДКЛЮЧЕНИЯ ИЗ .env (ЭТО БЕЗОПАСНО!)
	connStr := os.Getenv("DB_CONN_STRING")
	if connStr == "" {
		log.Fatalf("DB_CONN_STRING не установлен в .env")
	}

	// 2. 🟢 ПОДКЛЮЧЕНИЕ К БАЗЕ ДАННЫХ
	// Я открываю соединение с PostgreSQL. Переменная db — это мое активное подключение.
	db, err := sql.Open("postgres", connStr)

	// 🛑 Если тут ошибка, я немедленно выхожу (КОРРЕКТНОЕ ОБРАБОТКА ОШИБКИ)
	if err != nil {
		log.Fatalf("Ошибка открытия соединения с БД: %v", err)
	}

	// Я ОБЯЗАТЕЛЬНО закрываю соединение, когда программа завершается.
	defer db.Close()

	// Проверка работоспособности соединения
	if err = db.Ping(); err != nil {
		log.Fatalf("Не удалось установить соединение с БД: %v", err)
	}
	log.Println("Успешное подключение к PostgreSQL!")

	// 3. Создаем Пульт и Роутер
	client := telegram.NewClient(token) // Создаю пульт (Client) для общения с Telegram.

	// Создаю свой роутер (Processor) и передаю ему пульт и подключение к БД.
	processor := processor.NewProcessor(client, db)

	log.Println("Starting bot polling (7-Step Calculator)...")

	// 4. Вечный Цикл (Polling)
	// Здесь я постоянно спрашиваю Telegram: "Есть ли новые сообщения?"
	offset := 0 // С какой отметки я начинаю читать сообщения

	for { // Бесконечный цикл
		updates, err := client.GetUpdates(offset) // Запрашиваю новые сообщения

		if err != nil {
			log.Printf("ошибка получения обновлений: %s", err)
			time.Sleep(1 * time.Second)
			continue
		}

		if len(updates) > 0 {
			// Если пришли новые сообщения:
			// Передаю каждое сообщение Роутеру для обработки
			for _, update := range updates {
				processor.ProcessUpdate(&update) // Отправляю сообщение в processor.go
			}

			// Обновляю offset (Память), чтобы в следующий раз начать читать с последнего сообщения
			offset = updates[len(updates)-1].ID + 1
		}

		// Пауза, чтобы не перегружать Telegram частыми запросами
		time.Sleep(500 * time.Millisecond)
	}
}
