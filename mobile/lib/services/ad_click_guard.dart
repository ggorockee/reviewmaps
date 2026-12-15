import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'ad_service.dart';

/// 한 기기의 하루 광고 클릭 수를 세어, 너무 많으면 그날은 광고를 더 보여주지 않는다.
///
/// 짧은 시간에 같은 기기에서 클릭이 몰리면 AdMob이 무효 트래픽으로 볼 수 있다
/// (2026-12-07 한 기기가 앱 오프닝 광고 107회 클릭).
/// 모든 광고 형식(앱 오프닝·배너·네이티브)의 클릭을 합쳐서 센다.
class AdClickGuard extends ChangeNotifier {
  static final AdClickGuard _instance = AdClickGuard.create();
  factory AdClickGuard() => _instance;

  @visibleForTesting
  AdClickGuard.create({
    DateTime Function()? now,
    void Function(String adFormat, int clicks)? onLimitReached,
  })  : _now = now ?? DateTime.now,
        _onLimitReached = onLimitReached ?? _logLimitReached;

  /// 하루에 허용하는 클릭 수. 이 수를 넘으면 그날은 광고를 막는다.
  static const int maxClicksPerDay = 3;

  static const String _dateKey = 'ad_click_guard_date';
  static const String _countKey = 'ad_click_guard_count';

  final DateTime Function() _now;
  final void Function(String adFormat, int clicks) _onLimitReached;

  String _date = '';
  int _count = 0;

  /// 오늘 더는 광고를 요청하거나 표시하면 안 되는지 (기기 날짜가 바뀌면 풀림)
  bool get isBlocked => _date == _today && _count > maxClicksPerDay;

  String get _today {
    final now = _now();
    return '${now.year}-${now.month}-${now.day}';
  }

  /// 저장된 오늘의 클릭 수를 불러온다. 광고를 요청하기 전에 부른다.
  Future<void> load() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      _date = prefs.getString(_dateKey) ?? '';
      _count = prefs.getInt(_countKey) ?? 0;
    } catch (e) {
      debugPrint('[AdClickGuard] 클릭 수 불러오기 실패: $e');
    }
  }

  /// 광고 클릭을 한 번 센다. 허용 수를 처음 넘는 순간 화면의 광고에 알린다.
  Future<void> registerClick(String adFormat) async {
    final today = _today;
    if (_date != today) {
      _date = today;
      _count = 0;
    }
    _count++;
    final count = _count;

    if (count == maxClicksPerDay + 1) {
      _onLimitReached(adFormat, count);
      notifyListeners();
    }

    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString(_dateKey, today);
      await prefs.setInt(_countKey, count);
    } catch (e) {
      debugPrint('[AdClickGuard] 클릭 수 저장 실패: $e');
    }
  }

  static void _logLimitReached(String adFormat, int clicks) {
    AdService().logUserAction('ad_click_limit_reached', {
      'ad_format': adFormat,
      'clicks': clicks,
    });
  }
}
