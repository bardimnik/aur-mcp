# aur-mcp

[English version](README.md) · [Подробные сценарии использования](docs/USAGE.ru.md)

Локальный stdio MCP-сервер, который даёт ИИ-агенту доступ к вашему аккаунту
AUR: команды мейнтейнера по SSH (`aur.archlinux.org`), поиск и информацию о
пакетах через read-only AUR RPC v5, а также git clone/pull/push пакетных
репозиториев (инструменты `aur_pkg_*`, см. раздел
[Работа с пакетами через git](docs/USAGE.ru.md)).

Сервер работает на вашей машине и использует SSH-ключ, уже загруженный в
`ssh-agent`. Он не хранит учётных данных и никогда не читает файлы приватных
ключей.

```
ИИ-агент  ──MCP (stdio)──>  aur-mcp  ──ssh──>  aur.archlinux.org (команды аккаунта)
                                      ├─HTTPS─>  aur.archlinux.org/rpc/v5 (поиск, информация)
                                      └─git (ssh)──> aur.archlinux.org (clone/pull/push)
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
- Для git-рабочего процесса с пакетами: установленный `git` и настроенная
  личность git (`git config --global user.name` / `user.email`). Правки и
  коммиты делает агент своими обычными shell-/файловыми инструментами;
  сервер коммиты не создаёт.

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
        "command": ["/home/you/go/bin/aur-mcp", "--root", "/home/you/aur-pkgs"]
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
    { "action": "aur-mcp_aur_set_comaintainers", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_pkg_clone", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_pkg_pull", "resource": "*", "effect": "ask" },
    { "action": "aur-mcp_aur_pkg_push", "resource": "*", "effect": "ask" }
  ]
}
```

Замените `/home/you/go/bin/aur-mcp` на абсолютный путь к установленному
бинарю (например, `$HOME/go/bin/aur-mcp` после `go install` — пишите
раскрытый путь, а не `~` или `$HOME`).

Флаг `--root` задаёт каталог локальных рабочих копий пакетов
(`<root>/<pkgbase>`). По умолчанию — `~/aur-pkgs`, если флаг не задан; путь
обязан быть абсолютным: относительное значение отклоняется сообщением
`aur-mcp: --root must be an absolute path: "<path>"` и кодом выхода 1.

Сам сервер не запрашивает подтверждений — политику подтверждений задаёт
MCP-клиент. Этот пример настраивает OpenCode так, что читающие инструменты
запускаются автоматически, а каждый изменяющий требует подтверждения.

Имена `action` вида `aur-mcp_aur_vote` — это способ, которым OpenCode
адресует MCP-инструменты: он добавляет к имени инструмента имя сервера
(`"aur-mcp"` в разделе `mcp.servers` выше) и подчёркивание. Если
зарегистрировать сервер в OpenCode под другим именем — используйте это имя
как префикс. Другие клиенты могут иначе именовать и ограничивать
MCP-инструменты; там действует то же правило: `allow` для пяти читающих
инструментов, `ask` для двенадцати изменяющих. Пять читающих инструментов:
`aur_list_repos`, `aur_help`, `aur_search`, `aur_info` и `aur_pkg_list`;
`aur_pkg_list` — только чтение и может оставаться `allow`, поэтому он не
указан в массиве `permissions` выше.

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
| `aur_pkg_clone` | Клонировать <pkgbase> (или инициализировать пустой репозиторий для нового пакета) в корень рабочих копий | Изменяет | false | false | false |
| `aur_pkg_pull` | Fast-forward pull <pkgbase> из AUR в рабочую копию (ошибка при расхождении истории) | Изменяет | false | false | true |
| `aur_pkg_push` | Отправить локальные коммиты <pkgbase> в AUR как master; отправка нового пакета создаёт его в AUR; force-push и теги не поддерживаются | Изменяет | false | false | false |
| `aur_pkg_list` | Показать рабочие копии пакетов под настроенным корнем | Только чтение | true | false | true |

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

