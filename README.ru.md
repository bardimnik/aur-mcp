# aur-mcp

[English version](README.md) · [Подробные сценарии использования](docs/USAGE.ru.md)

Локальный stdio MCP-сервер, который даёт ИИ-агенту доступ к вашему аккаунту
AUR: команды мейнтейнера по SSH (`aur.archlinux.org`) и поиск/информацию о
пакетах через read-only AUR RPC v5.

Сервер работает на вашей машине и использует SSH-ключ, уже загруженный в
`ssh-agent`. Он не хранит учётных данных и никогда не читает файлы приватных
ключей.

```
ИИ-агент  ──MCP (stdio)──>  aur-mcp  ──ssh──>  aur.archlinux.org (команды аккаунта)
                                      └─HTTPS─>  aur.archlinux.org/rpc/v5 (поиск, информация)
```

Агент просит MCP-клиент вызвать инструмент; клиент проверяет правила прав,
при необходимости спрашивает у вас подтверждение, запускает `aur-mcp` и
возвращает агенту текстовый результат.

## Требования

Перед использованием `aur-mcp` настройте:

- SSH-ключ, загруженный в `ssh-agent` и добавленный в SSH-ключи аккаунта AUR.
- Запись в `known_hosts` для `aur.archlinux.org`. Один раз выполните вручную
  `ssh aur.archlinux.org` (или `ssh -o StrictHostKeyChecking=accept-new aur.archlinux.org`)
  и примите ключ хоста. Сервер запускает `ssh` в batch-режиме и не сможет
  запросить подтверждение ключа хоста.
- Подтверждённый e-mail аккаунта AUR. Пока он не подтверждён, AUR отклоняет
  изменяющие команды.

Примечание: интерактивная оболочка на `aur.archlinux.org` отключена — это
нормально. Команды аккаунта выполняются неинтерактивно, а сервер возвращает
результат MCP-клиенту. Если `ssh aur.archlinux.org` печатает «Welcome to AUR,
... Interactive shell is disabled», значит аутентификация работает.

## Установка

```sh
go install github.com/bardimnik/aur-mcp/cmd/aur-mcp@latest
```

Бинарь устанавливается в `$(go env GOPATH)/bin/aur-mcp` (обычно
`$HOME/go/bin/aur-mcp`). Проверьте:

```sh
"$(go env GOPATH)/bin/aur-mcp" --version
```

или соберите из исходников:

```sh
go build -o aur-mcp ./cmd/aur-mcp
```

### Проверка предпосылок

```sh
ssh-add -l                      # ключ AUR загружен в ssh-agent
ssh aur.archlinux.org help      # AUR принял ключ и вернул список команд
```

Вторая команда должна вывести список команд AUR. Если она спрашивает про ключ
хоста — ответьте `yes` один раз.

## Настройка MCP-клиента (OpenCode)

В вашей конфигурации OpenCode (`opencode.json`):

```json
{
  "mcp": {
    "servers": {
      "aur-mcp": {
        "type": "local",
        "command": ["/home/you/go/bin/aur-mcp"]
      }
    }
  },
  "permissions": [
    { "action": "aur-mcp_aur_list_repos", "resource": "*", "effect": "allow" },
    { "action": "aur-mcp_aur_help", "resource": "*", "effect": "allow" },
    { "action": "aur-mcp_aur_search", "resource": "*", "effect": "allow" },
    { "action": "aur-mcp_aur_info", "resource": "*", "effect": "allow" },
    { "action": "aur-mcp_aur_vote", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_unvote", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_flag", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_unflag", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_adopt", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_disown", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_restore", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_set_keywords", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_set_comaintainers", "resource": "*", "effect": "ask" }
  ]
}
```

Замените `/home/you/go/bin/aur-mcp` на абсолютный путь к установленному
бинарю (например, `$HOME/go/bin/aur-mcp` после `go install` — пишите
раскрытый путь, а не `~` или `$HOME`).

Сам сервер не запрашивает подтверждений — политику подтверждений задаёт
MCP-клиент. Этот пример настраивает OpenCode так, что читающие инструменты
запускаются автоматически, а каждый изменяющий требует подтверждения.

