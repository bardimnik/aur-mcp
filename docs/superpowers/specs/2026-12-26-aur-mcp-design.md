# aur-mcp — дизайн v1

Дата: 2026-12-26. Согласовано в сессии обсуждения (Go, RPC + команды аккаунта, git-операции — во v2).

## Суть

Локальный MCP-сервер (stdio) на Go: локальный ИИ-агент получает инструменты для команд аккаунта AUR по SSH и чтения через RPC v5.

## Цели

- Все команды из `aur.archlinux.org help`: `vote`, `unvote`, `flag`, `unflag`, `adopt`, `disown`, `restore`, `set-keywords`, `set-comaintainers`, `list-repos`, а также `help` — по одному типизированному инструменту на команду.
- Чтение через AUR RPC v5: `search` (с выбором поля `by`) и `info`.
- Каждый инструмент несёт аннотации `readOnlyHint` / `destructiveHint` / `idempotentHint`. Политика «изменяющие только через ask» обеспечивается правами клиента; сервер не дублирует подтверждения.
- Модуль `github.com/bardimnik/aur-mcp`, лицензия MIT, публичный репозиторий `bardimnik/aur-mcp`, локально `/home/bardimnik/Проекты/aur-mcp`.
- Код проекта и документация — на английском (публичный репозиторий для внешних ревьюеров).

## Не входит в v1

- git clone/push через `git-upload-pack`/`git-receive-pack` — v2.
- Веб-настройки аккаунта (пароль, e-mail, SSH-ключи) — стабильного API нет.
- Сборка пакетов (`makepkg`, `namcap`).

## Архитектура

Три слоя, зависимости направлены в одну сторону:

```
cmd/aur-mcp → internal/mcpserver → internal/tools → internal/validate
                                                   → internal/sshx
                                                   → internal/rpc
```

- `cmd/aur-mcp/main.go` — единственное место сборки зависимостей, флаг `--version`, запуск `mcp.StdioTransport`. Логи только в stderr (stdout занят протоколом).
- `internal/mcpserver` — `mcp.Server`, регистрация инструментов, версия.
- `internal/tools` — обработчики: интерфейсы `Account` и `PkgInfo` объявлены здесь, без импортов `os/exec` и `net/http` (только типы `sshx.Result`, `rpc.Package`).
- `internal/validate` — чистые функции проверки имён пакетов, комментариев, ключевых слов, имён пользователей, поисковых запросов.
- `internal/sshx` — `Client` с типизированными методами (один метод — одна команда AUR) и unexported `run`; никакого универсального `Run(cmd, args...)` наружу.
- `internal/rpc` — HTTP-клиент RPC v5.

Состояния между вызовами нет; обработчики синхронные, отмена контекста гасит дочерний `ssh`.

## sshx

Вызов: `exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes", "-o", "ClearAllForwardings=yes", "-o", "ConnectTimeout=15", "aur.archlinux.org", <remoteCommand>)`.

- Хост и путь к `ssh` — поля `Client` со значениями по умолчанию `aur.archlinux.org` и `ssh`; из аргументов инструментов не берутся, не конфигурируются через env.
- Все токены удалённой команды экранируются POSIX-одиночными кавычками (`'` → `'\''`) и склеиваются через пробел в одну строку — сервер AUR разбирает её через `shlex.split`. Это позволяет передавать комментарии с пробелами и апострофами без инъекций.
- `Result{Stdout, Stderr string}` возвращается всегда; ошибка — `*CommandError{Command, ExitCode, Stderr, Err}`.
- Методы: `Vote`, `Unvote`, `Flag(pkgbase, comment)`, `Unflag`, `Adopt`, `Disown`, `Restore`, `SetKeywords(pkgbase, keywords)`, `SetComaintainers(pkgbase, usernames)`, `ListRepos`, `Help`.

Семантика AUR (из `aurweb/git/serve.py`):

- `flag <name> <comment>` — комментарий обязателен, сервер требует длину ≥ 3; с пробелами передаётся одним аргументом благодаря экранированию.
- `set-keywords <name> [...]` — полная замена списка; пустой список очищает ключевые слова.
- `set-comaintainers <name> [...]` — полная замена списка со-мейнтейнеров; пустой список очищает.
- `adopt <name>` — подаёт запрос на усыновление orphan-пакета (мейнтейнер должен одобрить); `restore <name>` — восстанавливает удалённый пакет как orphan; успешные `adopt`/`restore` пишут предупреждение в stderr при коде 0.
- Успешные `vote`/`unvote`/`flag`/`unflag`/`set-*`/`disown` молчат; ошибки — в stderr с кодом 1.

## Валидация

