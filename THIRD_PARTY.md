# Сторонние компоненты

- [Xray-core v26.12.22](https://github.com/XTLS/Xray-core/releases/tag/v26.12.22) — MPL-2.0. Бинарник без изменений. Лицензия входит в оба образа.
- [hev-socks5-tunnel 2.21.0](https://github.com/heiher/hev-socks5-tunnel/tree/2.21.0) — MIT. Входит в образ RouterOS с лицензией.
- [BusyBox 1.37](https://busybox.net/downloads/) — GPL-2.0. Базовый образ закреплён по digest в gateway/Dockerfile. [Сборки и исходные материалы образа](https://github.com/docker-library/busybox).
- [Набор корневых сертификатов Mozilla](https://curl.se/docs/caextract.html) от 3 декабря 2026 года. Контрольные суммы внешних файлов в `fetch-xray.py`.
- При подготовке шлюза использован проект [vless-hev-socks5-tunnel-mikrotik](https://github.com/romkazor/vless-hev-socks5-tunnel-mikrotik). Уведомление MIT сохранено в [gateway/LICENSE.upstream](gateway/LICENSE.upstream).
- [Simple Icons](https://simpleicons.org/) — значки сервисов. Товарные знаки принадлежат владельцам.
- [v2fly/domain-list-community](https://github.com/v2fly/domain-list-community) и [Telegram CIDR](https://core.telegram.org/resources/cidr.txt) загружаются во время работы.
- Диски и пакеты MikroTik RouterOS в комплект не входят. Условия их использования определяет MikroTik.

Проект распространяется в приватном репозитории. Отдельная лицензия на исходный код владельца не назначена.
