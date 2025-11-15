package processor

import (
	"database/sql"
	"fmt"
	"log"
	"strconv"
	"strings"

	"go-telegram-template/telegram"

	_ "github.com/lib/pq"
)

// --- СТРУКТУРЫ (Память ТЗ) ---

// UserCalculation: Структура, которая хранит все ответы одного пользователя.
// Она сохраняется в PostgreSQL.
type UserCalculation struct {
	CurrentStep int // Мой текущий шаг в калькуляторе (от 1 до 7)

	ClientType  string // Ответ на Шаг 1 (ИП/ООО)
	SNO         string // Ответ на Шаг 2 (УСН/ОСНО/Патент)
	NDS_USN     string // Ответ на Шаг 3
	Marketplace string // Ответ на Шаг 4
	Accounts    string // Ответ на Шаг 5
	KKT         string // Ответ на Шаг 6
	Employees   int    // Ответ на Шаг 7
}

// Processor: Мой роутер. Главная структура, которая управляет ботом.
type Processor struct {
	client *telegram.Client // Сюда я отправляю сообщения (Пульт от Telegram)
	db     *sql.DB          // Сюда я сохраняю и читаю данные (Моя база данных)
}

// NewProcessor: Это "завод", который создает и настраивает мой роутер.
// Он принимает пульт Telegram и подключение к базе данных.
func NewProcessor(client *telegram.Client, db *sql.DB) *Processor {
	return &Processor{
		client: client,
		db:     db,
	}
}

// --- SQL МЕТОДЫ (Чтение, Запись, Сброс) ---