Имена `action` вида `aur-mcp_aur_vote` — это способ, которым OpenCode
адресует MCP-инструменты: он добавляет к имени инструмента имя сервера
(`"aur-mcp"` в разделе `mcp.servers` выше) и подчёркивание. Если
зарегистрировать сервер в OpenCode под другим именем — используйте это имя
как префикс. Другие клиенты могут иначе именовать и ограничивать
MCP-инструменты; там действует то же правило: `allow` для четырёх читающих
инструментов, `ask` для девяти изменяющих.

После правки конфигурации начните новую сессию OpenCode и проверьте, что
инструменты `aur_*` доступны.

## Первый запуск

Начните с запросов только на чтение — они выполняются без подтверждения:

- «Покажи AUR-пакеты, которые я поддерживаю.» → `aur_list_repos`
- «Найди в AUR `yay` и покажи версию и число голосов.» → `aur_search` / `aur_info`

Затем попробуйте изменяющий запрос, чтобы увидеть подтверждение:

- «Проголосуй за пакет `yay` в AUR.» → клиент попросит одобрить
  `aur-mcp_aur_vote` с `pkgbase: "yay"`; после одобрения сервер выполнит
  `ssh aur.archlinux.org 'vote' 'yay'` и вернёт результат.

## Как выполняется вызов инструмента

1. Агент решает вызвать один из инструментов `aur_*` с JSON-аргументами.
2. MCP-клиент применяет правило прав для этого инструмента (`allow` или
   `ask`). При `ask` вы подтверждаете или отклоняете вызов до его выполнения.
3. Для команд аккаунта `aur-mcp` проверяет каждый аргумент, экранирует его для
   удалённого разбора и запускает фиксированный `ssh` argv к
   `aur@aur.archlinux.org` (без локальной оболочки, хост не настраивается).
   Для поиска/информации выполняется read-only HTTPS-запрос к AUR RPC v5.
4. Результат возвращается клиенту: для команд аккаунта — `ok`, если команда
   ничего не напечатала (обычное дело для голосов, флагов, обновления
   ключевых слов), либо текст сообщения/предупреждения AUR (например, после
   `adopt` или `restore`). При ошибке возвращается ошибка с текстом stderr от
   AUR.

Аннотации инструментов (`readOnlyHint`, `destructiveHint`, `idempotentHint`) —
информационные подсказки для клиента и модели, а не контроль доступа.

## Инструменты

| Инструмент | Описание | Изменяет / только чтение | `readOnlyHint` | `destructiveHint` | `idempotentHint` |
|---|---|---|---|---|---|
| `aur_vote` | Проголосовать за пакет | Изменяет | false | false | false |
| `aur_unvote` | Отозвать свой голос за пакет | Изменяет | false | true | true |
| `aur_flag` | Пометить пакет устаревшим с комментарием (минимум 3 символа) | Изменяет | false | false | false |
| `aur_unflag` | Снять пометку устаревшего пакета | Изменяет | false | true | true |
| `aur_adopt` | Подать запрос на усыновление orphan-пакета; мейнтейнер должен его одобрить | Изменяет | false | false | false |
| `aur_disown` | Снять с себя роль мейнтейнера; первый со-мейнтейнер становится мейнтейнером, если он есть | Изменяет | false | true | true |
| `aur_restore` | Восстановить удалённый пакет как orphan | Изменяет | false | true | false |
| `aur_set_keywords` | Заменить весь список ключевых слов пакета; пустой список очищает его | Изменяет | false | true | true |
| `aur_set_comaintainers` | Заменить весь список со-мейнтейнеров пакета; пустой список очищает его | Изменяет | false | true | true |
| `aur_list_repos` | Показать пакеты, которые вы поддерживаете или со-поддерживаете | Только чтение | true | false | true |
| `aur_help` | Показать справку команд AUR по SSH | Только чтение | true | false | true |
| `aur_search` | Искать пакеты AUR по ключевому слову | Только чтение | true | false | true |
| `aur_info` | Получить информацию о пакетах AUR | Только чтение | true | false | true |

