# OpenChore Family Edition

Für Architektur, Migrationen und Testeinstiege siehe [Projektkontext](PROJECT-CONTEXT.md).

## Einstellungen

| Untermenü | Inhalt |
| --- | --- |
| Allgemein | Systemadresse und Anmeldung |
| Tablet & Darstellung | Inaktivität, Farbmodus, Nachtragszeitraum und Handy-Installation |
| Aufgaben | Ferienplan |
| Bauernhof | Bauernhofmodus und Tieroptionen |
| Integrationen | Discord, KI und Vorlesen, Webhooks, API-Tokens, Rangliste und Freundeshaushalte |
| Konfiguration | YAML-Import und -Export |
| Datensicherung | ZIP-Sicherungen, Zeitplan, Aufbewahrung und Wiederherstellung |

Ungespeicherte Eingaben bleiben beim Wechsel zwischen diesen Untermenüs erhalten. Meilensteine, Belohnungslimits und Punkteverwaltung bleiben in ihren bisherigen Hauptbereichen.

- **Verwaltung → Einstellungen → Tablet & Darstellung.** Kinderprofile werden nach 5 Minuten Inaktivität abgemeldet. Zur Auswahl stehen außerdem deaktiviert, 15, 20 oder 30 Sekunden sowie 1 oder 2 Minuten. Tastatur, Zeiger, Berührungen und Scrollen setzen den Timer zurück. Eingabefelder, laufende Schreibanfragen und Foto-, Zeichen- und PIN-Dialoge halten die Sitzung offen. Die Abmeldung führt zur Profilauswahl. In der persönlichen Ansicht können sich Kinder und Eltern auch über **Fertig** abmelden.
- **Verwaltung → Einstellungen → Tablet & Darstellung → Globaler Hell- und Dunkelmodus.** Die bisherige Darstellung ist voreingestellt. Alternativ sind hell, dunkel, Systemeinstellung und Tageszeit möglich. Nach Tageszeit ist der Modus von 19:30 bis 07:00 Uhr dunkel, nach lokaler Zeit des Geräts. Gemeinsame Ansichten einschließlich Profilauswahl wechseln House-Paletten. Persönliche Skins behalten Schrift, Formen und Layout. Bei abweichender Helligkeit nutzen sie die passende House-Palette.
- **Verwaltung → Belohnungen → Meilensteine.** Vorhandene Meilensteinregeln zahlen bei Erreichen der jeweiligen Schwelle automatisch aus. Nur genehmigte und entschuldigte Pflicht- oder Routineaufgaben schließen einen Serientag ab. Tage ohne solche Aufgaben zählen nicht. Die Buchung erscheint als Serienbonus in der Aktivität. Für bestehende Serien gibt es beim Start keine Nachzahlung. Der ursprüngliche Buchungsschlüssel bleibt auch nach einer Rücknahme erhalten.
- **Verwaltung → Belohnungen → Belohnung bearbeiten.** Leere Tagesauswahl erlaubt alle Wochentage. Leere oder auf null gesetzte Limits sind unbegrenzt. Tages- und Wochenlimits gelten je einlösender Person. Eine Woche beginnt montags in der Serverzeitzone. Bei Familientöpfen wird das Limit für alle zahlenden Beteiligten geprüft. Eine Rücknahme gibt den belegten Einlöseplatz wieder frei. Gesperrte Belohnungen bleiben sichtbar.
- **Verwaltung → Einstellungen → Bauernhof.** Der Bauernhof bleibt abschaltbar. Der Modus gilt für den gesamten Bauernhof.
  - **Klassischer Punktemodus.** Tieraktionen verwenden wie bisher normale Belohnungspunkte. Das ist der Standard für Installationen ohne abweichende Einstellung.
  - **Getrennte Tierpunkte.** Kinder erhalten für positive Aufgabenbuchungen dieselbe Anzahl Tierpunkte. Aus 4 normalen Aufgabenpunkten werden zusätzlich 4 Tierpunkte. Freigaben und Abhängigkeiten zwischen Pflichtaufgaben, Routinen und Bonusaufgaben gelten für beide Konten. Null-Punkte-Aufgaben, Serienprämien und manuelle Punktegutschriften bringen keine Tierpunkte. Das Konto startet bei null, bereits gebuchte Aufgabenpunkte werden nicht nachgezahlt.
  - **Fortschrittsmodus.** Pflege ist kostenlos. Fünf genehmigte zugewiesene Aufgaben schalten Standardzubehör und Fellgestaltung frei, zehn eigene Bilder und Entwürfe, zwanzig den Tierwechsel. Selbst erstellte Aufgaben und First-come-Schattenkopien zählen dafür nicht. Eine zuvor aktivierte Fortschrittseinstellung gilt weiter, bis der Modus ausdrücklich geändert wird.