- `PackageBase`: длина 2..255, `^[a-z0-9@_+][a-z0-9@._+-]*$`.
- `Comment`: после обрезки пробелов 3..1000 рун, без управляющих символов; пробелы и апострофы допустимы.
- `Keywords`: 0..20 элементов, каждый 1..64 символа, без пробелов и управляющих символов.
- `Usernames`: 0..20 элементов, каждый 2..32, `^[A-Za-z0-9][A-Za-z0-9._-]*$`.
- `SearchKeyword`: 2..200 рун, без управляющих символов.
- `SearchField`: одно из `name`, `name-desc`, `maintainer`, `comaintainers`, `depends`, `makedepends`, `optdepends`, `checkdepends`, `provides`, `conflicts`, `replaces`, `groups`, `submitter`; пустое значение в инструменте заменяется на `name-desc`.
- `Info` принимает 1..100 имён, каждое проверяется как `PackageBase`.

Валидация вызывается в `sshx` перед запуском (защита в глубину) и в обработчиках RPC-инструментов.

## RPC

- База: `https://aur.archlinux.org/rpc/v5`.
- `GET {base}/search/{url.PathEscape(keyword)}?by={by}` и `GET {base}/info?arg[]=...`.
- `User-Agent: aur-mcp/<version>`, `Accept: application/json`, таймаут 15 с, лимит ответа 8 МиБ.
- Ответ-конверт: `version`, `type`, `resultcount`, `results`, `error`; `type == "error"` или непустой `error` → ошибка.
- `Package` содержит поля RPC: `ID`, `Name`, `PackageBaseID`, `PackageBase`, `Version`, `Description`, `URL`, `NumVotes`, `Popularity`, `OutOfDate`, `Maintainer`, `FirstSubmitted`, `LastModified`, `URLPath` и (для info) массивы зависимостей, `License`, `Keywords` и т.д. Пустой результат — `[]`, не `null`.

## Инструменты MCP

| Инструмент | Метод | Аргументы | readOnly | destructive | idempotent |
|---|---|---|---|---|---|
| `aur_vote` | Vote | `pkgbase` | false | false | false |
| `aur_unvote` | Unvote | `pkgbase` | false | true | true |
| `aur_flag` | Flag | `pkgbase`, `comment` | false | false | false |
| `aur_unflag` | Unflag | `pkgbase` | false | true | true |
| `aur_adopt` | Adopt | `pkgbase` | false | false | false |
| `aur_disown` | Disown | `pkgbase` | false | true | true |
| `aur_restore` | Restore | `pkgbase` | false | true | false |
| `aur_set_keywords` | SetKeywords | `pkgbase`, `keywords` | false | true | true |
| `aur_set_comaintainers` | SetComaintainers | `pkgbase`, `usernames` | false | true | true |
| `aur_list_repos` | ListRepos | — | true | false | true |
| `aur_help` | Help | — | true | false | true |
| `aur_search` | Search | `keyword`, `by` | true | false | true |
| `aur_info` | Info | `names` | true | false | true |

Формат результата:

- Командные инструменты → `CommandOutput{Output string}`: обрезанный stdout, затем обрезанный stderr (предупреждения), через `\n`; если оба пусты — `"ok"`. Ошибка → ошибка обработчика (клиент получает `isError`).
- `aur_search` / `aur_info` → `SearchOutput`/`InfoOutput` с `resultCount` и `results`.

Аннотации — подсказки для клиента и модели, не средство защиты; политика `ask` для всех изменяющих инструментов настраивается в клиенте (в README — пример для OpenCode с точным синтаксисом, проверенным по документации OpenCode).

## Безопасность

- Единственная точка выхода к аккаунту — `sshx.Client`; никакой `sh -c`, интерполяции строк и произвольных ssh-опций.
- Аргументы инструментов влияют только на прошедшие валидацию значения, экранированные и склеенные в одну строку удалённой команды.
- Сервер не читает приватные ключи и не хранит секретов; ключи — из ssh-agent, проверка хоста — по `known_hosts` самого ssh.
- `SECURITY.md`: модель угроз, границы доверия, гарантии сервера и то, что остаётся клиенту.

## Проверяемость

- `internal/sshx` тестируется с подставным исполняемым файлом-скриптом (`Client.Path`), проверяются argv, экранирование, коды возврата, валидация до запуска, отмена контекста.
- `internal/rpc` — `httptest.Server`: путь, query, User-Agent, разбор, ошибки.
- `internal/tools` — фейковые `Account`/`PkgInfo`, вызов обработчиков напрямую.
- `internal/mcpserver` — in-memory транспорт MCP-клиента: список инструментов, аннотации, smoke-вызовы.
- CI (GitHub Actions): `gofmt -l .`, `go vet ./...`, `staticcheck`, `govulncheck`, `go test -race ./...`, `go build ./...`. Локально — `gopls check ./...`.

## Порядок работ

Каркас модуля и валидаторы → `sshx` → `rpc` → инструменты аккаунта → RPC-инструменты → `mcpserver` и `cmd` → документация и CI → публикация репозитория.
