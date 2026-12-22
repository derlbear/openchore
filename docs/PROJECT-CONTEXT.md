# OpenChore Family Edition · Projektkontext

Diese Datei ist der technische Einstieg für neue Entwicklungs- und Assistenzsitzungen. [AGENTS.md](../AGENTS.md) enthält die verbindlichen Arbeitsregeln. [Family Edition](family-edition.md) beschreibt Bedienung, YAML-Felder und Betriebsabläufe. Bei Unklarheiten sind Quellcode, Migrationen und Tests maßgeblich.

## 1. Projektübersicht und Ziele

OpenChore verwaltet Aufgaben, Freigaben, Punkte und Belohnungen eines Haushalts. Die Family Edition ist der öffentliche Fork `derlbear/openchore` auf dem Branch `main`. Ziel ist eine selbst gehostete Installation für ein gemeinsames Familientablet und Android-Geräte im Heimnetz. Updates müssen Profile, Aufgaben, Zeitpläne, Erledigungen, Belohnungen und beide Punktebücher erhalten.

## 2. Unterschiede zum Upstream

Das Originalprojekt `liftedkilt/openchore` ist als `upstream` vorgesehen, der Fork als `origin`. Der Ausgangspunkt des Fork-Branches ist im lokalen Verlauf `1b0466d`. Die vorhandenen Upstream-Funktionen wie Profile, wiederkehrende Aufgaben, Freigaben, Bauernhof und Berichte bleiben Teil der Anwendung. Die Family Edition erweitert diese Abläufe um Tablet-Einstellungen, zusätzliche Aufgabenregeln, getrennte Tierpunkte, die Konfigurationsübernahme und ZIP-Sicherungen. Der Fork hat eigene Migrationen und veröffentlicht seine Images in einer eigenen Registry.

## 3. Architektur und Quellcode

| Bereich | Einstieg und Zuständigkeit |
| --- | --- |
| Server | [cmd/server/main.go](../cmd/server/main.go) startet den Go-Server, verarbeitet anstehende Wiederherstellungen, migriert SQLite und startet Hintergrunddienste. |
| HTTP und Anmeldung | [Router](../internal/api/router.go), [Middleware](../internal/api/middleware.go) und [Sitzungen](../internal/api/session.go). Go 1.26, chi und serverseitig geprüfte Sitzungen mit HttpOnly-Cookie. |
| Daten und Fachlogik | [Store](../internal/store/store.go), [Aufgabenzeiträume](../internal/store/family_tasks.go), [Serien](../internal/store/streaks.go) und [Hintergrunddienste](../internal/webhook/). Der Server verwendet SQLite über `database/sql` und `modernc.org/sqlite` mit WAL und einer Datenbankverbindung. |
| Web | [App und Routen](../web/src/App.tsx), [Kinderansichten](../web/src/pages/kid/), [Verwaltung](../web/src/components/admin/), [Designs](../web/src/design/) und [Übersetzungen](../web/src/i18n/locales/). React, TypeScript, Vite, CSS Modules und i18next. |
| Betrieb | [Compose](../compose.yaml), [Nginx](../web/nginx.conf), [GitHub Actions](../.github/workflows/build-family-edition.yml). Nginx liefert die statische Oberfläche aus und leitet API-, Foto- und Audioanfragen an den Go-Dienst weiter. |

Der separate [Freundeshaushalt-Hub](../cmd/hub/) wird mit dem API-Image gebaut. Er gehört zu den optionalen Integrationen und ist für die Nutzung im eigenen Haushalt entbehrlich.

## 4. Implementierte Family-Edition-Funktionen