Im getrennten Modus bezahlen Kinder Futter, Pflege, Spiele, Zubehör und Tierwechsel mit Tierpunkten. Die Preise und individuellen Preisabweichungen bleiben unter **Verwaltung → Belohnungen** einstellbar. Erstmalig wird dort eine Waschaktion für 5 Punkte angelegt, sofern noch keine eingerichtet ist. Waschen erhöht die Freude des Tiers. Fantasietiere behalten in beiden alternativen Modi ihre Freischaltung ab einer längsten Sieben-Tage-Serie oder einem gutgeschriebenen Serienmeilenstein. Die Erst-Adoption bleibt verfügbar. Alte Tier-Sparziele mit normalen Punkten pausieren. Beim Auflösen werden die bereits angesparten normalen Punkte wieder verfügbar.

Die Pfote kennzeichnet Tierpunktestand und Tierpreise. Kinder sehen den Stand in ihrer Übersicht und auf dem Bauernhof. Der Tierpunkteverlauf zeigt die letzten 50 Buchungen mit Datum, Name und Grund. Beim Wechsel in einen anderen Modus oder bei deaktiviertem Bauernhof bleibt der Stand erhalten. Die Anzeige und das Sammeln neuer Tierpunkte pausieren. Wird eine Aufgabe zurückgenommen, wird eine dafür erfolgte Tiergutschrift auch dann zurückgebucht, wenn das Kind sie bereits ausgegeben hat. Neue bezahlte Aufgaben gleichen einen negativen Stand wieder aus. Eine rückgängig gemachte Tier-Einlösung erstattet Tierpunkte.

## YAML-Konfiguration

Unter **Verwaltung → Einstellungen → Konfiguration** kannst du eine YAML-Datei bis 256 KiB hochladen oder ihren Inhalt einfügen. Die Abschnittsauswahl gilt für beide Richtungen. Die Vorschau zeigt neue, geänderte, unveränderte und konfliktbehaftete Einträge mit ihren YAML-Feldpfaden. Standardmäßig werden vorhandene Einträge aktualisiert und fehlende ergänzt. Im Modus **Nur fehlende Einträge hinzufügen** bleiben vorhandene Werte erhalten. Schlägt die Prüfung fehl oder hat sich die Konfiguration seit der Vorschau geändert, ist eine neue Vorschau erforderlich.

Der bestätigte Import legt vor den Änderungen eine konsistente SQLite-Sicherung unter `config-backup-…/openchore.db` neben der Datenbank an. Die Sicherung enthält auch Zugangsdaten und Buchungen der Installation. Der Import wird in einer Transaktion angewendet. Einträge, die in der Datei fehlen, sowie Erledigungen, Einlösungen, Serien, Tiere, Zubehör und beide Punktebücher bleiben erhalten. Geänderte Aufgabenwerte gelten für künftige Buchungen. Bestehende Profil-PINs bleiben erhalten. Für neu angelegte Profile kann die YAML-Datei eine PIN enthalten. Die Rollen vorhandener Profile werden in der Benutzerverwaltung geändert.