Git-инструменты для пакетов принимают `pkgbase` (`aur_pkg_list` — `{}` и
возвращает `{"repositories": []}`):

- `aur_pkg_clone`: `{"pkgbase": "yay"}` — клонирует в `<root>/<pkgbase>`.
  Существующий каталог — ошибка (без перезаписи). Для нового пакета AUR
  отдаёт пустой репозиторий, а локальная ветка — `master`.
- `aur_pkg_pull`: `{"pkgbase": "yay"}` — `--ff-only`; при расхождении истории
  ошибка, разрешать вручную своим git. Pull идёт через проверенный remote
  `origin` и обновляет локальную отслеживаемую ветку (`origin/master`),
  поэтому `git status` не показывает устаревшее состояние ahead.
- `aur_pkg_push`: `{"pkgbase": "yay"}` — отправляет `HEAD` в
  `refs/heads/master` по фиксированному URL
  `ssh://aur@aur.archlinux.org/<pkgbase>.git`; без `--force` и без тегов.
  Отправка нового пакета создаёт его в AUR. И fetch-, и push-URL remote
  `origin` должны совпадать с этим URL; подменённый `origin` или симлинк
  рабочего пути либо `.git` — ошибка.
- `aur_pkg_list`: `{}` — список локальных копий под корнем; отсутствующий
  корень даёт пустой список.
- Сервер не создаёт коммиты: агент правит файлы и коммитит своими
  shell-/файловыми инструментами (нужны настроенные `user.name`/`user.email`),
  после чего вызывает `aur_pkg_push`. См. раздел
  [Работа с пакетами через git](docs/USAGE.ru.md).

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
| `aur-mcp: --root must be an absolute path: "<path>"` (код 1) | `--root` задан относительным путём; укажите абсолютный (например, `/home/you/aur-pkgs`) или опустите флаг для значения по умолчанию `~/aur-pkgs`. |
| `git` не найден / ошибка exec из git-инструмента | `git` не установлен или не в `PATH` процесса `aur-mcp`; установите git и перезапустите клиент. |
| `origin remote mismatch: got "...", want "ssh://aur@aur.archlinux.org/..."` | URL `origin` рабочей копии был изменён; сервер отказывает в pull/push. (Симлинк рабочего пути или `.git` отклоняется отдельно.) Исправьте `origin` вручную или сделайте повторный clone. |
| Pull отклонён: не fast-forward | Локальная и удалённая история разошлись; pull — `--ff-only`. Сделайте merge/rebase вручную своим git, затем push. |
| Коммит не проходит: `Committer identity unknown` | Не настроены `user.name`/`user.email` для git; задайте их (`git config --global user.name ...`) и закоммитьте снова. |
| Push нового пакета отклонён | Для создания пакета в AUR нужен подтверждённый e-mail; подтвердите адрес на сайте AUR. |

## Область охвата

Версия 1 покрывает SSH-команды аккаунта AUR и RPC search/info; версия 2
добавляет git clone/pull/push пакетов (`aur_pkg_*`). Сервер не создаёт
коммиты и не удаляет пакеты (мейнтейнер может сделать `disown` либо подать
веб-запрос на удаление; удалённый пакет можно восстановить через
`aur_restore`), не делает force-push, не отправляет теги или другие ветки и
не собирает пакеты. Веб-настройки аккаунта (пароль, e-mail, SSH-ключи) тоже
не входят.

## Безопасность

Команды аккаунта отправляются только на `aur.archlinux.org` под
пользователем `aur`, из фиксированного белого списка из 11 команд с
проверенными аргументами в POSIX-кавычках; оболочка не используется, сервер
не читает приватные ключи и не хранит секретов. Git-операции используют
только фиксированный URL `ssh://aur@aur.archlinux.org/<pkgbase>.git` и ветку
`master`, с изолированной конфигурацией git, `core.hooksPath=/dev/null` и
SSH batch-режимом; пути ограничены корнем `--root`, симлинки отклоняются, а
`--force` и теги не используются. См. [SECURITY.md](SECURITY.md) — модель
угроз и что сервер не гарантирует.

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