// getUserState: Моя функция для чтения состояния пользователя из БД.
// Она проверяет, есть ли пользователь в таблице calculator_state.
func (p *Processor) getUserState(chatID int64) (*UserCalculation, bool, error) {
	query := `SELECT current_step, client_type, sno, nds_usn, marketplace, accounts, kkt, employees
	          FROM calculator_state WHERE chat_id = $1`

	row := p.db.QueryRow(query, chatID)
	user := &UserCalculation{}

	err := row.Scan(&user.CurrentStep, &user.ClientType, &user.SNO, &user.NDS_USN,
		&user.Marketplace, &user.Accounts, &user.KKT, &user.Employees)

	if err == sql.ErrNoRows {
		// Пользователя нет, но это не ошибка
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return user, true, nil
}

// createDefaultState: Создает новую пустую строку в БД для нового пользователя.
func (p *Processor) createDefaultState(chatID int64) error {
	query := `INSERT INTO calculator_state (chat_id, current_step) VALUES ($1, 1) 
	          ON CONFLICT (chat_id) DO NOTHING`
	_, err := p.db.Exec(query, chatID)
	return err
}

// saveUserState: Обновляет все данные пользователя в БД после каждого шага.
func (p *Processor) saveUserState(chatID int64, user *UserCalculation) error {
	query := `UPDATE calculator_state SET
	          current_step = $2, client_type = $3, sno = $4, nds_usn = $5, marketplace = $6, 
	          accounts = $7, kkt = $8, employees = $9
	          WHERE chat_id = $1`

	_, err := p.db.Exec(query, chatID, user.CurrentStep, user.ClientType, user.SNO,
		user.NDS_USN, user.Marketplace, user.Accounts, user.KKT, user.Employees)
	return err
}

// resetUserState: Сбрасывает состояние пользователя на начальное (Шаг 1, все поля пустые).
// Используется для /start и после завершения расчета.
func (p *Processor) resetUserState(chatID int64) error {
	query := `UPDATE calculator_state SET
	          current_step = 1, client_type = '', sno = '', nds_usn = '', marketplace = '', 
	          accounts = '', kkt = '', employees = 0
	          WHERE chat_id = $1`
	_, err := p.db.Exec(query, chatID)
	return err
}

// --- ОСНОВНОЙ РОУТЕР И ЛОГИКА ---

// processCallbackQuery: Обрабатывает нажатия на Inline-кнопки (те, что плавают под сообщением).
func (p *Processor) processCallbackQuery(query *telegram.CallbackQuery) {
	if query == nil {
		return
	}

	chatID := query.Message.Chat.ID
	data := query.Data

	switch data {
	case "/start_inline":
		p.startNewCalculation(chatID) // Начать заново
	case "/price_inline":
		p.showPrice(chatID) // Показать прайс
	case "/contacts_inline":
		p.showContacts(chatID) // Показать контакты
	default:
		p.sendMessage(chatID, "Команда не распознана.", nil)
	}

	// Закрываю "часики" на кнопке, чтобы пользователь мог нажать снова.
	p.client.AnswerCallbackQuery(query.ID, "Обновлено!", false)
}

// ProcessUpdate: Моя главная функция, которая получает все сообщения из Telegram.
// Это "диспетчер", который решает, что делать: обработать кнопку, команду или ответ в калькуляторе.
func (p *Processor) ProcessUpdate(update *telegram.Update) {

	// 1. ПРОВЕРКА INLINE-КНОПОК (Если пользователь нажал на плавающую кнопку)
	if update.CallbackQuery != nil {
		p.processCallbackQuery(update.CallbackQuery)
		return // Сразу выхожу
	}

	if update.Message == nil {
		return
	}

	chatID := update.Message.Chat.ID

	// 2. Читаю состояние пользователя из БД
	user, exists, err := p.getUserState(chatID)

	if err != nil {
		log.Printf("❌ ОШИБКА ЧТЕНИЯ БД (%d): %s", chatID, err)
		p.sendMessage(chatID, "Произошла критическая ошибка БД.", nil)
		return
	}

	// 3. Если пользователя нет, создаю его и начинаю калькулятор
	if !exists {
		if err := p.createDefaultState(chatID); err != nil {
			log.Fatalf("❌ ОШИБКА СОЗДАНИЯ БД (%d): %s", chatID, err)
		}
		p.startNewCalculation(chatID)
		return
	}

	command := strings.ToLower(update.Message.Text)

	// 4. Обработка текстовых команд (если пользователь ввел /start или /price)
	switch command {
	case "/start":
		p.startNewCalculation(chatID)
		return
	case "/price":
		p.showPrice(chatID)
		return
	case "/contacts":
		p.showContacts(chatID)
		return
	}

	// 5. Роутинг по Шагам (Если это не команда, отправляю ответ в калькулятор)
	p.routeByStep(chatID, user, update.Message.Text)
}

// startNewCalculation: Мой приветственный экран и начало нового расчета.
// Также здесь удаляется старая клавиатура ввода.
func (p *Processor) startNewCalculation(chatID int64) {
	if err := p.resetUserState(chatID); err != nil {
		log.Printf("❌ ОШИБКА СБРОСА БД (%d): %s", chatID, err)
		p.sendMessage(chatID, "Не удалось начать новый расчет из-за ошибки БД.", nil)
		return
	}

	keyboard := telegram.ReplyKeyboardMarkup{
		Keyboard:        [][]telegram.KeyboardButton{{{Text: "ИП"}, {Text: "ООО"}}},
		ResizeKeyboard:  true,
		OneTimeKeyboard: true,
	}

	welcomeMessage := "👋 *Добро пожаловать! Я Бот-Калькулятор* 💰\n\n" +
		"Я помогу вам рассчитать ориентировочную ежемесячную стоимость бухгалтерских услуг " +
		"для вашего бизнеса. Это займет всего 7 быстрых шагов.\n\n" +
		"*Шаг 1/7*. Выберите форму организации:"

	p.sendMessage(chatID, welcomeMessage, keyboard)
}

// sendMessage: Отправляю сообщение пользователю, принимая опциональные кнопки.
func (p *Processor) sendMessage(chatID int64, text string, markup interface{}) {
	err := p.client.SendMessage(chatID, text, markup)
	if err != nil {
		log.Printf("❌ ошибка отправки сообщения в чат %d: %s", chatID, err)
	}
}

// promptSNO: Запрашиваю ответ для Шага 2.
func (p *Processor) promptSNO(chatID int64, user *UserCalculation) {
	keyboard := telegram.ReplyKeyboardMarkup{
		Keyboard: [][]telegram.KeyboardButton{
			{{Text: "УСН 6%"}, {Text: "УСН 15%"}},
			{{Text: "ОСНО"}, {Text: "Патент"}},
		},
		ResizeKeyboard: true,
	}
	p.sendMessage(chatID, "*Шаг 2/7*. Выберите СНО (Систему Налогообложения):", keyboard)
}

// promptNDS: Запрашиваю ответ для Шага 3.
func (p *Processor) promptNDS(chatID int64, user *UserCalculation) {
	keyboard := telegram.ReplyKeyboardMarkup{
		Keyboard: [][]telegram.KeyboardButton{
			{{Text: "НДС 0%"}, {Text: "НДС 5%"}, {Text: "НДС 7%"}},
		},
		ResizeKeyboard: true,
	}
	p.sendMessage(chatID, "*Шаг 3/7*. Выберите процент НДС на УСН:", keyboard)
}

// promptMarketplace: Запрашиваю ответ для Шага 4.
func (p *Processor) promptMarketplace(chatID int64, user *UserCalculation) {
	keyboard := telegram.ReplyKeyboardMarkup{
		Keyboard: [][]telegram.KeyboardButton{
			{{Text: "ДА"}, {Text: "НЕТ"}},
		},
		ResizeKeyboard: true,
	}
	p.sendMessage(chatID, "*Шаг 4/7*. Работаете с Маркетплейсами?", keyboard)
}

// promptAccounts: Запрашиваю ответ для Шага 5.
func (p *Processor) promptAccounts(chatID int64, user *UserCalculation) {
	keyboard := telegram.ReplyKeyboardMarkup{
		Keyboard: [][]telegram.KeyboardButton{
			{{Text: "1"}, {Text: "2-3"}, {Text: "4-5"}},
		},
		ResizeKeyboard: true,
	}
	p.sendMessage(chatID, "*Шаг 5/7*. Количество расчетных счетов:", keyboard)
}

// promptKKT: Запрашиваю ответ для Шага 6.
func (p *Processor) promptKKT(chatID int64, user *UserCalculation) {
	keyboard := telegram.ReplyKeyboardMarkup{
		Keyboard: [][]telegram.KeyboardButton{
			{{Text: "ДА"}, {Text: "НЕТ"}},
		},
		ResizeKeyboard: true,
	}
	p.sendMessage(chatID, "*Шаг 6/7*. Есть ли Касса (ККТ)?", keyboard)
}

// promptEmployees: Запрашиваю ответ для Шага 7.
func (p *Processor) promptEmployees(chatID int64, user *UserCalculation) {
	p.sendMessage(chatID, "*Шаг 7/7*. Введите количество сотрудников (число):", nil)
}

// --- ФУНКЦИЯ ФИНАЛЬНОГО РАСЧЕТА ---

// calculateFinalPrice: Моя функция, которая считает конечную стоимость услуг.
func calculateFinalPrice(user *UserCalculation) (float64, string) {
	basePrice := 0.0
	switch user.SNO {
	case "УСН 6%":
		basePrice = 5000.0
	case "УСН 15%":
		basePrice = 8000.0
	case "ОСНО":
		basePrice = 10000.0
	case "ПАТЕНТ":
		basePrice = 3000.0
	}

	totalAdjustment := 0.0
	adjustmentDetails := []string{}

	switch user.NDS_USN {
	case "НДС 5%":
		totalAdjustment += 5000.0
		adjustmentDetails = append(adjustmentDetails, "НДС 5% (+5000)")
	case "НДС 7%":
		totalAdjustment += 10000.0
		adjustmentDetails = append(adjustmentDetails, "НДС 7% (+10000)")
	}

	if user.Marketplace == "ДА" {
		totalAdjustment += 3000.0
		adjustmentDetails = append(adjustmentDetails, "Маркетплейсы (+3000)")
	}

	switch user.Accounts {
	case "2-3":
		totalAdjustment += 2000.0
		adjustmentDetails = append(adjustmentDetails, "2-3 Счета (+2000)")
	case "4-5":
		totalAdjustment += 5000.0
		adjustmentDetails = append(adjustmentDetails, "4-5 Счетов (+5000)")
	}

	if user.KKT == "ДА" {
		totalAdjustment += 2000.0
		adjustmentDetails = append(adjustmentDetails, "Касса/ККТ (+2000)")
	}

	employeeCost := float64(user.Employees) * 2000.0
	totalAdjustment += employeeCost
	adjustmentDetails = append(adjustmentDetails, fmt.Sprintf("Сотрудники (%d чел.) (+%.0f)", user.Employees, employeeCost))

	finalPrice := basePrice + totalAdjustment

	details := fmt.Sprintf("Базовая цена: %.0f руб. (%s)", basePrice, user.SNO)
	if len(adjustmentDetails) > 0 {
		details += "\n\n**Детализация:**\n - " + strings.Join(adjustmentDetails, "\n - ")
	} else {
		details += "\n\nДополнительные услуги: отсутствуют."
	}
	return finalPrice, details
}

// --- ОСНОВНАЯ ЛОГИКА routeByStep ---

// routeByStep: Моя функция, которая обрабатывает ответы пользователя на каждом из 7 шагов.
func (p *Processor) routeByStep(chatID int64, user *UserCalculation, text string) {

	cleanText := strings.TrimSpace(strings.ToUpper(text))

	nextStep := user.CurrentStep + 1
	saveNeeded := true

	switch user.CurrentStep {
	case 1:
		// Шаг 1: Выбор ИП/ООО
		if cleanText == "ИП" || cleanText == "ООО" {
			user.ClientType = cleanText
			p.promptSNO(chatID, user)
		} else {
			p.sendMessage(chatID, "Я вас не понял. Выберите *ИП* или *ООО*.", nil)
			nextStep = user.CurrentStep
			saveNeeded = false
		}

	case 2:
		// Шаг 2: Выбор СНО
		switch cleanText {
		case "УСН 6%", "УСН 15%", "ОСНО", "ПАТЕНТ":
			user.SNO = cleanText
			if strings.Contains(cleanText, "УСН") {
				p.promptNDS(chatID, user)
			} else {
				nextStep = 4 // Пропускаю Шаг 3, если не УСН
				p.promptMarketplace(chatID, user)
			}
		default:
			p.sendMessage(chatID, "Пожалуйста, выберите СНО из предложенных кнопок.", nil)
			nextStep = user.CurrentStep
			saveNeeded = false
		}

	case 3:
		// Шаг 3: Выбор НДС
		switch cleanText {
		case "НДС 0%", "НДС 5%", "НДС 7%":
			user.NDS_USN = cleanText
			p.promptMarketplace(chatID, user)
		default:
			p.sendMessage(chatID, "Пожалуйста, выберите процент НДС из предложенных кнопок.", nil)
			nextStep = user.CurrentStep
			saveNeeded = false
		}

	case 4:
		// Шаг 4: Маркетплейсы
		if cleanText == "ДА" || cleanText == "НЕТ" {
			user.Marketplace = cleanText
			p.promptAccounts(chatID, user)
		} else {
			p.sendMessage(chatID, "Пожалуйста, нажмите *ДА* или *НЕТ*.", nil)
			nextStep = user.CurrentStep
			saveNeeded = false
		}

	case 5:
		// Шаг 5: Счета
		switch cleanText {
		case "1", "2-3", "4-5":
			user.Accounts = cleanText
			p.promptKKT(chatID, user)
		default:
			p.sendMessage(chatID, "Пожалуйста, выберите количество счетов из предложенных кнопок.", nil)
			nextStep = user.CurrentStep
			saveNeeded = false
		}

	case 6:
		// Шаг 6: Касса (ККТ)
		if cleanText == "ДА" || cleanText == "НЕТ" {
			user.KKT = cleanText
			p.promptEmployees(chatID, user)
		} else {
			p.sendMessage(chatID, "Пожалуйста, нажмите *ДА* или *НЕТ*.", nil)
			nextStep = user.CurrentStep
			saveNeeded = false
		}

	case 7:
		// Шаг 7: Сотрудники (ФИНАЛ)
		employees, err := strconv.Atoi(text)
		if err != nil || employees < 0 {
			p.sendMessage(chatID, "Пожалуйста, введите корректное число сотрудников (0 или больше).", nil)
			nextStep = user.CurrentStep
			saveNeeded = false
			break
		}
		user.Employees = employees

		finalPrice, details := calculateFinalPrice(user)

		// 2. Inline-кнопки
		inlineMarkup := telegram.InlineKeyboardMarkup{
			InlineKeyboard: [][]telegram.InlineKeyboardButton{
				{
					{Text: "💰 Прайс-лист", CallbackData: "/price_inline"},
					{Text: "📞 Контакты", CallbackData: "/contacts_inline"},
				},
				{
					{Text: "🔄 Начать заново", CallbackData: "/start_inline"},
				},
			},
		}

		// 3. Отправляю Результат
		resultMessage := fmt.Sprintf("🎉 **ФИНАЛЬНЫЙ РАСЧЕТ**\n\n"+
			"**ИТОГОВАЯ СТОИМОСТЬ УСЛУГ:** **%.0f руб./мес.**\n\n"+
			"%s\n\n"+
			"**Что будем делать дальше?**",
			finalPrice, details)

		p.sendMessage(chatID, resultMessage, inlineMarkup)

		// 4. Сброс состояния в базе данных
		if err := p.resetUserState(chatID); err != nil {
			log.Printf("❌ ОШИБКА СБРОСА БД (%d): %s", chatID, err)
		}
		// 5. Убираю старую Reply клавиатуру
		keyboardRemove := telegram.ReplyKeyboardRemove{RemoveKeyboard: true}
		p.sendMessage(chatID, " ", keyboardRemove)

		return

	default:
		// Если не команда и не шаг, начинаю заново
		if user.CurrentStep == 0 {
			p.startNewCalculation(chatID)
			return
		}
		p.sendMessage(chatID, "Я не смог обработать ваш ответ. Начните новый расчет командой /start.", nil)
		saveNeeded = false
		nextStep = user.CurrentStep
	}

	// --- Финальное сохранение состояния ---
	// Сохраняю текущий шаг и ответ пользователя в БД, если не было ошибок ввода.
	if saveNeeded {
		user.CurrentStep = nextStep
		if err := p.saveUserState(chatID, user); err != nil {
			log.Printf("❌ ОШИБКА СОХРАНЕНИЯ БД (%d): %s", chatID, err)
			p.sendMessage(chatID, "Произошла критическая ошибка при сохранении данных.", nil)
		}
	}
}

// --- МЕТОДЫ ДЛЯ СТАТИЧНЫХ КОМАНД (Используют ReplyKeyboardRemove) ---

// showPrice: Показываю прайс и предлагаю начать расчет заново.
func (p *Processor) showPrice(chatID int64) {
	keyboardRemove := telegram.ReplyKeyboardRemove{RemoveKeyboard: true}

	priceText := `
	**📜 Общий Прайс-лист:**
	
	* УСН 6% (ИП) - от 5000 руб./мес.
	* ОСНО (ООО) - от 10000 руб./мес.
	
	**Надбавки:**
	* Маркетплейсы: +3000 руб.
	* Сотрудники: +2000 руб./чел.
	`
	p.sendMessage(chatID, priceText, keyboardRemove)

	// Предлагаю начать расчет заново
	keyboard := telegram.ReplyKeyboardMarkup{
		Keyboard:        [][]telegram.KeyboardButton{{{Text: "ИП"}, {Text: "ООО"}}},
		ResizeKeyboard:  true,
		OneTimeKeyboard: true,
	}
	p.sendMessage(chatID, "Готовы начать новый расчет?", keyboard)
}

// showContacts: Показываю контакты и предлагаю начать расчет заново.
func (p *Processor) showContacts(chatID int64) {
	keyboardRemove := telegram.ReplyKeyboardRemove{RemoveKeyboard: true}

	contactsText := `
	**📞 Наши Контакты:**
	
	* **Телефон:** **+7 (951) 007-77-76** (WhatsApp, Telegram)
	
	> По данному номеру телефона можно связаться в **WhatsApp** и **Telegram**.
	
	* **Email:** prokina.serafima@mail.ru
	`
	p.sendMessage(chatID, contactsText, keyboardRemove)

	// Предлагаю начать расчет заново
	keyboard := telegram.ReplyKeyboardMarkup{
		Keyboard:        [][]telegram.KeyboardButton{{{Text: "ИП"}, {Text: "ООО"}}},
		ResizeKeyboard:  true,
		OneTimeKeyboard: true,
	}
	p.sendMessage(chatID, "Готовы начать новый расчет?", keyboard)
}
