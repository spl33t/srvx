# Как добавить команду srvx

Каталог [`commands/`](../commands/) задаёт маршруты CLI. Для `srvx hello`
создайте `commands/hello/` с двумя файлами одного пакета. Имя пакета может
отличаться от имени папки, например у [`install-docker`](../commands/install-docker/command.go).

## Фабрика в command.go

```go
package hello

import "github.com/spl33t/srvx/srvx-go/internal/cli"

type Args struct {
    Name string
}

func Command() cli.Definition[Args] {
    return cli.Definition[Args]{
        Meta: cli.Meta{
            Label:       "Приветствие",
            Description: "Вывести приветствие",
            Aliases:     []string{"hi"},
            Order:       100,
            Project:     cli.NoProject,
        },
        Bind: func(f *cli.Flags, args *Args) {
            f.String(&args.Name, cli.Value{
                Name:        "--name",
                Aliases:     []string{"-n"},
                Metavar:     "имя",
                Description: "Кого поприветствовать",
            })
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

func Index(ctx context.Context, call cli.Invocation, args Args) error {
    if err := ctx.Err(); err != nil {
        return err
    }
    name := cmp.Or(args.Name, "мир")
    _, err := fmt.Fprintf(call.Terminal.Out, "Привет, %s!\n", name)
    return err
}
```

[Общий запуск](../run.go) проверит параметры, подготовит проект, покажет
начало и результат в stderr. Для заметных этапов добавляйте сообщения в
`call.Terminal.Err`. Результат команды пишите в `call.Terminal.Out`.

## Что проверяет компилятор

[`cli.Definition[T]`](../internal/cli/command.go) задаёт один тип для
`Bind(*cli.Flags, *T)`, `Validate(T) error` и
`Run(context.Context, cli.Invocation, T) error`. В примере выше `T` — это
`Args`. При переименовании поля компилятор покажет места, где осталось старое имя.
Для команды без параметров верните `cli.Plain` через `cli.Simple(meta, Index)`.
Тогда обработчик принимает только контекст и `cli.Invocation`, как у [ping](../commands/ping/command.go).

При каждом вызове создаётся новая структура. Реестр хранит общую информацию и
функцию подготовки. После разбора параметров она возвращает функцию запуска
с уже заполненной структурой. В обработчике нет поиска флагов по строке,
приведений типов и повторного разбора. Сохраняйте одинаковый набор привязок
при каждом вызове `Bind`. Эту функцию используют и справка, и запуск.

| Метод или функция [разбора](../internal/cli/flags.go) | Куда попадает значение |
| --- | --- |
| `f.Bool(&args.Check, cli.Switch{…})` | В `bool`. Можно разрешить явное `=false` через `BoolValue` или пропустить проект при включении через `NoProject`. |
| `f.String(&args.Name, cli.Value{…})` | В `string`. `Metavar` задаёт подпись аргумента в справке. `Literal` сохраняет следующий аргумент дословно. |
| `f.OptionalString(&args.Email, cli.Value{…})` | В `*string`. С `AllowEmpty` можно отличить пропущенный параметр от явно пустого. |
| `f.Exec(&args.Exec)` | В `string` без изменения текста команды. [SSH](../commands/ssh/command.go) и [WinRM](../commands/winrm/command.go) используют общее описание `--exec` и `-e`. |
| `f.Argument(&args.Path, "PATH")` и `f.Child(&args.Child)` | Позиционный аргумент попадает в `string`. Программа и её аргументы после `--` попадают в `[]string`. |
| `cli.BindValue(f, &args.Port, spec, parse)` | Go выводит тип `T` из поля. Преобразователь должен иметь сигнатуру `func(string) (T, error)`. Для позиционных аргументов используйте `cli.BindArgument`. |

Например, [sish](../commands/sish/command.go) различает типы локального и
публичного портов. Компилятор отклонит привязку преобразователя публичного
порта к полю локального порта. Параметр [GeoID](../commands/windows-region/command.go)
использует преобразователь в `int`. Ошибки преобразователей видит пользователь,
поэтому не включайте в них секретные значения.

## Настройки запуска

| Поля `cli.Meta` | Поведение |
| --- | --- |
| `Label`, `Description` | Обязательные подпись и краткое описание. |
| `Aliases`, `Order`, `Hidden`, `Default` | Дополнительные имена, порядок, скрытие из меню и выбор при запуске без аргументов. По умолчанию команда видна в меню. |
| `Project` | По умолчанию `cli.RequiredProject`. Режим `cli.NoProject` отключает загрузку. `cli.OptionalProject` позволяет работать без доступной конфигурации, как в [меню](../commands/menu/command.go). |
| `Clients` | По умолчанию доступны все клиенты. Для ограничения используйте `[]cli.ClientOS` с `cli.WindowsClient`, `cli.MacClient` или `cli.LinuxClient`. |
| `Servers`, `NeedsSSHUser` | Для ограничений сервера используйте `[]cli.ServerOS` с `cli.WindowsServer` или `cli.LinuxServer`. Второе поле скрывает пункт меню для Windows-сервера без SSH-логина. |
| `Usage`, `Details`, `ExtraHelp`, `HelpOnEmpty` | Особая форма запуска, пояснения, динамическое дополнение и показ справки при пустом вводе. Стандартную форму и список флагов строит CLI. |
| `SkipUpdateCheck` | Пропускает фоновую проверку обновлений, например для `version` и `update`. |

Имена флагов и алиасы остаются строками. Каталог проверяет пересечения имён
и резервирует `--project`, `--help`, `-h` и `/?` для всех команд.
Неизвестные флаги, повтор одного флага через алиасы и лишние аргументы
отклоняются до запуска обработчика. Если требуется проверить сочетания флагов,
укажите `Validate` в фабрике, как у [VS Code](../commands/vscode/command.go).
Проверку значений конфигурации оставьте в `internal/project`.

## Сборка и проверка

Из корня репозитория выполните `go run ./tools/build generate`. Сборщик
обновит [реестр](../registry_generated.go) по парам `command.go` и `index.go`.
Включите реестр в коммит вместе с новой папкой. Изменение параметров
существующей команды требует только правки фабрики и соответствующих тестов.

Для примера выше проверьте `go run . hello --help` и `go run . hi -n Анна`.
Второй вызов должен вывести `Привет, Анна!`. Добавьте тесты действия
рядом с обработчиком. Запустите `go run ./tools/build test`.
GitHub Actions проверяет тот же набор и актуальность реестра на каждой ОС.
