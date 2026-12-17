# OpenChore Family Edition

- Entwicklungsänderungen ausschließlich auf `family-edition` vornehmen und nur auf `origin/family-edition` pushen. Keine Pushes auf `main` oder zum Remote `upstream`.
- Pull Requests zum Originalprojekt nur auf ausdrückliche Aufforderung erstellen.
- Docker-Images ausschließlich unter `ghcr.io/derlbear/openchore` veröffentlichen.

- Lokale Tests auf das notwendige Minimum reduzieren. Nur gezielte, schnelle Tests für unmittelbar geänderte Komponenten ausführen.
- Keine vollständigen Playwright-, Go- oder Vitest-Suiten und keine Docker-Builds lokal ausführen. Aufwendige Prüfungen und vollständige Builds übernimmt GitHub Actions.
- Keine unnötigen EXE-Dateien oder temporären Build-Artefakte erzeugen. Windows-spezifische Testprobleme dokumentieren, statt aufwendige lokale Workarounds zu entwickeln.
- Neue Funktionen mit geeigneten automatisierten Tests absichern. Nur isolierte Testdaten und Testdatenbanken verwenden. Produktive Daten niemals verändern.
- Veröffentlichte Migrationen niemals ändern. Änderungen additiv gestalten und die Migrationsnummern der Family Edition unabhängig von Upstream verwalten.
- Keine persönlichen Daten oder Zugangsdaten im Repository speichern.
- Bei jeder funktionalen oder architektonischen Änderung der Family Edition prüfen, ob [docs/PROJECT-CONTEXT.md](docs/PROJECT-CONTEXT.md) und [docs/family-edition.md](docs/family-edition.md) aktualisiert werden müssen. Veraltete Aussagen an ihrer Stelle ersetzen. Der Projektkontext beschreibt den aktuellen technischen Stand. Chronologische Änderungseinträge gehören in die Git-Historie.
