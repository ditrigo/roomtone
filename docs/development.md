# Разработка

[English](development.en.md)

Проект содержит сервер в `apps/backend`, браузерный клиент в `apps/web`, Android-приложение в `apps/android` и контракт в `contracts/openapi.yaml`. Web-типы генерируются из контракта командой `npm run contract`. Android использует сериализуемые DTO с теми же полями. При изменении контракта обновляйте реализации и сквозные проверки.

## Проверки

```sh
cd apps/backend
go vet ./...
go test -race ./...

cd ../web
npm ci
npm run lint
npm test
npm run build

cd ../android
./gradlew :app:ktlintCheck :app:detekt :app:lintDebug :app:testDebugUnitTest :app:assembleRelease
```

Изолированный стенд использует реальные Caddy и Navidrome. Короткие синтетические треки и обложки генерируются только для тестов. Установите Docker Compose, FFmpeg, Python 3.12+, OpenSSL и Chromium для Playwright. Для проверки входа по QR установите `zbarimg` (в Ubuntu пакет `zbar-tools`). Без него локально пропускается только проверка декодирования QR. В CI она обязательна.

```sh
./scripts/test-stack up
python3 scripts/api-smoke.py
ROOMTONE_TEST_SLOW_UPLOAD=1 python3 scripts/test-imports.py
(cd apps/web && npx playwright install chromium && npm run test:e2e)
```

Команда `./scripts/test-empty-install` создаёт новый проект с пустой музыкой, проводит владельца от выбора файла в браузере до реального воспроизведения, делает копию во время другой отправки и открывает восстановленную библиотеку в браузере на втором сервере. Тест использует отдельные порты 18943 и 19543, отдельные каталоги данных и временные учётные записи.

Web стенда доступен на `https://localhost:18443`. Его CA находится в `.local/integration/caddy-root.crt`. API-проверка доверяет этому сертификату и проверяет изоляцию аккаунтов, HTTP Range, плейлисты, синхронизацию и статистику. Браузерные тесты проходят вход, поиск, реальное воспроизведение, перемотку, сохранение позиции и мобильный интерфейс.

Для инструментальной проверки запустите эмулятор Android API 35. Порт проверочного стенда открыт на loopback хоста. Тест длинной очереди использует адрес хоста `10.0.2.2`, остальные сценарии используют `adb reverse`.

```sh
(cd apps/android && ./gradlew --no-configuration-cache :app:connectedDebugAndroidTest \
  -Pandroid.testInstrumentationRunnerArguments.class=com.roomtone.app.PlaybackQueueFlowTest \
  -Pandroid.testInstrumentationRunnerArguments.roomtoneUrl=http://10.0.2.2:18082)
adb reverse tcp:18082 tcp:18082
(cd apps/android && ./gradlew --no-configuration-cache :app:connectedDebugAndroidTest \
  -Pandroid.testInstrumentationRunnerArguments.notClass=com.roomtone.app.PlaybackQueueFlowTest \
  -Pandroid.testInstrumentationRunnerArguments.roomtoneUrl=http://127.0.0.1:18082)
adb reverse --remove tcp:18082
./scripts/test-stack down
```

Для разработки Web отдельно можно запустить Go с `ROOMTONE_LISTEN=127.0.0.1:8080` и `ROOMTONE_SECURE_COOKIE=false`, задать URL доступного тестового Navidrome, путь к ключу и файлу SQLite, затем выполнить `npm run dev` в `apps/web`. Vite перенаправляет API на этот Go-процесс через прокси.

## Локализация

Английский содержит полный набор строк и используется, когда подходящего перевода нет. Русский поставляется как дополнительный язык. Web выбирает первый поддерживаемый язык из списка предпочтений браузера. Android использует языковые настройки приложения в Android 13 и новее и системные предпочтения на более ранних версиях.

