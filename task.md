# ymgo — Go-клиент для Yandex Messenger Bot API

## Цель

Создать библиотеку на Go, реализующую [Yandex Messenger Bot API](https://yandex.ru/dev/messenger/doc/ru/).

## Требования

- Клиент должен быть легковесным и потокобезопасным
- Логирование из `gopkg/log` (скопировать нужное)
- Минимум внешних зависимостей
- Поддержка контекстов (`context.Context`) во всех методах API
- Покрытие unit-тестами

## Scope API

- Отправка сообщений (текст, изображения, файлы)
- Создание и управление чатами
- Обновление и удаление сообщений
- Получение обновлений (polling / webhook)

## Структура проекта

```
ymgo/
├── client.go         # HTTP-клиент, авторизация, конфигурация
├── messages.go       # Отправка/редактирование/удаление сообщений
├── chats.go          # Создание и управление чатами
├── polls.go          # Опросы
├── updates.go        # Получение обновлений (polling)
├── models.go         # Типы данных (Message, Chat, User, Update и т.д.)
├── errors.go         # Обработка ошибок API
└── log/              # Логирование (из gopkg/log)
```

## Референсы

- [Документация API](https://yandex.ru/dev/messenger/doc/ru/)
- [rekurt/ymsdk](https://github.com/rekurt/ymsdk) клон репо в /home/gkaplinskiy/WORK/ymsdk — существующий SDK на Go для вдохновения
