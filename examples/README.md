# Demo database / Демонстрационная база

**EN** — `lab-plasmids-demo.db` contains 10 fully fictional fairy-tale records
(Baba Yaga, Koschei, the Firebird, and others) for GUI screenshots and the
public repo. Every name, owner, insert/vector label, stock figure, and ELN link
is invented; there are no real people, institutions, genes, vectors, or
sequences. The demo also carries stock ledger history (create/consume/update
entries) and dummy ELN links pointing at placeholder URLs. "View DNA" is
intentionally unused in the demo: the published database contains no sequences
and no attachments, so the button is disabled for every record.

Safe run from the repository root (Linux/macOS) — against a temporary copy, so
the shipped fixture stays clean even if edits happen:

```sh
demo_dir=$(mktemp -d)
cp examples/lab-plasmids-demo.db "$demo_dir/lab-plasmids-demo.db"
go run ./cmd/lab-plasmids --db "$demo_dir/lab-plasmids-demo.db"
```

For demo screenshots you may attach your own separate local file to a record in
the temporary copy. Never include such an attachment, a local copy of the
database, or its sidecar files in the public repository.

**RU** — `lab-plasmids-demo.db` содержит 10 полностью вымышленных записей в
сказочном стиле (Баба-Яга, Кощей, Жар-птица и другие) для скриншотов интерфейса
и публичного репозитория. Все имена, владельцы, названия вставок/векторов,
цифры запасов и ссылки ELN вымышлены; здесь нет реальных людей, организаций,
генов, векторов или последовательностей. Демо также содержит историю журнала
запасов (записи create/consume/update) и фиктивные ELN-ссылки на
URL-заглушки. Кнопка «View DNA» в демо намеренно не используется: в
публикуемой базе нет последовательностей и вложений, поэтому кнопка отключена
для всех записей.

Безопасный запуск из корня репозитория (Linux/macOS) — на временной копии,
чтобы поставляемая фикстура осталась чистой, даже если вносить правки:

```sh
demo_dir=$(mktemp -d)
cp examples/lab-plasmids-demo.db "$demo_dir/lab-plasmids-demo.db"
go run ./cmd/lab-plasmids --db "$demo_dir/lab-plasmids-demo.db"
```

Для скриншотов демо можно прикрепить собственный отдельный локальный файл к
записи во временной копии. Никогда не включайте такое вложение, локальную
копию базы или её файлы-спутники в публичный репозиторий.

> Disclaimer / Отказ от ответственности: all data is synthetic and for
> demonstration only. / Все данные синтетические и предназначены только для
> демонстрации.
