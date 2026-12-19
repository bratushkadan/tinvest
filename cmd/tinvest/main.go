package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode"

	"tinvest"
)

const help = `Использование: tinvest <команда> [параметры]

  version | --version | -v                       Версия сборки
  portfolio-value [--as-of ДАТА] [--all-accounts]  Сумма брокерских счетов и ИИС в RUB
  assets [--query ТЕКСТ] [--limit 50] [--offset 0]   Поиск по каталогу активов
  asset --id UID                                  Карточка актива
  accounts                                        Список счетов
  portfolio [--all-accounts]                      Портфель
  deposits | withdrawals                          Денежные пополнения | выводы
  operations [--type INPUT,DIV_EXT]               Операции по типам или все
  payouts --from ДАТА --to ДАТА [--tz ЗОНА] [--all-accounts]
                                                  Выплаты
  taxes --from ДАТА --to ДАТА [--tz ЗОНА] [--all-accounts]
                                                  Налоговые операции
  trades --from ДАТА --to ДАТА [--tz ЗОНА] [--all-accounts]
                                                  Покупки и продажи
  fees --from ДАТА --to ДАТА [--tz ЗОНА] [--all-accounts]
                                                  Брокерские комиссии
  dividends --instrument UID/FIGI --from ДАТА --to ДАТА [--tz ЗОНА]
                                                  Дивиденды по инструменту
  coupons --instrument UID/FIGI --from ДАТА --to ДАТА [--tz ЗОНА]
                                                  Купоны по облигации

Для истории операций: --from ДАТА --to ДАТА либо --all-time (с открытия счёта).
  --account-type brokerage|iis     Фильтр счетов, также для accounts и portfolio
  --redact-amounts                 Скрыть суммы, цены и итоги в истории и portfolio-value
  --output-file ПУТЬ               Сохранить JSON в новый файл вместо stdout
Даты в формате YYYY-MM-DD, обе границы включены. Зона по умолчанию Europe/Moscow.
Для поиска без ограничения количества используйте --limit 0.
Токен читается из TINVEST_TOKEN. По умолчанию отчёты охватывают все доступные счета.
TINVEST_ACCOUNT_ID ограничивает отчёт одним счётом. Флаг --all-accounts отменяет это ограничение.`

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	err := run(ctx, os.Args[1:], os.Getenv, os.Stdout)
	cancel()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, getenv func(string) string, stdout io.Writer, opts ...tinvest.Option) error {

	showHelp := func() error {
		_, err := fmt.Fprintln(stdout, help)
		return err
	}

	if len(args) == 0 || (len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h" || args[0] == "-help")) {
		return showHelp()
	}

	command := args[0]
	if len(args) == 1 && (command == "version" || command == "--version" || command == "-v") {
		v := "(devel)"
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
			v = info.Main.Version
		}
		_, err := fmt.Fprintln(stdout, "tinvest", v)
		return err
	}
	var asOf string
	var dated bool
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var opt historyOptions
	var output string
	flags.StringVar(&output, "output-file", "", "новый файл JSON")
	var query, id, fromDate, toDate, zone string
	var limit, offset int
	var accountScoped, needsDates, wantsHelp, allAccounts bool
	flags.BoolVar(&wantsHelp, "help", false, "справка")
	flags.BoolVar(&wantsHelp, "h", false, "справка")

	switch command {
	case "assets":
		flags.StringVar(&query, "query", "", "поисковый запрос")
		flags.IntVar(&limit, "limit", 50, "максимальное число записей")
		flags.IntVar(&offset, "offset", 0, "число пропускаемых записей")
	case "asset":
		flags.StringVar(&id, "id", "", "UID актива")
	case "accounts":
	case "portfolio-value":
		accountScoped = true
		flags.Func("as-of", "дата оценки по Москве", func(s string) error { asOf, dated = s, true; return nil })
		flags.BoolVar(&opt.redact, "redact-amounts", false, "скрыть суммы")
	case "portfolio":
		accountScoped = true
	case "operations", "deposits", "withdrawals", "payouts", "taxes", "trades", "fees":
		if command == "operations" {
			flags.Func("type", "типы операций", opt.addTypes)
		}
		flags.BoolVar(&opt.allTime, "all-time", false, "с открытия")
		flags.BoolVar(&opt.redact, "redact-amounts", false, "скрыть суммы")
		accountScoped, needsDates = true, true
	case "dividends", "coupons":
		needsDates = true
		flags.StringVar(&id, "instrument", "", "UID или FIGI инструмента")
	default:
		return fmt.Errorf("неизвестная команда %q. Используйте --help", command)
	}
	if accountScoped || command == "accounts" {
		flags.StringVar(&opt.kind, "account-type", "", "тип счёта")
	}
	if accountScoped {
		flags.BoolVar(&allAccounts, "all-accounts", false, "все доступные счета")
	}
	if needsDates {
		flags.StringVar(&fromDate, "from", "", "начальная дата")
		flags.StringVar(&toDate, "to", "", "конечная дата")
		flags.StringVar(&zone, "tz", "Europe/Moscow", "часовой пояс IANA")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return fmt.Errorf("%s: %w", command, err)
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("%s: лишние позиционные аргументы", command)
	}

	if wantsHelp {
		return showHelp()
	}

	if limit < 0 || offset < 0 {
		return errors.New("--limit и --offset должны быть неотрицательными")
	}
	if command == "asset" && !validID(id) {
		return errors.New("--id должен содержать UID актива без пробелов")
	}
	if (command == "dividends" || command == "coupons") && !validID(id) {
		return errors.New("--instrument должен содержать UID или FIGI инструмента без пробелов")
	}
	var from, to time.Time
	switch opt.kind {
	case "brokerage", "ACCOUNT_TYPE_TINKOFF":
		opt.kind = "ACCOUNT_TYPE_TINKOFF"
	case "iis", "ACCOUNT_TYPE_TINKOFF_IIS":
		opt.kind = "ACCOUNT_TYPE_TINKOFF_IIS"
	case "":
	default:
		return errors.New("--account-type: укажите brokerage или iis")
	}
	if opt.allTime {
		if fromDate != "" || toDate != "" {
			return errors.New("--all-time несовместим с --from и --to")
		}
		to = time.Now().UTC()
	} else if needsDates {
		var err error
		from, to, err = dateRange(fromDate, toDate, zone)
		if err != nil {
			return err
		}
	}

	if dated {
		_, end, err := dateRange(asOf, asOf, "Europe/Moscow")
		if err != nil || !end.Before(time.Now()) {
			return errors.New("--as-of: укажите завершившийся день YYYY-MM-DD по Москве")
		}
		to = end
	}
	var accountID string
	if accountScoped && !allAccounts {
		accountID = getenv("TINVEST_ACCOUNT_ID")
		if accountID != "" && !validID(accountID) {
			return errors.New("TINVEST_ACCOUNT_ID должен содержать ID счёта без пробелов")
		}
	}
	token := getenv("TINVEST_TOKEN")
	if strings.TrimSpace(token) == "" {
		return errors.New("задайте TINVEST_TOKEN")
	}

	httpClient, err := apiHTTPClient()
	if err != nil {
		return err
	}
	opts = append([]tinvest.Option{tinvest.WithHTTPClient(httpClient)}, opts...)
	client, err := tinvest.NewClient(token, opts...)
	if err != nil {
		return err
	}
	var result any
	switch command {
	case "portfolio-value":
		result, err = portfolioValue(ctx, client, accountID, opt.kind, to, opt.redact)
		opt.redact = false // The valuation report omits amounts at construction time.
	case "assets":
		var assets []tinvest.Asset
		assets, err = client.GetAssets(ctx)
		if err == nil {
			result = filterAssets(assets, query, limit, offset)
		}
	case "asset":
		result, err = client.GetAssetBy(ctx, id)
	case "dividends":
		var dividends []tinvest.Dividend
		dividends, err = client.GetDividends(ctx, id, from, to)
		if dividends == nil {
			dividends = []tinvest.Dividend{}
		}
		result = dividends
	case "coupons":
		var coupons []tinvest.Coupon
		coupons, err = client.GetBondCoupons(ctx, id, from, to)
		if coupons == nil {
			coupons = []tinvest.Coupon{}
		}
		result = coupons
	default:
		result, err = accountReport(ctx, client, command, accountID, from, to, opt)
	}
	if err != nil {
		return err
	}
	return writeReport(stdout, output, result, opt.redact)
}

