# Первая версия tinvest

Библиотека Go для чтения T‑Invest REST API. Пользователь передаёт токен, для запросов по счёту также его ID. Клиент получает каталог активов, карточку по UID, позиции портфеля, историю пополнений, выводов, исполненных покупок и продаж, брокерских комиссий, дивидендов, купонов и налогов. Для инструмента доступны события выплаты дивидендов и календарь купонов. Суммы, знак, валюта и связи операций сохраняются как в API. Расчёт налогов, выставление заявок и хранение данных вне первой версии.

Контракты [инструментов](https://developer.tbank.ru/invest/services/instruments/methods) и [операций](https://developer.tbank.ru/invest/services/operations/methods), [особенности истории](https://developer.tbank.ru/invest/services/operations/operations_problems).

## Сверка с REST API

| Метод | Входные данные | Результат |
| --- | --- | --- |
| [GetAccounts](https://developer.tbank.ru/invest/api/users-service-get-accounts) | Все статусы | Счета, даты открытия и закрытия, права доступа |
| [GetAssets](https://developer.tbank.ru/invest/api/instruments-service-get-assets) | Пустой объект, настройки API по умолчанию | Базовый каталог без фьючерсов и опционов |
| [GetAssetBy](https://developer.tbank.ru/invest/api/instruments-service-get-asset-by) | UID актива | Карточка и связанные инструменты |
| [GetPortfolio](https://developer.tbank.ru/invest/api/operations-service-get-portfolio) | ID счёта | Позиции и стоимость портфеля |
| GetCandles | UID и период | Последняя дневная цена закрытия для оценки на дату |
| BondBy, GetAccruedInterests | UID и дата | Валюта, исторический номинал и НКД |
| [GetOperationsByCursor](https://developer.tbank.ru/invest/api/operations-service-get-operations-by-cursor) | ID счёта, интервал, фильтр типов | Все страницы исполненных операций, включая частичное исполнение |
| [GetDividends](https://developer.tbank.ru/invest/api/instruments-service-get-dividends) | Идентификатор инструмента, интервал дат фиксации реестра | Дивиденды на одну бумагу |
| [GetBondCoupons](https://developer.tbank.ru/invest/api/instruments-service-get-bond-coupons) | Идентификатор инструмента, интервал дат выплат | Купоны на одну облигацию |
