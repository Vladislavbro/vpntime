# VPN Time Sync (vpntime)

Кроссплатформенная утилита на Go (macOS, Windows и Linux) без внешних зависимостей. Автоматически определяет внешний IP активного VPN, получает часовой пояс, страну, координаты и локаль, и применяет их только к запущенному Chromium-браузеру (Google Chrome, Yandex Browser, Brave, Edge, Vivaldi, Opera, Arc), не изменяя системные часы компьютера.

## Установка одной командой

### macOS и Linux

    curl -fsSL https://raw.githubusercontent.com/Vladislavbro/vpntime/main/install.sh | sh

На macOS приложение установится в папку Программы (VPN Time Sync.app, Universal Binary для Apple Silicon и Intel) без карантина Gatekeeper.
На Linux бинарник установится в ~/.local/bin/vpntime.

### Windows (PowerShell)

    irm https://raw.githubusercontent.com/Vladislavbro/vpntime/main/install.ps1 | iex

Приложение установится в %LOCALAPPDATA%\VPN Time Sync\vpntime.exe и создаст ярлыки на Рабочем столе и в меню Пуск.

### Ручная загрузка

Готовые сборки (VPN-Time-Sync-macos-universal.dmg, VPN-Time-Sync-macos-universal.zip, vpntime-windows-amd64.exe, архивы для Linux и checksums.txt) также доступны на странице Releases репозитория.

При ручной загрузке .app или .dmg через браузер на macOS может понадобиться снять карантин командой:

    xattr -cr "/Applications/VPN Time Sync.app"

## Что синхронизируется автоматически

- Часовой пояс через Chrome DevTools Protocol (Emulation.setTimezoneOverride) и переменную окружения TZ на macOS/Linux
- Локаль и заголовок Accept-Language (Emulation.setLocaleOverride, Emulation.setUserAgentOverride и флаг --lang)
- Геолокация по координатам внешнего IP (Emulation.setGeolocationOverride)
- Ограничение WebRTC (--force-webrtc-ip-handling-policy=disable_non_proxied_udp)
- Изолированный профиль браузера для сессий через VPN

## Флаги командной строки

- --no-ui: запустить только локальный HTTP-сервер без открытия окна
- --port N: указать конкретный порт на 127.0.0.1 (по умолчанию 0, свободный порт)

## Локальная сборка

Требуется Go 1.22 или новее (внешние пакеты и Node.js не нужны):

    chmod +x build.sh
    ./build.sh

Тесты:

    go test -race ./...
    go vet ./...

## Примечания

- Все профили сохраняются в стандартной директории конфигурации ОС внутри подпапки vpn-tz-sync.
- Определение IP работает через цепочку резервных HTTPS-сервисов: geojs.io (MaxMind GeoLite2), ipwho.is, ipinfo.io, ipapi.co.
- При закрытии утилиты запущенный ею браузер останавливается автоматически.