func validID(id string) bool {
	return id != "" && strings.IndexFunc(id, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) == -1
}

func dateRange(fromDate, toDate, zone string) (time.Time, time.Time, error) {
	if zone == "" || zone == "Local" {
		return time.Time{}, time.Time{}, errors.New("--tz должен содержать часовой пояс IANA")
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return time.Time{}, time.Time{}, errors.New("--tz должен содержать часовой пояс IANA")
	}
	from, err := time.Parse(time.DateOnly, fromDate)
	if err != nil || from.Year() == 0 {
		return time.Time{}, time.Time{}, errors.New("--from должен содержать дату YYYY-MM-DD")
	}
	to, err := time.Parse(time.DateOnly, toDate)
	if err != nil || to.Year() == 0 {
		return time.Time{}, time.Time{}, errors.New("--to должен содержать дату YYYY-MM-DD")
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, errors.New("--to должен быть не раньше --from")
	}

	start := startOfLocalDate(from, location)
	end := startOfLocalDate(to.AddDate(0, 0, 1), location).Add(-time.Nanosecond)
	if end.Before(start) || start.IsZero() || start.Year() < 1 || end.Year() > 9999 {
		return time.Time{}, time.Time{}, errors.New("интервал дат вне допустимого диапазона")
	}
	return start, end, nil
}

// date carries the civil date in UTC. Examine the zone's intervals around it
// so gaps and overlaps at midnight use the first valid instant of the day.
func startOfLocalDate(date time.Time, location *time.Location) time.Time {
	cursor := date.Add(-48 * time.Hour).In(location)
	for {
		_, zoneOffset := cursor.Zone()
		_, next := cursor.ZoneBounds()
		candidate := date.Add(-time.Duration(zoneOffset) * time.Second)
		if candidate.Before(cursor) {
			return cursor.UTC()
		}
		if next.IsZero() || candidate.Before(next) {
			return candidate
		}
		cursor = next
	}
}

type assetPage struct {
	Total  int             `json:"total"`
	Offset int             `json:"offset"`
	Items  []tinvest.Asset `json:"items"`
}

func filterAssets(assets []tinvest.Asset, query string, limit, offset int) assetPage {
	query = strings.ToLower(query)
	matches := make([]tinvest.Asset, 0)
	for _, asset := range assets {
		if matchesAsset(asset, query) {
			matches = append(matches, asset)
		}
	}

	start := min(offset, len(matches))
	count := len(matches) - start
	if limit > 0 {
		count = min(limit, count)
	}
	return assetPage{Total: len(matches), Offset: offset, Items: matches[start : start+count]}
}

func matchesAsset(asset tinvest.Asset, query string) bool {
	matches := func(value string) bool { return strings.Contains(strings.ToLower(value), query) }
	if matches(asset.Name) || matches(asset.UID) {
		return true
	}
	for _, instrument := range asset.Instruments {
		if matches(instrument.Ticker) || matches(instrument.FIGI) || matches(instrument.UID) {
			return true
		}
	}
	return false
}