| YAML-Feld | Bedeutung |
| --- | --- |
| `users[]` | `name`, `role`, `age`, `theme`, `color`, `avatar`, `paused` und optional `pin` für neue Profile |
| `chores[]` | `title`, `description`, `category`, `icon`, `points`, `missed_penalty`, `estimated_minutes`, `requires_approval`, `requires_photo`, `photo_source`, `auto_complete`. Eigene Aufgaben eines Profils verwenden `owner` und optional `owner_id`. |
| `chores[].schedules[]` | `assign_to`, `days`, `specific_date`, `start_date`, `end_date`, `recurrence_interval`, `recurrence_start`, `available_at`, `due_by`, `expiry`, `expiry_points`, `points_multiplier`, `assignment_type` und bei First-come `fcfs_group` |
| `rewards[]` | `name`, `description`, `icon`, `cost`, `stock`, `active`, `shareable`. Unter `assignments[]` weist `assign_to` ein Profil zu. `cost` überschreibt dessen Preis, `null` verwendet den Standardpreis. |
| `rewards[].limits` | `allowed_days` mit `sun` bis `sat` oder `daily`, `weekdays`, `weekends`. Eine leere Liste erlaubt alle Tage. `max_per_day` und `max_per_week` verwenden `0` für unbegrenzt. |
| `rewards[].pet_action`, `pet_item` | Aktionen unter dem Abschnitt **Bauernhof**. Unterstützt sind `feed`, `wash`, `treat`, `play`, `accessory`, `design`, `picture`, `character`, `gift`, `playdate`, `restyle` und `new_animal`. Für `accessory` und `character` enthält `pet_item` den Zubehör- oder Figuren-Schlüssel. |
| `streak_rewards[]` | `days`, `bonus_points`, `label` |
| `farm` | `enabled`, `mode` mit `classic`, `separate` oder `progress`, `death_days` mit `0` oder `2` bis `60`. Bei aktiviertem Bauernhof werden fehlende Standardaktionen und Standardartikel einschließlich Waschen ergänzt. |
| `family_tablet` | `idle_seconds` mit `0`, `15`, `20`, `30`, `60`, `120` oder `300`, `color_mode` mit `auto`, `light`, `dark`, `system` oder `time`, `backdate_days` mit `0`, `1` (Standard), `2`, `3` oder `7`. |
| `settings`, `ai` | Allgemeine Einstellungen wie `base_url`, `leaderboard_enabled`, `ai_photo_review`, `ai_auto_approve`, `ai_auto_approve_threshold`, `ai_weekly_summary` und `tts_voice`. Zugangsdaten sowie `auth` und `webhooks` werden separat in den Servereinstellungen verwaltet. |

Der Export enthält `origin` und die zugehörigen `id`-Felder. Lasse diese Angaben beim Überarbeiten eines Exports stehen. Gruppierte Zeitpläne enthalten `ids` in der Reihenfolge Sonntag bis Samstag. Referenzen auf Profile können `assign_to_id` enthalten. Beim ersten Import einer älteren Datei oder aus einer anderen Installation verwendet OpenChore eindeutige Namen, Zeitpläne und Meilensteinschwellen zur Zuordnung. Mehrdeutige Einträge klärst du in der Vorschau. Ältere Dateien mit `settings.pets_enabled`, `settings.family_pet_mode`, `settings.family_pet_achievements` oder `settings.family_tablet_preferences` werden ebenfalls erkannt.

Eine vollständige Exportdatei lässt sich als `config.yaml` beim ersten Start einer leeren Installation verwenden. Richte eine PIN für mindestens ein Administratorprofil oder die gewünschte Anmeldung separat ein. Der Export enthält die Einrichtung. Für die Wiederherstellung von Buchungen, Erledigungen und lokalen Medien verwende die ZIP-Sicherung und übernimm die Servereinstellungen separat.

## OpenChore auf einem Android-Handy

Öffne die Verwaltung über die Heimnetzadresse, die auch das Handy erreicht. Unter **Verwaltung → Einstellungen → Tablet & Darstellung → OpenChore auf dem Handy** findest du einen QR-Code zur Profilauswahl. Scanne ihn mit dem Handy und wähle in Chrome **Zum Startbildschirm hinzufügen**. Das App-Icon und der QR-Code öffnen immer die Profilauswahl. Für den Tablet-Start gelten die vorhandenen Anmeldeeinstellungen.

