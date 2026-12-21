# Как добавить команду srvx

Каталог [`commands/`](../commands/) задаёт маршруты CLI. Для `srvx hello`
создайте `commands/hello/` с двумя файлами одного пакета. Имя пакета может
отличаться от имени папки, например у [`install-docker`](../commands/install-docker/command.go).

## Фабрика в command.go

```go
package hello

import "github.com/spl33t/srvx/srvx-go/internal/cli"

func Command() cli.Command {
    return cli.Command{
        Label:       "Приветствие",
        Description: "Вывести приветствие",
        Aliases:     []string{"hi"},
        Order:       100,
        Project:     cli.NoProject,
        Flags: []cli.Flag{
            {Name: "--name", Aliases: []string{"-n"}, Value: "имя", Description: "Кого поприветствовать"},
        },
        Run: Index,
    }
}
```

Фабрика возвращает описание без ввода, чтения проекта и сетевых запросов.
[Каталог](../internal/cli/catalog.go) подставляет имя из папки и проверяет
уникальность имён, алиасов и флагов. Из этого же описания строятся меню и справка.

## Действие в index.go

```go
package hello

import (
    "cmp"
    "context"
    "fmt"

    "github.com/spl33t/srvx/srvx-go/internal/cli"
)

func Index(ctx context.Context, call cli.Invocation) error {
    if err := ctx.Err(); err != nil {
        return err
    }
    name := cmp.Or(call.Value("--name"), "мир")
    _, err := fmt.Fprintf(call.Terminal.Out, "Привет, %s!\n", name)
    return err
}
```

[Общий запуск](../run.go) проверит параметры, подготовит проект, покажет
начало и результат в stderr. Для заметных этапов добавляйте сообщения в
`call.Terminal.Err`. Результат команды пишите в `call.Terminal.Out`.

## Настройки запуска

| Поля [`cli.Command`](../internal/cli/command.go) | Поведение |
| --- | --- |
| `Label`, `Description`, `Run` | Обязательные подпись, краткое описание и обработчик. |
| `Aliases`, `Order`, `Hidden`, `Default` | Дополнительные имена, порядок, скрытие из меню и выбор при запуске без аргументов. По умолчанию команда видна в меню. |
| `Project` | Обычно нужен проект. `cli.NoProject` отключает загрузку. `cli.OptionalProject` позволяет работать без доступной конфигурации, как в [меню](../commands/menu/command.go). |
| `Platforms`, `ServerPlatforms`, `NeedsSSHUser` | По умолчанию доступны все поддерживаемые клиенты и серверы. Последний флаг скрывает пункт меню для Windows-сервера без SSH-логина. |
| `Flags`, `Positionals`, `ChildCommand` | Флаги, имена допустимых позиционных аргументов по порядку и передача дочерней команды после `--`. |
| `Validate` | Проверяет сочетания аргументов до загрузки проекта. Правила конфигурации остаются в `internal/project`. |
| `Usage`, `Details`, `ExtraHelp`, `HelpOnEmpty` | Особая форма запуска, пояснения, динамическое дополнение и показ справки при пустом вводе. Стандартную форму и список флагов строит CLI. |
| `SkipUpdateCheck` | Пропускает фоновую проверку обновлений, например для `version` и `update`. |

В [`cli.Flag`](../internal/cli/flags.go) задайте основное имя с дефисами,
описание и при необходимости алиасы. Без `Value` флаг работает как переключатель.
С `Value` он принимает аргумент через пробел или `=`. Для `--name` и `-n`
обработчик одинаково вызывает `call.Value("--name")`.

- `call.Has` проверяет наличие флага. `call.Lookup` различает пропущенное и
  явно пустое значение при `AllowEmpty`. Пример есть в [sish](../commands/sish/index.go).
- `Literal` сохраняет следующий аргумент дословно, даже если он совпадает
  с `--help` или `--project`. [SSH](../commands/ssh/command.go) и
  [WinRM](../commands/winrm/command.go) используют общее описание `cli.ExecFlag()`.
- `NoProject` у флага позволяет пропустить загрузку для отдельного действия
  вроде [`vscode --update`](../commands/vscode/command.go).
- `call.Args` содержит только позиционные аргументы. `call.Child` содержит
  имя запускаемой программы и её аргументы после разделителя `--`.
- `--project`, `--help`, `-h` и `/?` доступны всем командам автоматически.
  Неизвестные флаги, повтор одного флага через алиасы и лишние аргументы
  отклоняются до запуска обработчика.

## Сборка и проверка

Из корня репозитория выполните `go run ./tools/build generate`. Сборщик
обновит [реестр](../registry_generated.go) по парам `command.go` и `index.go`.
Включите реестр в коммит вместе с новой папкой. Изменение параметров
существующей команды требует только правки фабрики и соответствующих тестов.

Для примера выше проверьте `go run . hello --help` и `go run . hi -n Анна`.
Второй вызов должен вывести `Привет, Анна!`. Добавьте тесты действия
рядом с обработчиком. Запустите `go run ./tools/build test`.
GitHub Actions проверяет тот же набор и актуальность реестра на каждой ОС.
