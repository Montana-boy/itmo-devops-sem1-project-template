# Финальный проект 1 семестра

Простой уровень. Сервис на Go загружает цены из ZIP-архива в PostgreSQL и выгружает их обратно в ZIP. Для API используются `net/http`, `encoding/csv` и `archive/zip` из стандартной библиотеки Go, для подключения к PostgreSQL — драйвер `lib/pq`. Подготовка и запуск выполняются Bash-скриптами.

## Требования к системе

- Go 1.23.3 или новее.
- PostgreSQL (в GitHub Actions используется версия 15), клиент `psql` и утилита `createdb`.
- Bash, `curl`, `zip`, `unzip` и `tar` для запуска и проверки.
- Свободный порт `8080` для API. PostgreSQL должен принимать подключения на `localhost:5432`.

## Установка и запуск

Установите и запустите PostgreSQL. На чистом учебном сервере создайте роль и базу. Выполните эти команды от имени администратора PostgreSQL:

```sql
CREATE ROLE validator LOGIN PASSWORD 'val1dat0r';
CREATE DATABASE "project-sem-1" OWNER validator;
```

Из корня репозитория запустите:

```bash
./scripts/prepare.sh
./scripts/run.sh
```

`prepare.sh` скачивает зависимости Go и создаёт таблицу `prices`, если её ещё нет. `run.sh` собирает и запускает сервер в фоне на `127.0.0.1:8080`, а затем выводит PID и путь к журналу. Чтобы остановить сервер, вызовите `kill` с этим PID.

## Запросы к API

`POST /api/v0/prices` принимает ZIP в поле `file` формы `multipart/form-data`. Внутри архива должен быть CSV с заголовком `id,name,category,price,create_date`. Формат даты — `YYYY-MM-DD`. Параметры строки запроса не нужны.

```bash
curl --fail --show-error --silent -F 'file=@sample_data.zip' \
  http://127.0.0.1:8080/api/v0/prices
```

Ответ — JSON: `total_items` — число добавленных строк, `total_categories` — число разных категорий в базе, `total_price` — сумма цен всех записей в базе. Повторная загрузка добавляет строки заново.

`GET /api/v0/prices` не принимает параметры и возвращает все записи без фильтрации. Файл `data.csv` находится в корне ZIP.

```bash
curl --fail --show-error --silent -o prices.zip \
  http://127.0.0.1:8080/api/v0/prices
unzip -p prices.zip data.csv
```

## Тестирование

После запуска PostgreSQL и API выполните из корня репозитория:

```bash
bash scripts/tests.sh 1
```

Штатный скрипт проверяет загрузку ZIP, выгрузку архива с `data.csv` и доступность таблицы `prices`. Проверка добавляет тестовые строки, поэтому запускайте её на учебной базе. Успешный запуск заканчивается сообщением «Все проверки пройдены успешно». В GitHub Actions результат простого уровня смотрите в шаге **Test Level 1**.
