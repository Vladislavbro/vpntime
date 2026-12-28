# VPN Time Sync

Открывает браузер с часовым поясом, языком и геолокацией вашего VPN, чтобы снизить подозрения сайтов на подмену IP.

## Что делает

- Определяет страну и местное время активного VPN.
- Запускает браузер в отдельном чистом профиле (Chrome, Яндекс Браузер, Brave, Edge, Vivaldi, Opera, Arc, Chromium).
- Подставляет часовой пояс, язык и геолокацию под сервер VPN.
- Автоматически обновляет данные при смене страны в VPN.

## Установка

**macOS и Linux** (в Терминале):

    curl -fsSL https://raw.githubusercontent.com/Vladislavbro/vpntime/main/install.sh | sh

**Windows** (в PowerShell):

    irm https://raw.githubusercontent.com/Vladislavbro/vpntime/main/install.ps1 | iex

Либо скачайте готовый файл со [страницы релизов](https://github.com/Vladislavbro/vpntime/releases/latest).
Если macOS не даёт открыть вручную скачанное приложение, выполните в Терминале:

    xattr -cr "/Applications/VPN Time Sync.app"

## Как пользоваться

1. Включите VPN.
2. Откройте VPN Time Sync (на macOS — в «Программах», на Windows — с Рабочего стола или из «Пуска»).
3. Выберите браузер и нажмите «Запустить».
