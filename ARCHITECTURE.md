# Архитектура

## Обзор

Приложение — локальный desktop-монолит с разделением на UI и внутренний доменный слой:

```text
cmd/lab-plasmids
        |
        v
root package labplasmids (Fyne UI)
        |
        v
internal/plasmids (domain + persistence + import/export)
        |
        v
SQLite file: plasmids.db
```

## Слои

### Точка входа

`cmd/lab-plasmids/main.go` разбирает аргументы командной строки (`--db`, `--help`) и вызывает `labplasmids.RunApp`; при ошибке печатает сообщение в stderr и завершается с ненулевым кодом. Бизнес-логика в entry point отсутствует.

### UI

Корневой пакет отвечает за:

- создание приложения и главного окна (`main.go`, `main_window.go`);
- состояние поиска, сортировки, строк и выделения;
- таблицу и панель деталей (`table_view.go`, `details_panel.go`);
- toolbar, quick actions и горячие клавиши (`toolbar.go`, `actions.go`);
- формы редактирования, фильтра, импорта/экспорта и ELN (`*_dialog.go`, `filter_dialog.go`, `io_ui.go`, `eln_ui.go`);
- PDF-этикетки и QR-коды (`labels.go`).

UI вызывает методы `internal/plasmids.Store`, показывает ошибки/результаты и после изменений перезагружает список.

### Домен и хранилище

`internal/plasmids` содержит:

- `types.go` — `Plasmid`, `ElnLink`, `LedgerEntry`, поиск и import stats;
- `schema.go` — таблицы `plasmids`, `ledger`, `eln_links` и индексы;
- `store.go`, `store_extra.go` — SQLite CRUD, поиск, stock ledger, дублирование и ELN;
- `search.go` — whitelist полей поиска и UI-нормализация поисковых параметров;
- `csvio.go`, `xlsxio.go`, `jsonio.go`, `yamlio.go` — форматы импорта/экспорта.

## Данные

- `plasmids` — основная запись; уникальность обеспечивается индексом по `name`, `vector`, `insert` с обработкой NULL через `COALESCE`.
- `ledger` — история создания, изменения, расхода и удаления stock; удаляется каскадно вместе с плазмидой.
- `eln_links` — ссылки с типом, заголовком, URL и заметкой; уникальны в пределах плазмиды по title+URL.

При открытии store задаются SQLite pragmas: foreign keys, WAL и busy timeout. Для stock-операций используются транзакции, чтобы запись плазмиды и ledger менялись совместно. После недавней чистки хранилища код также явно обрабатывает ошибки закрытия `rows`, файлов и `Rollback()`/`Commit()` там, где это важно для надёжности и lint-clean состояния.

## Потоки операций

1. `RunApp` открывает store и создаёт Fyne window.
2. `mainWindow.reload` получает список через `Store.List` с текущими search/sort options.
3. Действие пользователя вызывает метод store или импорт/экспортный helper.
4. После успешного изменения UI обновляет таблицу, детали и статус.
5. При закрытии окна store закрывается после завершения event loop.

## Тестирование

Тесты корневого пакета проверяют UI-связанные helpers и обёртки, тесты `internal/plasmids` — домен, SQLite, поиск, ledger и форматы файлов. Основная команда: `go test ./...`.