Für die Installation als App verwende eine feste, im Heimnetz auflösbare HTTPS-Adresse mit einem Zertifikat, dem Android vertraut. Ein lokaler Reverse-Proxy kann HTTPS übernehmen. Beschränke den Zugriff auf das Heimnetz durch die Netz- und Firewall-Konfiguration. Der Workflow benötigt keine Weiterleitung von Internet-Ports. Über HTTP kann Chrome eine Startbildschirm-Verknüpfung anbieten.

Wenn der Heimserver nicht erreichbar ist, zeigt die App einen Hinweis mit **Erneut versuchen**. Erledigungen werden erst nach Bestätigung durch den Server angezeigt. Die Offline-Seite speichert ausschließlich ihren eigenen Text und keine Familiendaten.

Unter **Verwaltung → Kinderübersicht** stehen die offenen Freigaben und Bestätigungen, die Aufgaben mit Nachtrag am angezeigten Tag und die letzte gespeicherte Sicherung zusammen.

## Erledigungen nachtragen

In der **Wochenansicht** einen vergangenen Tag wählen. Über **Vorherige Woche** ist auch am Montag der Vortag erreichbar. Kinder können standardmäßig Aufgaben vom Vortag nachtragen. Unter **Verwaltung → Einstellungen → Tablet & Darstellung** stehen deaktiviert, 1, 2, 3 und 7 Kalendertage zur Auswahl. Die Verwaltung kann in der Kinderübersicht über das Aufgabendatum auch ältere Erledigungen korrigieren.

Nachträge sind beim ursprünglichen Aufgabendatum als **Nachgetragen** gekennzeichnet. Bei gemeinsamen Aufgaben bestätigen die Beteiligten ihre Mitarbeit. Foto- und Elternfreigaben gelten weiter. Punkte und Tierpunkte folgen den Regeln für den gewählten Tag. Versäumnisabzüge werden ausgeglichen, sobald die Aufgabe genehmigt ist. Ein tagesweiter Punktabzug wird ausgeglichen, wenn alle Pflicht- und Routineaufgaben des Tages erledigt oder entschuldigt sind. Ein geschlossener Serientag kann einen Meilenstein auslösen, auch wenn dieser erst an einem späteren Tag der wieder verbundenen Serie erreicht wird.

## Elternprofile und Aufgabenteilnahme

Unter **Verwaltung → Personen** steuert **Am Aufgabensystem teilnehmen** die Teilnahme eines Administrators. Standardmäßig bleibt sie aktiv. Reine Verwaltungskonten melden sich in der Profilauswahl über **Verwaltung** mit der bestehenden Authentifizierung an. Bestehende Buchungen, Aufgaben und Erledigungen bleiben erhalten. Im YAML kennzeichnet `users[].admin_only: true` ein reines Verwaltungskonto. ZIP-Backups übernehmen auch die gespeicherten Teilnahmeunterbrechungen.

## Ferienplan

Unter **Verwaltung → Einstellungen → Aufgaben → Ferienplan** gibst du den letzten Schultag und den letzten Ferientag an. Am letzten Schultag gilt der reguläre Plan. Der Ferienplan beginnt am folgenden Kalendertag und gilt bis einschließlich zum letzten Ferientag. Unter **Aufgaben zuordnen** legst du fest, welche Aufgaben **immer**, **nur außerhalb der Ferien** oder **nur in den Ferien** gelten. Bestehende und neue Aufgaben gelten standardmäßig immer. Die vollständige Pause eines Profils bleibt für Krankheit oder Abwesenheit verfügbar.

Ein Ferienplan wählt aus den bestehenden Zeitplänen aus. Am ersten Tag nach den Ferien gilt automatisch wieder der reguläre Plan. Ausgeblendete Aufgaben zählen weder für Punktefreigaben und Serien noch als Versäumnis. Aktive Aufgaben bringen weiterhin die vorgesehenen Punkte und Tierpunkte.

Bei flexiblen Aufgaben läuft das gleiche Zeitfenster mit dem gleichen Erledigungsziel weiter. Nur aktive Tage sind verfügbar. Falls ein Teil des Fensters ausfällt, gilt sein letzter aktiver Tag als Frist. Ein vollständig inaktives Fenster zählt nicht. Offene Freigaben bleiben bearbeitbar.

