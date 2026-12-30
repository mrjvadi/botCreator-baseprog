package currency

import "strings"

// countryCurrency maps an ISO-3166-1 alpha-2 country code to its
// (primary, official) ISO-4217 currency code — standard, stable reference
// data, not something derived from this platform's own sources. Lets a
// caller say {"symbol":"bitcoin","country":"TR"} instead of having to
// already know Turkey uses "TRY"; resolved once here, then fed into the
// exact same convert.go path a caller-supplied "currency" already uses
// (see resolveCurrencyOrCountry) — no separate conversion logic, and no
// guessing at a currency for a country not listed here (unknown code is a
// request error, same as convert.go's own "unknown currency" case).
//
// Currency-union members (euro-zone, CFA franc zones, ECCU, ...) all map
// to that shared currency, not a defunct national one. A handful of
// countries/territories with more than one circulating currency list the
// single de-facto or official one (e.g. Panama: USD, Cuba: CUP).
var countryCurrency = map[string]string{
	"AD": "EUR", "AE": "AED", "AF": "AFN", "AG": "XCD", "AI": "XCD",
	"AL": "ALL", "AM": "AMD", "AO": "AOA", "AR": "ARS", "AS": "USD",
	"AT": "EUR", "AU": "AUD", "AW": "AWG", "AZ": "AZN",
	"BA": "BAM", "BB": "BBD", "BD": "BDT", "BE": "EUR", "BF": "XOF",
	"BG": "BGN", "BH": "BHD", "BI": "BIF", "BJ": "XOF", "BM": "BMD",
	"BN": "BND", "BO": "BOB", "BR": "BRL", "BS": "BSD", "BT": "BTN",
	"BW": "BWP", "BY": "BYN", "BZ": "BZD",
	"CA": "CAD", "CD": "CDF", "CF": "XAF", "CG": "XAF", "CH": "CHF",
	"CI": "XOF", "CK": "NZD", "CL": "CLP", "CM": "XAF", "CN": "CNY",
	"CO": "COP", "CR": "CRC", "CU": "CUP", "CV": "CVE", "CY": "EUR",
	"CZ": "CZK",
	"DE": "EUR", "DJ": "DJF", "DK": "DKK", "DM": "XCD", "DO": "DOP",
	"DZ": "DZD",
	"EC": "USD", "EE": "EUR", "EG": "EGP", "ER": "ERN", "ES": "EUR",
	"ET": "ETB",
	"FI": "EUR", "FJ": "FJD", "FM": "USD", "FR": "EUR",
	"GA": "XAF", "GB": "GBP", "GD": "XCD", "GE": "GEL", "GH": "GHS",
	"GI": "GIP", "GL": "DKK", "GM": "GMD", "GN": "GNF", "GQ": "XAF",
	"GR": "EUR", "GT": "GTQ", "GW": "XOF", "GY": "GYD",
	"HK": "HKD", "HN": "HNL", "HR": "EUR", "HT": "HTG", "HU": "HUF",
	"ID": "IDR", "IE": "EUR", "IL": "ILS", "IN": "INR", "IQ": "IQD",
	"IR": "IRR", "IS": "ISK", "IT": "EUR",
	"JM": "JMD", "JO": "JOD", "JP": "JPY",
	"KE": "KES", "KG": "KGS", "KH": "KHR", "KI": "AUD", "KM": "KMF",
	"KN": "XCD", "KP": "KPW", "KR": "KRW", "KW": "KWD", "KY": "KYD",
	"KZ": "KZT",
	"LA": "LAK", "LB": "LBP", "LC": "XCD", "LI": "CHF", "LK": "LKR",
	"LR": "LRD", "LS": "LSL", "LT": "EUR", "LU": "EUR", "LV": "EUR",
	"LY": "LYD",
	"MA": "MAD", "MC": "EUR", "MD": "MDL", "ME": "EUR", "MG": "MGA",
	"MH": "USD", "MK": "MKD", "ML": "XOF", "MM": "MMK", "MN": "MNT",
	"MR": "MRU", "MT": "EUR", "MU": "MUR", "MV": "MVR", "MW": "MWK",
	"MX": "MXN", "MY": "MYR", "MZ": "MZN",
	"NA": "NAD", "NE": "XOF", "NG": "NGN", "NI": "NIO", "NL": "EUR",
	"NO": "NOK", "NP": "NPR", "NR": "AUD", "NU": "NZD", "NZ": "NZD",
	"OM": "OMR",
	"PA": "USD", "PE": "PEN", "PG": "PGK", "PH": "PHP", "PK": "PKR",
	"PL": "PLN", "PS": "ILS", "PT": "EUR", "PW": "USD", "PY": "PYG",
	"QA": "QAR",
	"RO": "RON", "RS": "RSD", "RU": "RUB", "RW": "RWF",
	"SA": "SAR", "SB": "SBD", "SC": "SCR", "SD": "SDG", "SE": "SEK",
	"SG": "SGD", "SI": "EUR", "SK": "EUR", "SL": "SLE", "SM": "EUR",
	"SN": "XOF", "SO": "SOS", "SR": "SRD", "SS": "SSP", "ST": "STN",
	"SV": "USD", "SY": "SYP", "SZ": "SZL",
	"TD": "XAF", "TG": "XOF", "TH": "THB", "TJ": "TJS", "TL": "USD",
	"TM": "TMT", "TN": "TND", "TO": "TOP", "TR": "TRY", "TT": "TTD",
	"TV": "AUD", "TW": "TWD", "TZ": "TZS",
	"UA": "UAH", "UG": "UGX", "US": "USD", "UY": "UYU", "UZ": "UZS",
	"VA": "EUR", "VC": "XCD", "VE": "VES", "VN": "VND", "VU": "VUV",
	"WS": "WST",
	"YE": "YER",
	"ZA": "ZAR", "ZM": "ZMW", "ZW": "ZWL",
}

// currencyForCountry resolves an ISO-3166-1 alpha-2 country code to its
// ISO-4217 currency code, "" if unrecognized — never guessed, see the
// package doc comment above.
func currencyForCountry(country string) (string, bool) {
	code, ok := countryCurrency[strings.ToUpper(strings.TrimSpace(country))]
	return code, ok
}
