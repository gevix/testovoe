# Subscriptions API

## Запуск через Docker

1. Склонируйте репозиторий и перейдите в папку проекта.
2. Файл `.env` с настройками по умолчанию уже находится в корне.
3. Запустите сборку и старт контейнеров:


docker-compose up --build -d


API будет доступно по адресу: `http://localhost:8080`


## Локальный запуск

1. Поднимите инфраструктуру (базу данных PostgreSQL):
  
   docker-compose up -d postgres

2. В файле `.env` измените `POSTGRES_HOST=postgres` на `POSTGRES_HOST=localhost` (или передайте переменную при запуске).
3. Запустите приложение:
   
   go run .\cmd\api\main.go
   