Ein ZIP-Backup übernimmt den Ferienplan samt Zuordnungen. Der YAML-Export überträgt ihn derzeit nicht. Änderungen am Ferienplan löschen keine Erledigungen oder Buchungen. Wenn du bereits vergangene Ferienzeiten änderst, kann sich die Aufgabenansicht für diese Tage ändern.

## Vollständige Datensicherung und Serverumzug

Unter **Verwaltung → Einstellungen → Datensicherung** erstellt **Jetzt sichern** eine vollständige ZIP-Sicherung im persistenten Sicherungsverzeichnis. OpenChore erstellt die SQLite-Kopie über die SQLite-Backup-API. Das ZIP enthält Profile mit PIN-Hashes, Erledigungen, beide Punktebücher, Einlösungen, Serien und Bauernhofdaten samt Bildern und lokalem TTS-Audio. Das Manifest enthält Anwendungsstand, Erstellungsdatum, beide Migrationsstände sowie SHA-256-Prüfsummen für die enthaltenen Dateien. Alte Sicherungen, temporäre Dateien und Webhook-Zustellprotokolle werden ausgelassen. Das ZIP ist unverschlüsselt und enthält vertrauliche Familiendaten.

Zur Wiederherstellung ein ZIP auswählen, prüfen und die angezeigte Vorschau bestätigen. OpenChore akzeptiert bis zu 512 MiB ZIP-Größe und 2 GiB entpackte Daten. Es prüft Dateinamen, Typen, Prüfsummen, SQLite-Integrität und Datenbankschema. Beide Migrationsstände dürfen höchstens dem installierten Anwendungsstand entsprechen. Unterstützte ältere Schemata werden vor dem Austausch migriert. Nach der Bestätigung stoppt der laufende API-Prozess. Der nächste Prozess legt eine Sicherung des vorherigen Stands an, tauscht Datenbank und Medien aus und lässt Schreibzugriffe erst nach erfolgreichem Abschluss oder Rollback wieder zu. Nach der Wiederherstellung ist eine erneute Anmeldung erforderlich, auch wenn der Server ein festes Sitzungsgeheimnis verwendet.

### Auf einen anderen Server umziehen

1. Auf dem bisherigen Server das ZIP herunterladen. Auf dem Zielserver eine kompatible OpenChore-Version mit leerem Datenvolume starten. Die Zielinstallation beim ersten Start ohne YAML-Startdaten starten.
2. Im Einrichtungsassistenten des Zielservers **Vorhandenes Backup wiederherstellen** wählen. Das ZIP hochladen, die Vorschau prüfen und die Wiederherstellung bestätigen. Dieser Weg ist nur bei einer vollständig leeren Installation verfügbar. Nach der Einrichtung ist die Wiederherstellung über die Verwaltung möglich und erfordert eine Administratoranmeldung.
3. Nach dem Neustart mit einem wiederhergestellten Profil anmelden.

`config.yaml`, Umgebungsvariablen, TLS-Schlüssel, Reverse-Proxy-Einstellungen, DNS und die öffentliche URL gehören zur Serverkonfiguration. OIDC-Anbieter benötigen ihre neuen Redirect-URLs und gegebenenfalls ein separat eingerichtetes Client-Secret. Bei einem Haushalt mit ausschließlicher OIDC-Anmeldung muss der Anbieter auf dem Zielserver vor der ersten Anmeldung eingerichtet sein. AI- und TTS-Zugangsdaten, Webhook-Ziele, Discord sowie der Freundes-Hub werden separat konfiguriert. Exportierte ausgehende Webhooks und Aufgabentrigger sind deaktiviert. Erstelle API-Tokens und externe Trigger-URLs neu und verknüpfe Freundesfamilien erneut. Profil-PINs bleiben erhalten.

### Automatische Sicherungen

