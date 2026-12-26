import 'package:intl/intl.dart';

/// Currency metadata - mirrors CURRENCY_META in react/src/api.js and the
/// `currencies` map in backend-go/auth.go.
class CurrencyMeta {
  final String symbol;
  final String locale; // BCP-47 as the backend sends it, e.g. "id-ID"
  const CurrencyMeta(this.symbol, this.locale);
}

const Map<String, CurrencyMeta> currencyMeta = {
  'IDR': CurrencyMeta('Rp', 'id-ID'),
  'USD': CurrencyMeta(r'$', 'en-US'),
  'EUR': CurrencyMeta('€', 'de-DE'),
  'GBP': CurrencyMeta('£', 'en-GB'),
  'SGD': CurrencyMeta(r'S$', 'en-SG'),
  'MYR': CurrencyMeta('RM', 'ms-MY'),
  'JPY': CurrencyMeta('¥', 'ja-JP'),
  'AUD': CurrencyMeta(r'A$', 'en-AU'),
  'INR': CurrencyMeta('₹', 'en-IN'),
};

/// "id-ID" -> "id_ID" (intl style).
String intlLocale(String bcp47) => bcp47.replaceAll('-', '_');

/// Groups an integer with the locale's separators ("1.250.000" for id-ID).
String groupDigits(int v, String bcp47) {
  try {
    final f = NumberFormat.decimalPattern(intlLocale(bcp47));
    f.maximumFractionDigits = 0;
    return f.format(v);
  } catch (_) {
    return NumberFormat.decimalPattern('en_US').format(v);
  }
}

/// Formats amounts the same way the web does (formatRupiah in api.js):
/// all amounts are stored as whole IDR, converted to the household currency
/// with the cached FX table, rounded, and printed as symbol + grouped digits
/// (no space: "Rp1.250.000", "$75"). When no rate is known for the chosen
/// currency it falls back to showing IDR rather than a wrong number.
class MoneyFormatter {
  final String currency;
  final Map<String, double> rates;

  const MoneyFormatter({this.currency = 'IDR', this.rates = const {'IDR': 1}});

  CurrencyMeta get _meta => currencyMeta[currency] ?? currencyMeta['IDR']!;

  double? get _rate {
    final r = rates[currency];
    if (r != null) return r;
    return currency == 'IDR' ? 1 : null;
  }

  /// Format an IDR amount in the household currency.
  String format(num idr) {
    final rate = _rate;
    final converted = rate != null ? idr * rate : idr;
    final v = converted.round();
    final meta = rate != null ? _meta : currencyMeta['IDR']!;
    final sign = v < 0 ? '-' : '';
    return '$sign${meta.symbol}${groupDigits(v.abs(), meta.locale)}';
  }

  /// The currency amounts are typed in: the household's when it can be
  /// converted, otherwise IDR.
  String get inputCurrency => _rate != null && currencyMeta.containsKey(currency) ? currency : 'IDR';

  /// What to send as `currency` with a typed amount (null = IDR).
  String? get sendCurrency => inputCurrency == 'IDR' ? null : inputCurrency;

  /// Prefill text for editing a stored IDR amount in [inputCurrency].
  String inputText(int idr) {
    if (idr == 0) return '';
    if (inputCurrency == 'IDR') return '$idr';
    final v = idr * _rate!;
    if (_wholeUnitCurrencies.contains(inputCurrency)) return '${v.round()}';
    final s = v.toStringAsFixed(2);
    return s.endsWith('.00') ? s.substring(0, s.length - 3) : s;
  }

  /// Parses text typed in [inputCurrency].
  num? parseInput(String text) => inputCurrency == 'IDR' ? parseAmount(text) : parseDecimalAmount(text);

  /// An amount as typed (in [inputCurrency]), for confirmations.
  String formatTyped(num v) => inputCurrency == 'IDR' ? idr(v) : formatOriginal(v, inputCurrency);

  /// Always IDR.
  static String idr(num v) {
    final r = v.round();
    final sign = r < 0 ? '-' : '';
    return '${sign}Rp${groupDigits(r.abs(), 'id-ID')}';
  }
}

