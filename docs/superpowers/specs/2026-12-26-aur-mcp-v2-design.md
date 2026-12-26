# aur-mcp v2 — дизайн: git-операции над пакетами AUR

Дата: 2026-12-26. Согласовано в сессии обсуждения после выпуска v1.

## Зачем

v1 покрывает команды аккаунта AUR по SSH и чтение через RPC. Основной рабочий цикл
мейнтейнера — «получить пакет, поправить PKGBUILD, закоммитить, запушить» — требует
git-транспорта AUR. v2 добавляет его: сервер управляет рабочими копиями пакетов в
заданном корневом каталоге, правки и коммиты остаются за агентом и его обычными
файловыми/shell-инструментами.

## Цели

- Инструменты `aur_pkg_clone`, `aur_pkg_pull`, `aur_pkg_push`, `aur_pkg_list`.
- Рабочие копии живут в `<root>/<pkgbase>`, где `pkgbase` проверен валидатором v1, а
  корень задаётся флагом `--root` (абсолютный путь; по умолчанию `~/aur-pkgs`).
- `clone` умеет и существующий пакет, и новый (AUR отдаёт пустой репозиторий);
  `push` в новый pkgbase создаёт package base.
- `pull` — только fast-forward; `push` — только в `master` по фиксированному URL, без
  force и тегов.
- Все три изменяющих инструмента — с правом `ask` в OpenCode; `aur_pkg_list` —
  read-only.
- Документация (README EN/RU, USAGE EN/RU, SECURITY) обновлена.

## Не-цели

- Создание коммитов сервером: `status`/`diff`/`commit` не добавляются. Агент делает
  правки и коммиты своими инструментами; `user.name`/`user.email` настраиваются в git
  как обычно.
- Удаление пакета из AUR: SSH-команды удаления нет; мейнтейнер может только `disown`
  (v1) и подать deletion request через веб-интерфейс AUR — веб вне охвата сервера.
- Веб-настройки аккаунта, сборка пакетов (`makepkg`/`namcap`), управление ветками
  кроме `master`, теги, force-push, произвольные remote/URL.
- Конфиг-файл: корень задаётся только флагом.

## Анти-цели

- Передача URL, ветки, refspec, git-опций из аргументов инструментов или env.
- Доверие `origin`/конфигу/хукам из рабочей копии или глобальному git-конфигу.
- Выход за пределы корня, перезапись существующего каталога, следование симлинкам
  рабочей копии.

## Архитектура

Новый слой `internal/gitx` (по образцу `internal/sshx`), инструменты в `internal/tools`,
проводка в `internal/mcpserver` и `cmd/aur-mcp`.

```
cmd/aur-mcp → internal/mcpserver → internal/tools → internal/gitx
```

- `gitx.Client{Root, GitPath, RemoteBase}`:
  - `Root` — абсолютный корень рабочих копий (обязателен для операций);
  - `GitPath` — по умолчанию `git`;
  - `RemoteBase` — по умолчанию `ssh://aur@aur.archlinux.org/`; в тестах подменяется на
    локальный bare-репозиторий; в проде не настраивается ни env, ни аргументами.
  - Методы: `Clone(ctx, pkgbase) (Result, error)`, `Pull(ctx, pkgbase) (Result, error)`,
    `Push(ctx, pkgbase) (Result, error)`, `List(ctx) ([]string, error)`.
  - `Result{Stdout, Stderr}`, `*CommandError{Command, ExitCode, Stderr, Err}` — как в sshx.

## Решения

### Корень

- `main.go`: флаг `--root` (строка), по умолчанию `filepath.Join(home, "aur-pkgs")`.
- Если `--root` задан и не абсолютный — ошибка в stderr и код 1 до запуска сервера.
- Корень создаётся (`MkdirAll`, 0o755) при `clone`, если его ещё нет; `List` при
  отсутствующем корне возвращает пустой список.
- Путь рабочей копии: `filepath.Join(root, pkgbase)`; `pkgbase` проходит
  `validate.PackageBase` (без `/`, `.` и т.п.), дополнительно проверяется, что
  результат остаётся внутри корня.

### Git-команды и изоляция

Все вызовы — `exec.CommandContext(ctx, GitPath, args...)`, без оболочки, с фиксированным
набором `-c`-опций и окружением:

- аргументы начинаются с `-c core.hooksPath=/dev/null`;
- env дополняется: `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_SYSTEM=/dev/null`,
  `GIT_CONFIG_NOSYSTEM=1`, `GIT_TERMINAL_PROMPT=0`,
  `GIT_SSH_COMMAND=ssh -o BatchMode=yes -o ConnectTimeout=15` (константа);
- `WaitDelay = 2 * time.Second`, отмена контекста гасит процесс.