- Profilwechsel über **Fertig**, konfigurierbare Kinder-Abmeldung, globaler Farbmodus, Android-Web-App und eine kompakte Elternübersicht.
- Nachträge zu vergangenen Aufgabendaten, konfigurierbares Nachtragsfenster für Kinder und Korrekturen durch Administratoren.
- Haushaltsweiter Ferienplan mit Datumsbereichen und Aufgabenregeln als Ergänzung zur vollständigen Profilpause. Die Oberfläche erfasst den letzten Schultag und speichert den Folgetag als Beginn der Ferien.
- Administratorrechte und Aufgabenteilnahme sind unabhängig. Reine Verwaltungskonten nutzen den separaten Einstieg auf der Profilauswahl. Teilnahmeunterbrechungen werden gespeichert, historische Erledigungen und Buchungen bleiben bestehen.
- Flexible Erledigungszeiträume, individuelle Zuteilung, First-come und Gemeinschaftsaufgaben mit Teilnahmebestätigung und Elternfreigabe.
- Tatsächliche Auszahlung von Serienmeilensteinen, zeitliche Belohnungsgrenzen und drei Bauernhofmodi einschließlich getrenntem Tierpunktebuch.
- YAML-Startkonfiguration sowie Import mit Vorschau und Export für bestehende Installationen. ZIP-Backups, gespeicherte Sicherungen, automatische Sicherungen und Wiederherstellung im Betrieb oder im Ersteinrichtungsassistenten.
- Deutsche und englische Oberfläche sowie REST- und MCP-Anbindung der dafür vorgesehenen Funktionen.