Инструменты аккаунта принимают `pkgbase` (плюс `comment`, `keywords` или
`usernames`, где применимо):

- `aur_flag`: `{"pkgbase": "yay", "comment": "new upstream release"}` —
  комментарий может содержать пробелы и апострофы.
- `aur_set_keywords`: `{"pkgbase": "yay", "keywords": ["pacman", "wrapper"]}` —
  заменяет весь список; `[]` очищает его.
- `aur_set_comaintainers`: `{"pkgbase": "yay", "usernames": ["alice", "bob"]}` —
  заменяет весь список; `[]` очищает его.
- `aur_adopt` подаёт запрос на усыновление; мейнтейнер пакета всё равно
  должен одобрить его на сайте AUR.

Инструменты RPC:

- `aur_search`: `{"keyword": "yay", "by": "name-desc"}` — `by` необязателен
  и по умолчанию `name-desc`; другие поддерживаемые поля — `name`,
  `maintainer`, `depends`, `provides`, `groups`.
- `aur_info`: `{"names": ["yay", "paru"]}` — от 1 до 100 имён за вызов.

## Диагностика проблем

| Симптом | Причина / решение |
|---|---|
| Инструмент возвращает `ssh: connect to host ...: Connection timed out` | DNS указывает на неверный/недоступный адрес или сеть блокирует порт 22; проверьте `getent ahosts aur.archlinux.org` и не закреплён ли в `~/.ssh/config` устаревший `Hostname` для `aur.archlinux.org`. |
| `Host key verification failed` | Нет записи в `known_hosts` для `aur.archlinux.org`; один раз выполните вручную `ssh aur.archlinux.org help` и примите ключ. |
| `Permission denied (publickey)` | Ключ не загружен в агент, из которого запущен `aur-mcp`, или публичный ключ не добавлен в аккаунт AUR. Проверьте `ssh-add -l` в том же окружении. |
| `Your account email is not verified` (от AUR) | Подтвердите e-mail в профиле на сайте AUR; до этого AUR отклоняет изменяющие команды. |
| Агент не видит инструменты `aur_*` | Неверный путь в `command` в `opencode.json` (нужен абсолютный) или сессия не перезапущена после правки конфига. |
| Изменяющий вызов выполняется без подтверждения | Нет записей в `permissions` или префикс не совпадает с именем сервера. Читающие инструменты по задумке не спрашивают подтверждения. |
| «Interactive shell is disabled» при ручном `ssh aur.archlinux.org` | Норма: у AUR нет интерактивной оболочки. Это лишь подтверждает, что аутентификация работает. |
| Текст `warning: ...` в успешном результате | Некоторые команды (`adopt`, `restore`) пишут предупреждения в stderr при успехе; сервер возвращает их в составе вывода. |

## Область охвата

Версия 1 покрывает SSH-команды аккаунта AUR и RPC search/info. Git
clone/push пакетов запланированы на v2. Веб-настройки аккаунта (пароль,
e-mail, SSH-ключи) и сборка пакетов не входят.

## Безопасность

Команды аккаунта отправляются только на `aur.archlinux.org` под
пользователем `aur`, из фиксированного белого списка из 11 команд с
проверенными аргументами в POSIX-кавычках; оболочка не используется, сервер
не читает приватные ключи и не хранит секретов. См. [SECURITY.md](SECURITY.md)
— модель угроз и что сервер не гарантирует.

## Обновление и удаление

- Обновление: снова выполните
  `go install github.com/bardimnik/aur-mcp/cmd/aur-mcp@latest` и
  перезапустите MCP-клиент.
- Удаление: уберите запись `aur-mcp` из `mcp.servers`, удалите её записи из
  `permissions` и удалите бинарь.

## Разработка

```sh
go test -race ./...
go vet ./...
gopls check $(git ls-files '*.go')
```

CI дополнительно запускает `gofmt`, `staticcheck`, `govulncheck` и
`gitleaks`. Локальная проверка на секреты в закоммиченных файлах:

```sh
gitleaks dir . --redact --exit-code 1
```

## Лицензия

MIT — см. [LICENSE](LICENSE).
