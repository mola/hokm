/// Gregorian to Jalali conversion for the tournament calendar.
///
/// The arithmetic is the standard 33-year cycle algorithm, valid for the dates
/// this app shows. Keeping it here avoids a dependency for one screen.
class JalaliDate {
  const JalaliDate(this.year, this.month, this.day);

  final int year;
  final int month;
  final int day;

  static const List<String> monthNames = [
    'فروردین',
    'اردیبهشت',
    'خرداد',
    'تیر',
    'مرداد',
    'شهریور',
    'مهر',
    'آبان',
    'آذر',
    'دی',
    'بهمن',
    'اسفند',
  ];

  static JalaliDate fromGregorian(DateTime g) {
    const gdm = [0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334];
    final gy = g.year;
    final gm = g.month;
    final gd = g.day;

    final gy2 = gm > 2 ? gy + 1 : gy;
    var days = 355666 +
        365 * gy +
        (gy2 + 3) ~/ 4 -
        (gy2 + 99) ~/ 100 +
        (gy2 + 399) ~/ 400 +
        gd +
        gdm[gm - 1];

    var jy = -1595 + 33 * (days ~/ 12053);
    days %= 12053;
    jy += 4 * (days ~/ 1461);
    days %= 1461;
    if (days > 365) {
      jy += (days - 1) ~/ 365;
      days = (days - 1) % 365;
    }

    final int jm;
    final int jd;
    if (days < 186) {
      jm = 1 + days ~/ 31;
      jd = 1 + days % 31;
    } else {
      jm = 7 + (days - 186) ~/ 30;
      jd = 1 + (days - 186) % 30;
    }
    return JalaliDate(jy, jm, jd);
  }

  String get monthName => monthNames[(month - 1).clamp(0, 11)];

  /// "۲۱ آذر ۱۴۰۵ — ۱۸:۳۰"
  String formatWithTime(DateTime moment) {
    final local = moment.toLocal();
    final hh = local.hour.toString().padLeft(2, '0');
    final mm = local.minute.toString().padLeft(2, '0');
    return '${toPersianDigits(day)} $monthName ${toPersianDigits(year)} — '
        '${toPersianDigits(hh)}:${toPersianDigits(mm)}';
  }
}

const Map<String, String> _faDigits = {
  '0': '۰',
  '1': '۱',
  '2': '۲',
  '3': '۳',
  '4': '۴',
  '5': '۵',
  '6': '۶',
  '7': '۷',
  '8': '۸',
  '9': '۹',
};

/// Latin digits to Persian ones, the way prices and dates are printed.
String toPersianDigits(Object value) {
  final raw = value.toString();
  final out = StringBuffer();
  for (final ch in raw.split('')) {
    out.write(_faDigits[ch] ?? ch);
  }
  return out.toString();
}