- **Web.** Добавьте файл с кодом языка BCP 47 в [`apps/web/src/locales`](../apps/web/src/locales), например `es.ts` или `pt-BR.ts`. Возьмите ключи из `en.ts` и объявите словарь через `satisfies TranslationCatalog` по примеру `ru.ts`. Roomtone обнаружит файл при сборке и загрузит его только для подходящей локали. Региональный словарь наследует язык, затем английские строки.
- **Строки Web.** Присваивайте ключ по назначению строки, например `player.moveTrackUp`. Вызывайте `t` при отображении или выполнении действия. Передавайте значения именованными параметрами, например `t('common.playTitle', { title })`. Для счётчиков добавляйте целые фразы в `plurals` и используйте `plural`. Для дат и чисел используйте функции из `format.ts`. `npm test` проверяет параметры переводов, выбор языка и формы множественного числа.
- **Android.** Добавьте переводы в `apps/android/app/src/main/res/values-<код>/` и добавьте тег BCP 47 в `supportedLanguages` в `app/build.gradle.kts`. Gradle сгенерирует список языков для системных настроек. Английские строки находятся в `values/`. Используйте `stringResource` и `pluralStringResource`, сохраняйте позиционные параметры вроде `%1$s` и `%1$d`. Формы каждого счётчика переводятся вместе в `plurals.xml`. `:app:lintDebug` проверяет ресурсы и сообщает о пропущенных переводах.

Клиенты переводят известные ошибки по `Problem.code`. В Web переводы задаются в `errors` словаря. В Android код сопоставляется с ресурсом в `LocalizedFailure.kt`. Для остальных ошибок отображается английское сообщение API.

## Зависимости и лицензии

Go использует `go.sum`, Node использует `package-lock.json`, Android использует Gradle Wrapper с проверкой SHA-256 и `app/gradle.lockfile`. Для пересчёта используйте `./gradlew :app:dependencies --write-locks`. Серверные образы закреплены по digest. Перед обновлением проверьте изменения версий и лицензий, воспроизведите тестовый стенд и сравните результаты сканирования. Шрифты DM Sans и Space Grotesk распространяются по SIL OFL 1.1. Их тексты лицензий находятся в `apps/android/licenses` и в пакетах Fontsource. Navidrome запускается отдельным неизменённым образом и предоставляет публичный API. [Лицензия Navidrome](https://github.com/navidrome/navidrome/blob/master/LICENSE)

CI запускает `govulncheck`, `npm audit` и OSV-Scanner. `scripts/check-android-dependencies` сканирует пакеты конфигурации `releaseRuntimeClasspath`. Отдельный отчёт CI включает зависимости Gradle Lint, тестового раннера и других инструментов сборки.

Образ сервера включает уведомления о компонентах по адресам `/third-party-web.txt`, `/third-party-go.txt` и `/third-party-audio.txt`. Последний файл перечисляет FFmpeg и библиотеки декодера из закреплённого образа, их версии, лицензии и источники. APK содержит лицензии шрифтов и уведомления о компонентах под Apache 2.0.

## Синтетический каталог

Сформируйте отдельный набор из 2 600 коротких FLAC с уникальными исполнителями и альбомами.

```sh
./scripts/make-catalog-test-library /path/to/empty-fixture/music
```

Подключите его как `MUSIC_DIR` отдельного Compose-проекта и дождитесь сканирования. Для Android запустите `CatalogFlowTest` с адресом тестового порта в `roomtoneScaleUrl`. Если учётные данные отличаются от тестовых по умолчанию, укажите `roomtoneScaleUsername` и `roomtoneScalePassword` в аргументах инструментального раннера.


## Проверка обновления из архива

Запустите `python3 scripts/test-package.py` для проверки двух архивов без загрузки образов. Для полного сценария нужен локальный тег предыдущего выпуска с поддержкой установочного пакета. Команда `./scripts/test-upgrade v0.1.12` собирает оба образа, запускает реестр на loopback, проверяет обновление и восстанавливает предыдущий выпуск в отдельном Compose-проекте. Нужны свободные порты 18780 и 18743.

Общие ответы для Go, Android и Web находятся в contracts/examples. Для сравнения экранов запустите `ROOMTONE_LAYOUT_SHOTS=1 npm --prefix apps/web run test:e2e -- layout.spec.ts` на работающем стенде.
