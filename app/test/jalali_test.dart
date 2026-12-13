import 'package:flutter_test/flutter_test.dart';
import 'package:hokm_app/util/jalali.dart';

void main() {
  test('Nowruz converts to the first day of Farvardin', () {
    // Nowruz 1403 was 20 March 2024.
    final j = JalaliDate.fromGregorian(DateTime(2024, 3, 20));
    expect(j.year, 1403);
    expect(j.month, 1);
    expect(j.day, 1);
  });

  test('a winter date lands in Azar', () {
    final j = JalaliDate.fromGregorian(DateTime(2026, 12, 12));
    expect(j.year, 1405);
    expect(j.month, 9);
    expect(j.day, inInclusiveRange(20, 22));
    expect(j.monthName, 'آذر');
  });

  test('digits are rendered in Persian', () {
    expect(toPersianDigits(250000), '۲۵۰۰۰۰');
    expect(toPersianDigits('1405/09/21'), '۱۴۰۵/۰۹/۲۱');
  });
}
