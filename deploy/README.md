# Первый запуск JokeGalaxy на Ubuntu 24.04

GitHub Actions собирает React/Vite и статический Go-бинарник `linux/amd64`. При `pull_request` в `main` выполняется только сборка; деплой запускается только после `push` в `main` (в том числе после merge). Он изменяет файлы только внутри `/root/jokegalaxy/`, переключает `/root/jokegalaxy/frontend/dist` атомарной заменой symlink и перезапускает только `jokegalaxy-backend.service`. Nginx в рабочем workflow не изменяется и не перезагружается.

Workflow также отправляет `backend/migrations/001_init.sql`: backend читает этот файл при старте с PostgreSQL. Файл `.env` собирается в GitHub Actions из Secrets, передаётся на VPS с правами `0600` и не попадает ни в репозиторий, ни в артефакт сборки.

## GitHub Secrets

Добавить в **Settings → Secrets and variables → Actions → New repository secret**.

### Обязательные

| Secret | Значение |
| --- | --- |
| `VPS_HOST` | Публичный DNS-адрес или IP VPS. |
| `VPS_USER` | `root`: workflow загружает файлы в `/root/jokegalaxy/`. |
| `VPS_SSH_KEY` | Приватный SSH-ключ этого аккаунта. Парный публичный ключ должен быть установлен на VPS. Не коммитить ключ в Git. |
| `VPS_SSH_KNOWN_HOSTS` | Проверенная строка(и) `known_hosts` для `VPS_HOST`; fingerprint сверить с доверенным источником до сохранения. |
| `SITE_URL` | HTTPS-адрес сайта, обычно `https://jokegalaxy.ru`. |
| `DATABASE_URL` | URI локального PostgreSQL на порту `5432`, например `postgres://jokegalaxy:<URL-encoded-password>@127.0.0.1:5432/jokegalaxy?sslmode=disable`. |
| `JWT_SECRET` | Случайное значение длиной не менее 32 байт; сохранять неизменным между деплоями. |

### Необязательные интеграции

Добавить только для используемых функций:

- `YANDEX_CLIENT_ID`, `YANDEX_CLIENT_SECRET` — вход через Яндекс ID.
- `YANDEX_FOLDER_ID`, `YANDEX_API_KEY` — embeddings и смысловой поиск.
- `DEEPSEEK_API_KEY` — AI-анализ и SSE-генерация стендап-монолога.
- `YOOKASSA_SHOP_ID`, `YOOKASSA_SECRET_KEY` — платежи.

Systemd-юнит задаёт несекретные параметры: `APP_ENV=production`, `PORT=8083`, `LISTEN_ADDR=127.0.0.1:8083`, `FRONTEND_DIST=/root/jokegalaxy/frontend/dist`.

## Однократная подготовка VPS

1. Направить DNS `A`/`AAAA` для `jokegalaxy.ru` и `www.jokegalaxy.ru` на VPS. Внешний firewall должен пропускать веб-трафик на `80/443`; порт `8083` наружу не открывать — backend слушает только loopback.

2. Если PostgreSQL ещё не установлен, установить штатный пакет Ubuntu; затем запустить нативный сервис и создать роль/базу:

   ```bash
   sudo apt update
   sudo apt install -y postgresql
   sudo systemctl enable --now postgresql
   sudo -u postgres createuser --pwprompt jokegalaxy
   sudo -u postgres createdb --owner=jokegalaxy --port=5432 jokegalaxy
   ```

   Пароль задать в интерактивном prompt и использовать в `DATABASE_URL`; зарезервированные символы URL-кодировать. URI хранить только в GitHub Secret: Actions запишет его в `/root/jokegalaxy/.env` с режимом `0600`.

3. Создать директории приложения. **Не** создавать `/root/jokegalaxy/frontend/dist` как обычную директорию: deploy управляет этим путём как symlink.

   ```bash
   sudo install -d -o root -g root -m 0755 \
     /root/jokegalaxy/backend/migrations \
     /root/jokegalaxy/frontend/releases
   ```

4. Подготовить SSH-доступ для Actions. Например, на доверенной рабочей машине:

   ```bash
   ssh-keygen -t ed25519 -C 'github-actions-jokegalaxy' -f ./jokegalaxy_deploy_key -N ''
   ssh-copy-id -i ./jokegalaxy_deploy_key.pub root@<VPS_HOST>
   ```

   Содержимое приватного файла сохранить в `VPS_SSH_KEY`. Для `VPS_SSH_KNOWN_HOSTS` получить ключ, например `ssh-keyscan -H <VPS_HOST>`, сверить его fingerprint с доверенным источником и сохранить проверенную строку. Ни один ключ не помещать в репозиторий.

5. Из checkout репозитория скопировать **только** два шаблона в выделенные файлы:

   ```bash
   scp deploy/jokegalaxy-backend.service root@<VPS_HOST>:/etc/systemd/system/jokegalaxy-backend.service
   scp deploy/jokegalaxy.ru.conf root@<VPS_HOST>:/etc/nginx/conf.d/jokegalaxy.ru.conf
   ```

   Затем на VPS выполнить:

   ```bash
   sudo chmod 0644 /etc/systemd/system/jokegalaxy-backend.service
   sudo chmod 0644 /etc/nginx/conf.d/jokegalaxy.ru.conf
   sudo systemctl daemon-reload
   sudo systemctl enable jokegalaxy-backend.service
   sudo nginx -t && sudo systemctl reload nginx
   ```

   Nginx-шаблон содержит только HTTP-vhost для `jokegalaxy.ru` и `www.jokegalaxy.ru`, проксирует на `127.0.0.1:8083` и отключает buffering для SSE (`proxy_buffering off`, `proxy_read_timeout 300s`). До публичного запуска настроить TLS для этих доменов; изменения TLS держать только в `/etc/nginx/conf.d/jokegalaxy.ru.conf`. Перед **каждой** перезагрузкой Nginx сначала выполнить `nginx -t && systemctl reload nginx`. Не редактировать `nginx.conf` и `roomdeclutter.ru.conf`.

6. Добавить обязательные Secrets и затем push/merge в `main`. Workflow атомарно заменит `backend/jokegalaxy.new` на бинарник `backend/jokegalaxy`, установит миграцию и `.env`, подготовит frontend-релиз и переключит symlink. После этого перезапустит только `jokegalaxy-backend.service` и проверит `systemctl is-active`, HTTP `/healthz` с `database: true` и главную страницу на `http://127.0.0.1:8083`.

Миграция удаляет только устаревшую колонку `jokes.is_duplicate`, если она существует; строки шуток она не удаляет. Запланированную очистку содержимого БД выполнять отдельно до деплоя.