/// Currencies shown without decimals. Everything else in [currencyMeta]
/// uses 2 decimals.
const Set<String> _wholeUnitCurrencies = {'IDR', 'JPY'};

/// True when an entry was typed in a currency other than IDR. NULL or IDR
/// means the amount is plain IDR and no original amount is shown.
bool isForeignEntry(String? currency) => currency != null && currency.isNotEmpty && currency != 'IDR';

/// Formats an amount in its own entry currency, with no FX conversion:
/// symbol + grouped digits in that currency's locale, e.g. "$12.50",
/// "€12,50", "¥1,200". Two decimals except JPY and IDR. Codes missing
/// from [currencyMeta] show as "CODE 12.50".
String formatOriginal(num amount, String code) {
  final meta = currencyMeta[code];
  final digits = _wholeUnitCurrencies.contains(code) ? 0 : 2;
  final sign = amount < 0 ? '-' : '';
  final locale = intlLocale(meta?.locale ?? 'en-US');
  String body;
  try {
    final f = NumberFormat.decimalPattern(locale)
      ..minimumFractionDigits = digits
      ..maximumFractionDigits = digits;
    body = f.format(amount.abs());
  } catch (_) {
    body = amount.abs().toStringAsFixed(digits);
  }
  final prefix = meta?.symbol ?? '$code ';
  return '$sign$prefix$body';
}

/// Parses an amount typed in a foreign currency, where decimals are allowed:
/// "12.50", "12,50", "1,250.50", "1.250,50" -> 12.5 / 1250.5. A single
/// separator followed by three digits is read as a thousands group ("1.250"
/// -> 1250). A leading currency symbol is ignored. Returns null for invalid
/// input. The IDR shorthand (k, rb, jt...) is not accepted here.
double? parseDecimalAmount(String input) {
  var s = input.trim().replaceAll(RegExp(r'\s+'), '');
  s = s.replaceFirst(RegExp(r'^[^\d-]+'), '');
  if (!RegExp(r'^-?\d[\d.,]*$').hasMatch(s)) return null;
  final lastDot = s.lastIndexOf('.');
  final lastComma = s.lastIndexOf(',');
  String normalized;
  if (lastDot >= 0 && lastComma >= 0) {
    // Both present: the one that comes last is the decimal separator.
    final decimal = lastDot > lastComma ? '.' : ',';
    final group = decimal == '.' ? ',' : '.';
    normalized = s.replaceAll(group, '').replaceAll(decimal, '.');
  } else if (lastDot >= 0 || lastComma >= 0) {
    final sep = lastDot >= 0 ? '.' : ',';
    final count = s.split(sep).length - 1;
    final tail = s.length - s.lastIndexOf(sep) - 1;
    normalized = count == 1 && tail != 3 ? s.replaceAll(sep, '.') : s.replaceAll(sep, '');
  } else {
    normalized = s;
  }
  return double.tryParse(normalized);
}

const Map<String, double> _suffix = {
  'k': 1e3, 'rb': 1e3, 'ribu': 1e3,
  'jt': 1e6, 'juta': 1e6, 'm': 1e6, 'mio': 1e6,
};

/// Parses what users type into an amount field (IDR, whole units):
///   "25000", "25.000", "25,000", "Rp 25.000" -> 25000
///   shorthand like the web's MoneyInput: "25k", "2rb", "1.5jt", "1,5jt" -> ...
/// Returns null for empty/invalid input.
int? parseAmount(String input) {
  final s = input.toLowerCase().replaceAll(RegExp(r'\s+'), '').replaceFirst(RegExp(r'^rp'), '');
  if (s.isEmpty) return null;
  final m = RegExp(r'^(-?\d+(?:[.,]\d+)?)(k|rb|ribu|jt|juta|m|mio)$').firstMatch(s);
  if (m != null) {
    final n = double.tryParse(m.group(1)!.replaceAll(',', '.'));
    if (n == null) return null;
    return (n * _suffix[m.group(2)!]!).round();
  }
  if (!RegExp(r'^-?[\d.,]+$').hasMatch(s)) return null;
  final digits = s.replaceAll(RegExp(r'[.,]'), '');
  return int.tryParse(digits);
}
