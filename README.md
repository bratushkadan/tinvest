# tinvest

Клиент T‑Invest REST API на Go 1.22 и новее. Читает каталог активов, портфель, историю исполненных операций, дивиденды и календарь купонов. [Поддерживаемые методы и контракты](docs/scope.md).

## Стоимость портфеля

```sh
tinvest --version
tinvest portfolio-value --all-accounts --redact-amounts
tinvest portfolio-value --all-accounts --account-type iis
tinvest portfolio-value --all-accounts --as-of 2025-12-31 --output-file valuation.json
```

Команда суммирует обычные брокерские счета и ИИС. Инвесткопилка исключена. Флаг `--all-accounts` отменяет ограничение `TINVEST_ACCOUNT_ID`. Поле `totalAmountPortfolio` на верхнем уровне содержит общий итог в RUB, в элементах `items` — стоимость каждого счёта. Все значения передаются десятичными строками. Флаг `--redact-amounts` оставляет только метаданные. Без него файл содержит финансовые данные.

Без даты CLI запрашивает текущий портфель (`estimated=false`). С `--as-of YYYY-MM-DD` CLI оценивает портфель на конец завершённого дня по Москве (`estimated=true`). Это приближённая оценка по истории операций и последним дневным свечам за 90 дней. При остановке торгов цена может быть устаревшей. Для облигаций учитываются номинал и НКД на дату. Для долларового номинала дополнительно запрашивается публичный курс ЦБ РФ без токена и данных счёта.

Исторический расчёт поддерживает рублёвые операции с акциями, облигациями и фондами. Он учитывает отдельные корпоративные действия, включая дробления и консолидацию, но не является полным реестром таких событий. CLI сверяет восстановленные позиции и деньги с текущим портфелем, для закрытых счетов проверяет нулевой остаток при закрытии. При расхождении, неподдерживаемых операциях или отсутствии котировок команда возвращает ошибку без частичного итога.

## CLI и навык для агента

Для авторизации достаточно **`TINVEST_TOKEN`**. Задайте токен с доступом на чтение без префикса `Bearer` в окружении процесса, который запускает CLI или агента. В zsh его можно ввести скрыто для текущего терминала.

```zsh
read -rs 'TINVEST_TOKEN?Токен T-Invest: '
export TINVEST_TOKEN
echo
```