Der Implementierungsstatus beschreibt den Repository-Stand. Offene Betriebsprüfungen stehen unter [Einschränkungen und offene Punkte](#15-einschränkungen-und-offene-punkte).

## 5. Konfiguration und Standardwerte

[Untermenüs der Verwaltung](family-edition.md#einstellungen) bündeln die vorhandenen Einstellungen. [SettingsNavigation](../web/src/components/admin/SettingsNavigation.tsx) blendet inaktive Bereiche aus und hält deren Formulare beim Wechsel der Untermenüs im Speicher.

Vollständige Feldreferenz und Bedienung stehen in [Family Edition](family-edition.md#yaml-konfiguration) und [config.example.yaml](../config/config.example.yaml).

| Einstellung | Standard und Optionen |
| --- | --- |
| `family_tablet.idle_seconds` | Standard `300`. Weitere Optionen sind `0` für deaktiviert sowie `15`, `20`, `30`, `60` und `120`. |
| `family_tablet.color_mode` | `auto` erhält die bisherige Darstellung. Alternativen sind `light`, `dark`, `system` und `time`. Der Zeitmodus ist von 19:30 bis 07:00 Uhr nach Gerätezeit dunkel. |
| `family_tablet.backdate_days` | Standard `1` Kalendertag für Kinder. Weitere Optionen sind `0`, `2`, `3` und `7`. Administratoren können ältere Termine korrigieren. |
| Ferienplan | Ohne eingetragene Zeiträume gilt der reguläre Plan. Aufgaben gelten standardmäßig immer. Weitere Regeln sind ausschließlich während oder außerhalb der Ferien. |
| Bauernhof | Ohne Aktivierung ausgeschaltet. Modus `classic` ohne abweichende Einstellung. Weitere Modi sind `separate` und `progress`. Eine ältere aktivierte Fortschrittseinstellung greift als Rückfallwert. Tiersterblichkeit ist standardmäßig aus. Tieraktionen und Preise werden als Belohnungen verwaltet. |
| Belohnungslimits | Alle Wochentage erlaubt und keine Mengenbegrenzung. Tages- und Wochenlimit `0` bedeutet unbegrenzt. Limits gelten pro einlösender Person, bei Familientöpfen für die zahlenden Beteiligten. |
| Automatische ZIP-Backups | Aus. Vorauswahl `03:00` und 30 Tage Aufbewahrung. Täglich oder wöchentlich aktivierbar, 1 bis 365 Tage Aufbewahrung automatischer Archive. |
| Anmeldung | Profilauswahl ist die Standard-Startseite für abgemeldete Personen. Tap-/PIN-Sitzungen gelten standardmäßig 12 Stunden, OIDC-Sitzungen 30 Tage. Der Kinder-Inaktivitätstimer greift unabhängig davon. |

Die Serverzeitzone bestimmt die Fachlogik für Kalendertage, Montag als Wochenbeginn, Limits und automatische Sicherungen. Compose setzt einen Beispielwert für `TZ`, der für die Zielinstallation passend gesetzt werden muss. Die Gerätezeit steuert den zeitabhängigen Farbmodus.

## 6. Datenbankmigrationen und Upgrade

Der aktuelle Stand ist **Upstream 32 / Family 006**. [Upstream-SQL](../migrations/) und [Fork-SQL](../migrations/family/) haben unabhängige Versionsreihen in `schema_migrations` und `family_schema_migrations`. Der [Serverstart](../cmd/server/main.go) prüft den maximal unterstützten Stand, führt zuerst Upstream und dann [Family-Migrationen](../migrations/family.go) aus und startet danach API und Hintergrunddienste. [Family 006](../migrations/family/006_task_participation.up.sql) ergänzt den Profilstatus und die Teilnahmeunterbrechungen. Bestehende Administratoren nehmen weiterhin standardmäßig teil.

| Family-Version | Änderung |
| --- | --- |
| [001](../migrations/family/001_tablet_rewards.up.sql) | Belohnungslimits und Index für Einlösungen, Aktivierungsdatum für die Auszahlung von Serienboni. |
| [002](../migrations/family/002_pet_points.up.sql) | Tierpunktebuch mit SQLite-Triggern zum Spiegeln und Rücknehmen qualifizierter Aufgabenbuchungen. |
| [003](../migrations/family/003_config_identity.up.sql) | Herkunft von YAML-Exporten und Zuordnung exportierter IDs. |
| [004](../migrations/family/004_task_periods.up.sql) | Zeitraumpläne, Teilnehmer, Erledigungsvorgänge und Entschuldigungen mit stabilen Identitäten. |
| [005](../migrations/family/005_backdated_completions.up.sql) | Nachtragskennzeichen an Erledigungen und Zeitraumvorgängen. Bestehende Datensätze bleiben erhalten und starten ohne Kennzeichen. |
| [006](../migrations/family/006_task_participation.up.sql) | Separater Teilnahmestatus für Administratoren und gespeicherte Teilnahmeunterbrechungen. |

Für Updates nur neue, additive Fork-Migrationen ergänzen. Ein Schema-32-Bestand wird beim Start migriert. Der [Upgrade-Test](../internal/store/family_edition_test.go) prüft beispielhaft den Erhalt von Profilen, Erledigungen, Punkten und Einlösungen. Zu neue oder als unterbrochen markierte Migrationen blockieren den Start. Der [ZIP-Kompatibilitätscheck](../migrations/backup.go) rekonstruiert das zum Manifest passende Referenzschema.

## 7. Aufgaben, Punkte, Tierpunkte und Serien

- **Normale Punkte.** Aufgabenbuchungen laufen über `point_transactions`. Pflichtaufgaben öffnen die Freigabe für Routinen. Boni setzen die Pflicht- und Routineaufgaben des Erledigungstags voraus. Optionale Aufgaben halten den Tagesfortschritt und die Serie frei. Ausstehende und abgelehnte Erledigungen erhalten keine normale Aufgabengutschrift. Hauptpfade stehen in [chores.go](../internal/api/chores.go) und [family_task_points.go](../internal/store/family_task_points.go).
- **Tierpunkte.** Im Modus `separate` spiegeln SQLite-Trigger neu gebuchte positive Aufgabenpunkte eines Kindes im selben Vorgang im separaten Tierpunktebuch. Serienboni und manuelle Punktebuchungen bleiben ausgenommen. Ein Moduswechsel oder das Abschalten des Bauernhofs erhält den bisherigen Saldo. Ausgaben und Erstattungen werden getrennt von normalen Punkten verbucht. Rücknahmen können den Tierpunktestand unter null senken. [Tierpunkte-Store](../internal/store/pet_points.go) und [API-Test](../internal/api/pet_points_test.go).
- **Serien.** Genehmigte oder entschuldigte Pflicht- und Routineaufgaben schließen einen Serientag ab. Tage ohne solche Aufgaben zählen nicht. Eine fällige Prämie wird transaktional gebucht und anhand eines Schlüssels pro Profil, Meilenstein und Serie gegen Doppelbuchungen abgesichert. Eine neue Serie kann denselben Meilenstein erneut erreichen. Das Aktivierungsdatum verhindert Buchungen für früher erreichte Meilensteine, und der Start führt keine Nachzahlung durch. [Serienberechnung](../internal/store/streaks.go).
- **Nachträge.** Der Server prüft das Kinderlimit und weist zukünftige Datumsangaben beim Erledigen zurück. Auto-Aufgaben bleiben gegen manuelles Abhaken durch Kinder geschützt. Genehmigte Nachträge können freigegebene Punkte, die zugehörigen Tierpunkte, Meilensteine einer wieder verbundenen Serie und Erstattungen berechtigter Abzüge auslösen. Tagesweite Abzüge werden ausgeglichen, sobald alle maßgeblichen Aufgaben des Tages genehmigt oder entschuldigt sind. [Datumsregeln](../internal/store/backdating.go) und [Hintergrundabzüge](../internal/webhook/decay.go).

Belohnungslimits bleiben serverseitig wirksam, auch bei Familientöpfen. Außerhalb zulässiger Zeiten bleibt eine Belohnung sichtbar. Die Oberfläche zeigt den Verfügbarkeitsgrund und, soweit bestimmt, den nächsten Einlösezeitpunkt. Rücknahmen geben den belegten Einlöseplatz frei. [Serverregeln](../internal/store/reward_limits.go) und [Kinderansicht](../web/src/pages/kid/rewardAvailability.ts).

## 8. Flexible Zeiträume und Gemeinschaftsaufgaben

Ein [Family-Plan](../internal/model/family_tasks.go) wiederholt sich täglich oder im Abstand von 1 bis 12 Wochen ab einem Montag. Anfang und Ende sind inklusive und liegen im selben Zyklus. Das Ziel umfasst 1 bis 20 Erledigungen. Die Ansichten projizieren den Plan für den angefragten Kalendertag und zeigen den Fortschritt.

| Zuweisung | Fortschritt und Auszahlung |
| --- | --- |
| `individual` | Eigenes Ziel und eigene Auszahlung pro zugewiesenem Profil. |
| `fcfs` | Gemeinsames Ziel, Auszahlung nur an das jeweils ausführende Profil. |
| `joint` | Gemeinsamer Vorgang. Ein Profil startet die Erledigung, die übrigen bestätigen ihre Teilnahme oder ein Elternteil übernimmt die Bestätigung. Jedes beteiligte Profil hat seinen eigenen Punktewert und eigene Voraussetzungen für die Freigabe. |

[Aktionen](../internal/store/family_task_actions.go) sichern Slots, Teilnahme, Freigabe, Rücknahme und Buchungen in SQLite-Transaktionen. Eltern können Teilnehmer bestätigen oder ausnehmen sowie einzelne Profile entschuldigen. Flexible Mehrtagesaufgaben blockieren die täglichen Punktefreigaben anderer Aufgaben nicht. Für Serien und mögliche Versäumnisse zählt der letzte erlaubte Tag. Eine offene Teilnahmebestätigung oder Freigabe wird gesondert behandelt. [Berichte](../internal/store/family_task_reports.go) und [YAML-Zuordnung](../internal/config/family_tasks.go) verwenden dieselben Plan- und Zeitraumidentitäten.

Der [Ferienplan](../internal/store/vacation.go) filtert die Terminprojektion, die auch Punktefreigaben, Serien und Versäumnisse nutzen. Ein teilweise aktives Fenster behält Identität und Ziel. Als Frist gilt sein letzter aktiver Tag. Die Konfiguration liegt in `app_settings` unter `family_vacation` und nutzt den bestehenden Admin- und MCP-Einstellungszugriff. ZIP-Sicherungen enthalten das Setting, YAML nicht. [Bedienung](family-edition.md#ferienplan).

## 9. Backup, Wiederherstellung und YAML

- **YAML** überträgt die Konfiguration. Der [Parser](../internal/config/parse.go) akzeptiert ein Dokument bis 256 KiB und weist unter anderem unbekannte Felder, doppelte Schlüssel und Aliase zurück. Der [Import](../internal/config/import.go) bietet Teilbereiche, eine Konfliktvorschau und die Modi Aktualisieren plus Ergänzen oder nur Ergänzen. Der bestätigte Import prüft die Vorschau erneut, erstellt eine lokale SQLite-Sicherung mit `VACUUM INTO` und wendet die Änderungen in einer Transaktion an. IDs und bestehende Historie bleiben erhalten. Fehlende Einträge werden nicht gelöscht. Der [Export](../internal/config/export.go) enthält keine produktiven Buchungen oder Profil-PINs. Laufzeitkonfiguration wie OIDC und die ZIP-Backup-Zeitplanung gehört nicht zur allgemeinen YAML-Übernahme.
- **ZIP** sichert den persistenten Haushaltsstand samt PIN-Hashes und unterstützten lokalen Medien. [Format 1](../internal/backup/archive.go) enthält UTC-Erstellungszeit, Anwendungsstand, beide Schemaversionen und SHA-256-Prüfsummen. Das konsistente SQLite-Abbild entsteht über die [SQLite-Backup-API](../internal/backup/sqlite.go). Die Verwaltung bietet **Jetzt sichern**, Download der vorhandenen Datei, Vorschau, Wiederherstellung und Löschen. Archive liegen im persistenten `backups/` neben der Datenbank. Die Archivgröße beträgt höchstens 512 MiB und entpackt höchstens 2 GiB. Nur unterstützte Medienpfade und Dateitypen werden übernommen.
- **Wiederherstellung** validiert Archiv, Datenbankintegrität und Schema vor der Bestätigung. Bei eingerichteten Installationen ist eine angemeldete Administratorsitzung erforderlich. Eine vollständig leere Installation kann den Assistenten ohne Einrichtungsschlüssel nutzen. Der [Wiederherstellungsprozess](../internal/backup/restore.go) sichert den vorherigen Stand und tauscht Datenbank und Medien beim Prozesswechsel mit einem Wiederherstellungsjournal aus. Bei einem Fehler kann der vorherige Stand zurückgesetzt werden. Anschließend ist eine neue Anmeldung erforderlich. Externe Secrets, Integrationsverbindungen und Serverkonfiguration gesondert berücksichtigen. [Anleitung für den Serverumzug](family-edition.md#auf-einen-anderen-server-umziehen).

## 10. Android-Web-App und Familientablet

Das [Manifest](../web/public/manifest.json) startet die installierte Web-App unter `/login` im App-Fenster. Der [QR-Code in den Einstellungen](../web/src/components/admin/MobileAppSection.tsx) nutzt dieselbe Profilauswahl über die aktuell aufgerufene Adresse. Das zuletzt verwendete Kinderprofil wird beim App-Start nicht automatisch geöffnet. Die allgemeine Startseitenkonfiguration für einen normalen Browseraufruf bleibt über den [Router](../web/src/App.tsx) wirksam.

Der [Service Worker](../web/public/sw.js) speichert die statische Offline-Hilfe. API-Antworten, Profile und Medien werden darüber nicht zwischengespeichert, und Schreibanfragen werden bei Verbindungsfehlern nicht automatisch wiederholt. Die [Kinderübersicht](../web/src/components/admin/HouseholdOverview.tsx) bündelt offene Freigaben und Bestätigungen, markierte Aufgaben am gewählten Tag sowie die letzte gespeicherte Sicherung.

In den persönlichen Ansichten von Kindern und Eltern beendet **Fertig** die Sitzung und führt zur Profilauswahl. Eingaben, Foto- und PIN-Dialoge sowie laufende Schreibanfragen unterbrechen den Inaktivitätstimer. Der globale Farbmodus gilt für die Profilauswahl und die Kinderansichten, deren Skins weiter ihre Formen, Typografie und Anordnung verwenden. [Kopfzeile](../web/src/pages/kid/parts.tsx), [Timer](../web/src/hooks/useIdleRedirect.ts) und [Design-Paletten](../web/src/design/Scopes.tsx).

## 11. API und MCP

Die REST-Routen beginnen mit `/api`. Öffentliche lesende Routen versorgen Profilauswahl und Wandansicht. Schreiboperationen werden vom Server nach Rolle und Kontext geprüft. `/api/family/preferences` liest die Tablet-Einstellungen. `/api/admin/family/preferences` speichert sie. Das Tierpunktebuch ist unter `/api/me/pet-points` an das angemeldete Profil gebunden. Gruppenaktionen verwenden Zeitraumstart, Slot und gegebenenfalls die Erledigungs-ID.

MCP unter `/api/mcp` verwendet dieselben API-Validierungen und Berechtigungen. [Werkzeuge](../internal/mcp/tools.go) gibt es unter anderem für Tablet-Einstellungen, Zeitraumpläne, Gruppenaktionen und YAML-Export. Interaktiver Import, Backup und Wiederherstellung sowie das persönliche Tierpunktebuch haben begründete Ausnahmen. `TestMCPCoversAPI` in [mcp_test.go](../internal/api/mcp_test.go) verlangt für neue Routen ein Werkzeug oder eine dokumentierte Ausnahme. [MCP-Anleitung](mcp.md).

## 12. Docker-Builds und GitHub Actions

[build-family-edition.yml](../.github/workflows/build-family-edition.yml) prüft Pushes auf `main` und Pull Requests für die konfigurierten Zielbranches. Nach den Go-, Vitest- und Playwright-Jobs veröffentlichen `build-api` und `build-web` nur bei Push oder manuellem Start auf `derlbear/openchore:main`. Beide haben ein Zeitlimit von 20 Minuten. Die Images `ghcr.io/derlbear/openchore/api` und `ghcr.io/derlbear/openchore/web` erhalten einen langen `sha-…`-Tag und den veränderlichen Tag `family-edition`.

Der Fork verwendet `main` als Entwicklungs- und Standardbranch. Die Veröffentlichung läuft über die eigene Workflow-Datei des Forks. Für Entwicklungs- und Veröffentlichungsregeln gilt [AGENTS.md](../AGENTS.md).

- [Web-Containerfile](../web/Containerfile) führt Node 22 und Vite auf `$BUILDPLATFORM` aus. Die statischen Dateien werden in Nginx-Zielimages für AMD64 und ARM64 kopiert. Der Web-Job benötigt keinen QEMU-Schritt.
- [API-Containerfile](../Containerfile) baut Server und Hub mit `CGO_ENABLED=0`. ARM64 läuft im Workflow weiterhin über QEMU. Eine native Go-Cross-Kompilierung über `TARGETOS` und `TARGETARCH` ist aktuell nicht eingerichtet.
- [Pages](../.github/workflows/pages.yml) veröffentlicht die Website ausschließlich im Upstream-Repository.

## 13. Teststrategie und Entwicklungsregeln

Lokal nur unmittelbar betroffene schnelle Prüfungen nach [AGENTS.md](../AGENTS.md) ausführen. Die vollständigen Go-, Vitest- und Playwright-Suiten sowie die Container-Builds liegen bei GitHub Actions. Bekannte Windows-Eigenheiten stehen unter [Daten und Prüfung](family-edition.md#daten-und-prüfung).

| Änderung | Vorhandene Tests als Einstieg |
| --- | --- |
| Migrationen, Serien, Belohnungslimits | [Store-Regressionsprüfungen](../internal/store/family_edition_test.go) und [API-Fälle](../internal/api/family_edition_test.go). |
| Flexible Pläne, Nachträge, Tierpunkte | [Zeitraumgrenzen](../internal/model/family_tasks_test.go), [Transaktionen und Fristen](../internal/store/family_tasks_test.go), [Gruppenfreigabe](../internal/api/family_tasks_test.go), [Nachträge](../internal/api/backdating_test.go) und [Tierpunkte](../internal/api/pet_points_test.go). |
| YAML und ZIP | [YAML-Rundlauf](../internal/config/family_roundtrip_test.go), [Import-Konflikte und Rollback](../internal/api/config_import_test.go), [Setup und gespeicherte ZIPs](../internal/api/backup_test.go), [Archiv- und Migrationstests](../cmd/server/backup_test.go) und [Swap-Rollback](../internal/backup/restore_test.go). |
| Web und Integration | [Installation und Verbindung](../web/src/mobileApp.test.tsx), [Offline-Verhalten](../web/src/offlineWorker.test.js), [Backup-Oberfläche](../web/src/components/admin/BackupSection.test.tsx), [Playwright](../e2e/playwright.config.ts) und [MCP-Abdeckung](../internal/api/mcp_test.go). |

Testdatenbanken müssen beide Migrationsreihen erhalten. Das gilt auch für isolierte Testdatenbanken der Hintergrundjobs, die Zeiträume und Teilnahmezustände abfragen. [Webhook-Testaufbau](../internal/webhook/webhook_test.go).

## 14. Deployment und empfohlene Updates

1. Für einen Debian-LXC oder einen anderen Docker-Host beide Fork-Images mit demselben veröffentlichten Commit-Tag in der privaten Compose-Konfiguration festlegen. Die [Basis-Compose-Datei](../compose.yaml) verweist weiterhin auf die Original-Images. Persistentes, beschreibbares `/data`, die richtige Zeitzone und höchstens einen API-Worker pro Datenvolume vorsehen.
2. Für den Heimnetzbetrieb eine erreichbare lokale Adresse wählen und den Zugriff über Netzgrenzen und Firewall beschränken. Für die Android-Installation ist eine feste HTTPS-Adresse mit einem vertrauenswürdigen Zertifikat vorgesehen. [Heimnetz-Anleitung](family-edition.md#openchore-auf-einem-android-handy).
3. Vor dem Update ein konsistentes ZIP exportieren und die passende Serverkonfiguration separat sichern. Mit isoliertem Volume zuerst den Start, Migrationsstände, Anmeldung, historische Erledigungen, normale und Tierpunkte sowie Medien prüfen.
4. Für einen Rollback das alte Image-Paar zusammen mit dem vor dem Upgrade gesicherten Datenstand verwenden. Der ältere Server kann einen neueren Schemastand ablehnen. [Testinstallation](family-edition.md#erste-testinstallation).

## 15. Einschränkungen und offene Punkte

| Status | Stand |
| --- | --- |
| Implementiert, praktisch noch zu prüfen | Die PWA hat gezielte automatisierte Tests. Ein Test der Installation, des Starts aus dem Launcher und der Wiederverbindung auf einem realen Android-Gerät im Ziel-Heimnetz ist hier nicht belegt. Ein Restore im vorgesehenen Proxmox-Debian-LXC ist durch den Repository-Teststand allein ebenfalls nicht bestätigt. |
| Bekannte Einschränkung | Offline steht die statische Hilfeseite bereit. Es gibt keine Offline-Erledigungen oder Synchronisationswarteschlange. LAN-Zugriff und HTTPS werden vom Betreiber eingerichtet. |
| Bekannte Einschränkung | ZIP-Restore setzt Upstream 32 oder höher und eine vorhandene Family-Migration ab 001 voraus. Beide Versionen müssen unterstützt und sauber sein. Eine reine Upstream-Datenbank ohne Fork-Migrationsverlauf kann beim Serverstart migriert werden und ist kein importierbares Family-ZIP. |
| Bekannte Einschränkung | Die Serienberechnung hat einen begrenzten Kalendertag-Suchbereich. Die Berechnung ab einem Datum prüft bis zu 365 Tage rückwärts zusätzlich zum Ausgangstag. Die Reparatur eines historischen Laufs prüft bis zu 365 Tage vorwärts. |
| Bekannte Einschränkung | Benutzte Zeitraumpläne behalten ihre Historie. Änderungen an Teilnahme oder Frist erfolgen über das Beenden des alten und Anlegen eines neuen Plans. Die YAML-Vorschau meldet Konflikte bei historisch gebundenen Plänen. |
| Offen ohne beschlossene Umsetzung | Native API-Cross-Kompilierung wäre eine Build-Optimierung. Die aktuelle Veröffentlichung sieht QEMU und das Job-Zeitlimit vor. |
| Geplante Funktionen | Im geprüften Repository-Stand ist keine verbindliche zusätzliche Funktions-Roadmap dokumentiert. Flexible Zeiträume, Gemeinschaftsaufgaben und Android-PWA sind implementiert. |

Der Status eines GitHub-Actions-Laufs oder einer konkreten Installation ist separat zum jeweiligen Commit zu prüfen.

## 16. Zukünftige Upstream-Versionen übernehmen

Upstream in einem separaten Integrationsbranch abrufen und gegen `main` prüfen. Die unabhängigen Migrationstabellen vermeiden Nummernkollisionen. Änderungen an gemeinsamen Tabellen oder der Startreihenfolge können trotzdem den Fork betreffen.

Vor Übernahme besonders Änderungen an Aufgaben- und Einlösungsdaten, SQLite-Triggern, Fremdschlüsseln, Backup-Schemavergleich, YAML-IDs, API-Routen und Build-Kontexten prüfen. Wenn Upstream eine gemeinsame Tabelle neu aufbaut, mit einer isolierten Datenbankkopie den Erhalt der Fork-Spalten und Trigger prüfen und bei Bedarf eine neue additive Fork-Migration ergänzen. Der [Test mit synthetischer Upstream-Version 33](../internal/store/family_edition_test.go) deckt die getrennten Versionsstände und eine additive Upstream-Änderung ab. Die Prüfung eines konkreten Upstream-Upgrades bleibt verbindlich.