Automatische Sicherungen sind standardmäßig deaktiviert. Wähle täglich oder wöchentlich sowie Uhrzeit und Aufbewahrung in Tagen. Die Uhrzeit richtet sich nach der Zeitzone des Servers. Die Woche beginnt am Montag. Verpasste Läufe werden im aktuellen Tag oder in der aktuellen Woche nachgeholt, sobald der Server wieder läuft. Die Aufbewahrungsregel gilt für automatische Sicherungen. Manuelle Sicherungen und Sicherungen vor einer Wiederherstellung bleiben zur manuellen Verwaltung erhalten.

Die Liste zeigt vollständig geschriebene Sicherungen mit Datum, Uhrzeit, Größe und Art. Die neuesten Sicherungen stehen oben. Auch gültige OpenChore-ZIPs, die direkt in das Sicherungsverzeichnis kopiert wurden, erscheinen in der Liste. **Herunterladen** liefert das gespeicherte ZIP. **Wiederherstellen** prüft das gespeicherte ZIP und öffnet die Vorschau zur Bestätigung. **Löschen** verlangt ebenfalls eine Bestätigung. Für alle Aktionen ist eine Administratoranmeldung erforderlich.

Die ZIP-Dateien liegen im Verzeichnis `backups/` neben der Datenbank, mit Docker Compose unter `/data/backups/`. Das Datenvolume muss beschreibbar sein und während einer Wiederherstellung genügend Platz für den aktuellen und den neuen Stand, die entpackten Medien und die Sicherung haben. Betreibe pro Datenvolume einen OpenChore-API-Prozess. Die YAML-Konfiguration überträgt weiterhin die Einrichtung. ZIP-Sicherungen enthalten zusätzlich die gespeicherten Familiendaten und Medien.

## Daten und Prüfung