CLI проверяет TLS-сертификат API с помощью системных корневых сертификатов и встроенного [Russian Trusted Root CA](https://gu-st.ru/content/lending/russian_trusted_root_ca_pem.crt). Сертификат встраивается при сборке только в CLI. Системное хранилище и настройки Go-библиотеки не меняются.

Запускайте команды из корня репозитория. Для отдельного бинарника выполните `go install ./cmd/tinvest` и добавьте каталог установки Go в PATH.

```sh
go run ./cmd/tinvest --help
go run ./cmd/tinvest portfolio
go run ./cmd/tinvest assets --query SBER
go run ./cmd/tinvest deposits --all-time --account-type brokerage --redact-amounts
go run ./cmd/tinvest withdrawals --all-time --account-type iis --redact-amounts
go run ./cmd/tinvest operations --type INPUT,DIV_EXT --all-time --redact-amounts
go run ./cmd/tinvest payouts --from 2026-01-01 --to 2026-03-31
go run ./cmd/tinvest taxes --from 2026-01-01 --to 2026-03-31
go run ./cmd/tinvest trades --from 2026-01-01 --to 2026-03-31
go run ./cmd/tinvest fees --from 2026-01-01 --to 2026-03-31
```

CLI выводит JSON. Обе даты включены. По умолчанию используются календарные дни Москвы, другой часовой пояс задаётся флагом `--tz`, например `--tz UTC`.

По умолчанию CLI получает счета через [GetAccounts](https://developer.tbank.ru/invest/api/users-service-get-accounts). Для истории он учитывает доступные счета, включая закрытые, если они действовали в запрошенный период. При ошибке запроса отдельного счёта CLI завершится с ошибкой без частичных итогов. Для текущего портфеля исключаются закрытые счета. [Инвесткопилка не поддерживает GetPortfolio](https://developer.tbank.ru/invest/services/operations/head-operations) и попадает в `skipped`.

- `accounts` показывает список с настоящими ID. Отчёты используют псевдонимы `account-1`, `account-2` и т. д. Нумерация зависит от состава счетов.
- Необязательная переменная `TINVEST_ACCOUNT_ID` ограничивает отчёт одним счётом с меткой `selected`. Флаг `--all-accounts` отменяет фильтр на один запуск.
- Для истории операций `--all-time` заменяет обе даты. CLI получает дату открытия каждого счёта через GetAccounts и читает историю до закрытия или текущего момента интервалами до 360 дней с курсорной пагинацией. Фильтр `--account-type iis` или `--account-type brokerage` работает также для accounts и portfolio. История включает доступные закрытые счета.
- `deposits` и `withdrawals` выбирают только денежные INPUT и OUTPUT. `operations` без фильтра возвращает все типы. Флаг `--type` можно повторять и задавать списком через запятую, префикс OPERATION_TYPE_ необязателен.
- В `payouts` поле `destination` принимает значения `external` для DIV_EXT (на карту), `brokerage` для DIVIDEND и COUPON, `unknown` для остальных выплат. Повторный взнос после внешней выплаты отражается отдельно как INPUT.
- `--redact-amounts` в истории убирает денежные значения, цены, количества и итоги, включая вложенные налоги. Даты и идентификаторы операций остаются видимыми. `--output-file ПУТЬ` записывает JSON в новый файл с правами 0600 без вывода в stdout. Без флага скрытия файл содержит полные данные.
- `payouts` показывает фактические выплаты и строки `taxes`, для которых однозначно определена родительская выплата на том же счёте. Налоги без такой связи попадают в `unmatchedTaxes`. Итоги включают обе группы. За пределами выбранного периода совпадения не ищутся.
- В `taxes` итог охватывает все налоговые операции, в `payouts` только налоги по дивидендам и купонам. По каждой валюте `netPaid` равен списаниям `withheld` за вычетом зачислений `credited`. Оба отчёта могут содержать одни и те же удержания. Суммы операций передаются точными десятичными строками.
- `assets` возвращает страницу каталога и общее число совпадений. Доступны `--limit` и `--offset`. Команды `asset`, `dividends` и `coupons` принимают идентификаторы из каталога, подробности есть в `--help`.

Для [навыка Codex](skills/tinvest/SKILL.md) создайте ссылку один раз из корня проекта, если навык ещё не установлен.

```sh
mkdir -p "${CODEX_HOME:-$HOME/.codex}/skills"
ln -s "$PWD/skills/tinvest" "${CODEX_HOME:-$HOME/.codex}/skills/tinvest"
```

Навык запускает `tinvest` из `PATH` агента. Установите бинарник командой `go install ./cmd/tinvest` и добавьте каталог установки в `PATH` агента. Пример запроса в новой сессии Codex — «$tinvest, покажи выплаты с налогами по всем счетам за прошлый месяц».

## Пример вызова библиотеки для одного счёта

Задайте переменные окружения `TINVEST_TOKEN` с токеном, `TINVEST_ACCOUNT_ID` с ID счёта и `TINVEST_ASSET_UID` с UID актива. Для календарей задайте `TINVEST_SHARE_ID` и `TINVEST_BOND_ID` с UID инструмента или FIGI акции и облигации соответственно.

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"tinvest"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	client, err := tinvest.NewClient(os.Getenv("TINVEST_TOKEN"))
	if err != nil {
		return err
	}
	ctx := context.Background()
	accountID := os.Getenv("TINVEST_ACCOUNT_ID")
	to := time.Now().UTC()
	from := to.AddDate(-1, 0, 0)

	assets, err := client.GetAssets(ctx)
	if err != nil {
		return err
	}
	asset, err := client.GetAssetBy(ctx, os.Getenv("TINVEST_ASSET_UID"))
	if err != nil {
		return err
	}
	portfolio, err := client.GetPortfolio(ctx, accountID)
	if err != nil {
		return err
	}

	types := append(tinvest.TradeTypes(), tinvest.BrokerFeeTypes()...)
	types = append(types, tinvest.IncomeTypes()...)
	types = append(types, tinvest.TaxTypes()...)
	operations, err := client.GetOperations(ctx, accountID, from, to, types...)
	if err != nil {
		return err
	}
	dividends, err := client.GetDividends(ctx, os.Getenv("TINVEST_SHARE_ID"), from, to)
	if err != nil {
		return err
	}
	coupons, err := client.GetBondCoupons(ctx, os.Getenv("TINVEST_BOND_ID"), from, to)
	if err != nil {
		return err
	}

	fmt.Printf("Активов %d, выбранный актив %s, позиций %d, операций %d, дивидендов %d, купонов %d\n",
		len(assets), asset.Name, len(portfolio.Positions), len(operations), len(dividends), len(coupons))
	return nil
}
```

## Как читать данные

- `GetAssets` возвращает базовый каталог API без фьючерсов и опционов. Для `GetAssetBy` используйте `Asset.UID`. Для календарей используйте `AssetInstrument.UID` или `AssetInstrument.FIGI`.
- `GetDividends` фильтрует события по дате фиксации реестра (`RecordDate`). Дата выплаты хранится в `PaymentDate`. `GetBondCoupons` фильтрует по дате выплаты (`CouponDate`). Оба метода возвращают суммы на одну бумагу. Проведённые по конкретному счёту выплаты ищите в `GetOperations` с `IncomeTypes()`.
- `GetOperations` получает все страницы частично и полностью исполненных операций. Вызов без списка типов возвращает все типы. У сделки и отдельной операции комиссии может совпадать `ID`. При учёте комиссии за сделку учитывайте её один раз, сверяя поле `Commission` с отдельной операцией.
- `TaxTypes()` отбирает удержания, возвраты и корректировки, которые брокер отразил в истории счёта. Налоговую базу и итоговую сумму налога сверяйте по документам брокера.