Операции:

- URL пакета: `RemoteBase + pkgbase + ".git"` (для дефолта —
  `ssh://aur@aur.archlinux.org/<pkgbase>.git`).
- **Clone**: `validate.PackageBase`; каталог `<root>/<pkgbase>` не должен существовать
  (`os.Lstat`); `MkdirAll(root, 0o755)`; затем
  `git -c core.hooksPath=/dev/null -c init.defaultBranch=master clone --origin origin <url> <path>`.
  Существующий пакет клонируется с веткой `master`; для нового AUR отдаёт пустой
  репозиторий с локальной веткой `master` (благодаря `init.defaultBranch`).
- **Pull**: `validate.PackageBase`; каталог существует, не симлинк, содержит `.git`
  (каталог, не симлинк); `origin` равен ожидаемому URL; затем
  `git -c core.hooksPath=/dev/null -C <path> pull --ff-only <url> master`.
  Расхождение истории → ненулевой код git, ошибка возвращается агенту.
- **Push**: те же проверки каталога и `origin`, что у pull; затем
  `git -c core.hooksPath=/dev/null -C <path> push <url> HEAD:refs/heads/master`
  (без `--force`, без тегов). Push в несуществующий pkgbase создаёт package base.
- **List**: если корня нет — пустой не-`nil` срез; иначе отсортированные имена
  подкаталогов корня, проходящие `validate.PackageBase` и являющиеся каталогами с
  каталогом `.git` (симлинки пропускаются).

### Инструменты и аннотации

| Инструмент | Аргументы | Результат | readOnly | destructive | idempotent |
|---|---|---|---|---|---|
| `aur_pkg_clone` | `pkgbase` | `CommandOutput` | false | false | false |
| `aur_pkg_pull` | `pkgbase` | `CommandOutput` | false | false | true |
| `aur_pkg_push` | `pkgbase` | `CommandOutput` | false | false | false |
| `aur_pkg_list` | — | `PkgListOutput{repositories []string}` | true | false | true |

- `CommandOutput.Output` — как в v1: обрезанные stdout/stderr через `\n` или `ok`.
- `PkgListOutput.Repositories` — не-`nil` срез (пустой, если копий нет).
- Описания: `clone` — «Clone (or initialize for a new package) `<pkgbase>` into the
  working-copy root»; `push` — явно предупреждает, что push нового pkgbase создаёт
  package base в AUR, force/теги не поддерживаются; `pull` — fast-forward only.
- `tools.Deps` получает поле `Git GitRepos`; `tools.Register` вызывает `registerGit`.

### OpenCode

- В `command` добавляется `"--root", "/home/bardimnik/Проекты/aur-pkgs"`.
- В `permissions` добавляются `aur-mcp_aur_pkg_clone`, `aur-mcp_aur_pkg_pull`,
  `aur-mcp_aur_pkg_push` с `effect: "ask"`; `aur_pkg_list` остаётся allow по умолчанию.

## Безопасность

- Инъекции: `pkgbase` только из валидатора; argv фиксирован; URL/ветка/refspec не
  берутся из аргументов; никакой оболочки.
- Побег из корня: валидатор + join + проверка префикса; симлинки рабочей копии
  отклоняются; существующий путь не перезаписывается.
- Подмена remote: операции используют явный фиксированный URL; дополнительно `origin`
  обязан совпадать с ним.
- Влияние пользовательского git: изолированный конфиг (`GIT_CONFIG_*=/dev/null`,
  `NOSYSTEM`), хуки отключены, `GIT_TERMINAL_PROMPT=0`, ssh в batch-режиме.
- Никакого force-push, удаления веток, тегов, произвольных refspec.

## Проверяемость

- `internal/gitx`: тесты с настоящим git и временным bare-репозиторием (`RemoteBase =
  file:///<bare>/`, ветка `master`): clone существующего и пустого, pull fast-forward,
  отказ pull при расхождении, push новых коммитов, первичная публикация в пустой bare,
  отказ при подменённом `origin`, ошибка при существующем каталоге, симлинк каталога,
  невалидный `pkgbase` до запуска git, отсутствующий git, отмена контекста, `List`.
- Тест с подставным исполняемым файлом git: точный argv (включая `-c core.hooksPath=/dev/null`),
  изолирующие переменные окружения, фиксированный URL.
- `internal/tools`: фейковый `GitRepos` + вызовы обработчиков.
- `internal/mcpserver`: список 17 инструментов и аннотации; smoke `aur_pkg_list`.
- `cmd/aur-mcp`: `--root` относительный → код 1 и сообщение в stderr; `--version`.
- Документация: README/README.ru/USAGE/USAGE.ru/SECURITY обновляются; таблицы
  инструментов и права совпадают с кодом.
