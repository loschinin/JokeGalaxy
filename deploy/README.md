# Первый запуск JokeGalaxy на Ubuntu 24.04

GitHub Actions собирает React/Vite и статический Go-бинарник `linux/amd64`. При `pull_request` в `main` выполняется только сборка; деплой запускается только после `push` в `main` (в том числе после merge). Он изменяет файлы только внутри `/root/jokegalaxy/`, переключает `/root/jokegalaxy/frontend/dist` атомарной заменой symlink и перезапускает только `jokegalaxy-backend.service`. Nginx в рабочем workflow не изменяется и не перезагружается.

Workflow также отправляет `backend/migrations/001_init.sql`: backend читает этот файл при старте с PostgreSQL. Файл `.env` собирается в GitHub Actions из Secrets, передаётся на VPS с правами `0600` и не попадает ни в репозиторий, ни в артефакт сборки.

> **Важно для уже работающего production.** На текущем VPS настроен отдельный HTTPS-vhost с TLS 1.2 only и HTTP/2. Не выполняйте для него `scp` из этого README и не перезаписывайте `/etc/nginx/conf.d/jokegalaxy.ru.conf` шаблоном `deploy/jokegalaxy.ru.conf`: это HTTP-only шаблон первичной настройки, он не содержит действующие production TLS-настройки. Полный боевой vhost не хранится в репозитории. Рабочий GitHub Actions workflow Nginx не меняет. Инструкция ниже описывает первичную установку на чистом хосте; Nginx-шаг применим только если у домена ещё нет существующей конфигурации.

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
- `YOOKASSA_SHOP_ID`, `YOOKASSA_SECRET_KEY` — платежи и проверка уведомлений ЮKassa через API.
- `INDEXNOW_KEY` — необязательный ключ IndexNow (32+ символа, например `openssl rand -hex 16`): backend уведомляет Яндекс и Bing о новых и изменённых шутках и отдаёт ключ по адресу `https://jokegalaxy.ru/{INDEXNOW_KEY}.txt`. Без переменной пинги просто не отправляются.
- `VITE_SELLER_NAME`, `VITE_SELLER_INN`, `VITE_SELLER_EMAIL` — **Variables**, не Secrets (Settings → Secrets and variables → Actions → Variables): публичные данные исполнителя для `/payments`, `/offer` и `/requisites`. Workflow проверяет, что они заданы перед деплоем, встраивает их в frontend-сборку и передаёт backend как `SELLER_NAME`/`SELLER_INN`/`SELLER_EMAIL`, поэтому серверные документы и React показывают одни и те же реквизиты. Это конфигурация, а не секреты: значения видны на сайте.
- `YANDEX_VERIFICATION`, `GOOGLE_VERIFICATION` — необязательные токены подтверждения прав из Яндекс Вебмастера и Google Search Console. Backend вставляет их как `<meta name="yandex-verification">` и `<meta name="google-site-verification">` во всех HTML-ответах (SSR-страницы, главная, SPA-разделы, 404), поэтому HTML-файл в репозиторий класть не нужно (файловый способ тоже работает: положите `yandex_*.html`/`google*.html` в `frontend/public`).

### Подтверждение прав в поисковиках

Файлы, которые выдают Яндекс Вебмастер и Google Search Console (`yandex_<hash>.html`, `google<hash>.html`), положите в `frontend/public/` и задеплойте: сервер отдаёт их из сборки по точному имени, дополнительная настройка nginx не нужна. Карта сайта — `https://jokegalaxy.ru/sitemap.xml` (индекс дочерних карт). Мета-тег подтверждения отдаётся на любой странице; проверить его без «просмотра кода» можно на `https://jokegalaxy.ru/seo`.

### URL уведомлений ЮKassa

В личном кабинете ЮKassa задайте `POST {SITE_URL}/api/payments/webhook`. Для production при `SITE_URL=https://jokegalaxy.ru` это **`https://jokegalaxy.ru/api/payments/webhook`**. Включите событие `payment.succeeded`: только оно начисляет кредиты; статус и сумма дополнительно перепроверяются сервером через API ЮKassa. Не добавляйте секретный ключ в URL уведомлений.

### Возможности frontend без дополнительных секретов

- Озвучивание сгенерированных и сохранённых стендапов выполняется через встроенный в браузер Web Speech API; есть пауза, продолжение и остановка. Предпочитается доступный русский голос. TTS-секреты, аудиофайлы и отдельный сервис не нужны.
- На сенсорных устройствах текстовые поля используют шрифт не меньше 16 px для предотвращения iOS Safari auto-zoom; ручной pinch-to-zoom не отключён. Подсказки в формах короткие и контекстные.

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

5. Из checkout репозитория скопировать systemd unit:

   ```bash
   scp deploy/jokegalaxy-backend.service root@<VPS_HOST>:/etc/systemd/system/jokegalaxy-backend.service
   ```

   Подключившись к VPS, выполнить:

   ```bash
   sudo chmod 0644 /etc/systemd/system/jokegalaxy-backend.service
   sudo systemctl daemon-reload
   sudo systemctl enable jokegalaxy-backend.service
   ```

   Только на **чистом новом хосте**, где для этих доменов ещё нет Nginx-vhost, с рабочей машины можно отдельно скопировать HTTP-only bootstrap-шаблон:

   ```bash
   scp deploy/jokegalaxy.ru.conf root@<VPS_HOST>:/etc/nginx/conf.d/jokegalaxy.ru.conf
   ```

   Затем подключиться к этому новому VPS и выполнить:

   ```bash
   sudo chmod 0644 /etc/nginx/conf.d/jokegalaxy.ru.conf
   sudo nginx -t && sudo systemctl reload nginx
   ```

   **Не выполнять Nginx-команды выше на текущем production VPS:** шаблон содержит только HTTP-vhost для `jokegalaxy.ru` и `www.jokegalaxy.ru`, а боевой сайт уже использует custom HTTPS-конфигурацию. В любом live-vhost сохранять proxy на `127.0.0.1:8083`, `proxy_buffering off` и `proxy_read_timeout 300s` для SSE. Боевой TLS должен оставаться только `TLSv1.2` с `ssl_prefer_server_ciphers on` и `listen 443 ssl http2`; не включать TLS 1.3 и не добавлять `include /etc/letsencrypt/options-ssl-nginx.conf`. Сертификаты находятся в `/etc/letsencrypt/live/jokegalaxy.ru/`. Изменять только `/etc/nginx/conf.d/jokegalaxy.ru.conf`; перед **каждой** перезагрузкой Nginx сначала выполнять `nginx -t && systemctl reload nginx`. Не редактировать `nginx.conf` и `roomdeclutter.ru.conf`.

6. Добавить обязательные Secrets и затем push/merge в `main`. Workflow атомарно заменит `backend/jokegalaxy.new` на бинарник `backend/jokegalaxy`, установит миграцию и `.env`, подготовит frontend-релиз и переключит symlink. После этого перезапустит только `jokegalaxy-backend.service` и проверит `systemctl is-active`, HTTP `/healthz` с `database: true` и главную страницу на `http://127.0.0.1:8083`.

Миграция удаляет устаревшую колонку `jokes.is_duplicate`, если она существует, и содержит узко ограниченную очистку legacy-синтетического аккаунта редакции по точным признакам; из-за внешнего ключа удаляются только связанные с этим фиктивным аккаунтом seed-шутки. Реальные аккаунты и пользовательские публикации эта очистка не затрагивает. Не расширять её и не запускать очистку пользовательского контента: если требуется удалить или перезагрузить шутки, это отдельно выполняет владелец.