Die Family Edition erweitert die Datenbank beim Start additiv. Die [Migrationsübersicht im Projektkontext](PROJECT-CONTEXT.md#6-datenbankmigrationen-und-upgrade) beschreibt die beiden Versionsreihen, die aktuellen Versionen und die Upgrade-Prüfungen.

Eine sofort gültige Erledigung, eine Freigabe und eine Entschuldigung speichern die Änderung, die Serienberechnung und eine gegebenenfalls fällige Serienprämie gemeinsam in einer SQLite-Transaktion. Scheitert die Buchung, kann der Vorgang nach dem Rollback erneut versucht werden. Die App zahlt keinen Meilenstein für einen Tag vor dem Aktivierungsdatum nach. Das Wiederherstellen einer bereits freigegebenen Erledigung aktualisiert die Serie ohne neue Prämie. Eine bereits gebuchte Prämie lässt sich separat in der Aktivität rückgängig machen. Webhooks werden nach dem Commit versendet.

Lokale Prüfungen bleiben auf betroffene Komponenten beschränkt. Unter Windows können die bestehenden Vitest-Suites `tokens.test.ts` und `forms.test.ts` an der Umwandlung von Datei-URLs scheitern. Die bestehende i18n-Suite erwartet Englisch als erkannte Umgebungssprache. Die Playwright-Serverstartbefehle setzen eine POSIX-Shell voraus. Die vollständigen Suites und Image-Builds laufen in GitHub Actions unter Linux.

## Erste Testinstallation

Der [Family-Edition-Workflow](../.github/workflows/build-family-edition.yml) veröffentlicht API und Web nach erfolgreichen Go-, Vitest- und Playwright-Läufen. Für einen reproduzierbaren Test beide Images aus `ghcr.io/derlbear/openchore/api` und `ghcr.io/derlbear/openchore/web` mit demselben `sha-<vollständiger Commit-Hash>` wählen. Die Basis-Compose-Datei verweist weiterhin auf die Original-Images.

Die Testinstanz in einem getrennten Debian-LXC oder auf einem anderen Docker-Host mit eigenem `/data` betreiben. Für den Upgrade-Test eine konsistente Kopie der Schema-32-Datenbank sowie der benötigten Medien aus einer Sicherung einsetzen. Vor und nach dem Start Benutzer, Aufgaben, Erledigungen, Punktesalden, Belohnungen und Einlösungen vergleichen. Ein vorhandenes Sitzungsgeheimnis oder eine OIDC-Konfiguration gehören in die private Testumgebung. Bei einer Rückkehr zu den alten Images auch den gesicherten Datenstand dieser Version wiederherstellen.

## Flexible Zeiträume und Gemeinschaftsaufgaben

Öffne unter **Verwaltung → Aufgaben** die Zeitpläne einer Aufgabe und wähle **Zeitraum oder Gemeinschaftsaufgabe hinzufügen**. Ein Zeitraum wiederholt sich täglich oder im Abstand von einer bis zwölf Wochen. Wochen beginnen montags in der Zeitzone des Servers. Bei mehrwöchigen Zeiträumen kann ein Montag als Anker angegeben werden. Anfang und Ende sind inklusive. Die Tage müssen im selben Wiederholungszyklus liegen. Pro Zeitraum lassen sich bis zu 20 Erledigungen vorgeben. Freitag bis Sonntag mit dem Ziel 1 ist eine mögliche Einstellung. Für zweimal Gießen pro Woche wählst du Montag bis Sonntag und das Ziel 2.

**Individuell** führt den Fortschritt für jedes Kind getrennt. Bei **Wer zuerst kommt** teilen sich die ausgewählten Kinder das Ziel und nur das ausführende Kind erhält die Punkte für seine Erledigung. Bei **Gemeinsam** startet ein Kind eine Erledigung und die anderen bestätigen ihre Mitarbeit. Unter **Freigaben** können Eltern die noch offenen Bestätigungen übernehmen, die Erledigung freigeben, einzelne Teilnehmer bestätigen oder ausnehmen sowie eine Erledigung zurücknehmen. Eine Rücknahme bucht die zugehörigen normalen Punkte und Tierpunkte zurück. Der Tagesüberblick erlaubt Eltern außerdem, einzelne Profile für den Zeitraum zu entschuldigen. Bei einer erforderlichen Fotoprüfung kann das ausführende Kind das Foto direkt auf seinem Gerät hochladen.

Die Tages- und Wochenansichten zeigen den Zeitraum und seinen Fortschritt. Die Punkte einer Routine oder Bonusaufgabe richten sich pro Kind nach den Regeln am Erledigungstag. Flexible Aufgaben halten die Tagesfreigabe anderer Aufgaben frei. Für Serien und mögliche Versäumnisse zählt ihr letzter erlaubter Tag. Eine offene Freigabe verhindert einen vorzeitigen Abzug. Optionale Aufgaben können ohne Erledigung verfallen. Die Berichte erfassen genehmigte Erledigungen am Arbeitstag und fehlende Pflicht- oder Routineerledigungen am Ende des Zeitraums.

Die Fork-Migration `004` ergänzt Zeitpläne, Teilnahmebestätigungen und stabile Identitäten für Zeiträume und einzelne Erledigungen. Die vollständige SQLite-Sicherung erfasst diese Daten. Ein beendeter Zeitplan bleibt für historische Ansichten erhalten. Wenn ein Zeitplan bereits Erledigungen oder Entschuldigungen hat, beende ihn zum Ende seines laufenden Zeitraums und lege für geänderte Teilnehmer oder Fristen einen neuen Zeitplan an.

Unter `chores[].family_plans` unterstützt YAML die Felder `mode` mit `individual`, `fcfs` oder `joint`, `weeks` mit `0` für täglich, `anchor`, `active_from`, `first_day`, `last_day`, `target` und `members`. Die Tagesnummern beginnen bei null für Montag. Jedes Mitglied gibt `assign_to` und `points` an. Exportierte IDs können bei der Zuordnung wiederverwendet werden. Die Importvorschau zeigt neue Pläne, Änderungen an bisher unbenutzten Plänen oder einen Konflikt, falls die vorhandene Historie die Änderung verhindert. Ein YAML-Import übernimmt Zeitpläne und die Vollsicherung übernimmt zusätzlich die Erledigungshistorie.

Für API und MCP gibt es eigene Endpunkte und Werkzeuge für die Zeitpläne und Gruppenaktionen. Vor einer neuen Erledigung liefert die Aufgabenabfrage die Identität des Zeitraums und den nächsten Erledigungsplatz. Weitere Bestätigungen beziehen sich auf die konkrete Erledigungs-ID.
