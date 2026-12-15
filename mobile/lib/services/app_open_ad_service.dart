import 'dart:async';
import 'dart:io';
import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:google_mobile_ads/google_mobile_ads.dart';
import 'package:firebase_analytics/firebase_analytics.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'ad_click_guard.dart';
import 'remote_config_service.dart';

/// App Open Ad 서비스
///
/// 앱 시작 및 포그라운드 복귀 시 표시되는 전체 화면 광고
///
/// **무효 트래픽 방지 정책**:
/// - 최소 간격 유지 (기본 4시간, Remote Config app_open_min_interval_hours)
/// - 한 기기의 하루 광고 클릭이 많으면 그날은 표시 안 함 ([AdClickGuard])
/// - 외부 페이지에 다녀온 직후에는 표시 안 함 ([openExternally])
/// - 광고 로드 실패 시 재시도 제한
class AppOpenAdService with WidgetsBindingObserver {
  static final AppOpenAdService _instance = AppOpenAdService._internal();
  factory AppOpenAdService() => _instance;
  AppOpenAdService._internal();

  // 광고 단위 ID
  static const String _androidAppOpenAdId = 'ca-app-pub-8516861197467665/9887604087';
  static const String _iosAppOpenAdId = 'ca-app-pub-8516861197467665/9780078288';

  // 테스트용 광고 단위 ID
  static const String _testAppOpenAdId = 'ca-app-pub-3940256099942544/9257395921';

  // SharedPreferences 키
  static const String _lastAdShownTimeKey = 'last_app_open_ad_shown_time';

  // 받은 광고의 유효 시간 (Google 정책: 4시간이 지난 앱 오프닝 광고는 표시할 수 없음)
  static const Duration _adLifetime = Duration(hours: 4);

  late final FirebaseAnalytics _analytics = FirebaseAnalytics.instance;

  AppOpenAd? _appOpenAd;
  bool _isAdLoaded = false;
  bool _isShowingAd = false;
  DateTime? _loadedAt;
  Completer<void>? _loading;
  bool _hasShownAdInSession = false;
  DateTime? _lastAdShownTime;
  int _loadAttempts = 0;
  static const int _maxLoadAttempts = 3;

  /// 실제로 백그라운드(paused/hidden)로 전환되었는지 여부
  /// - iOS 시스템 시트(Apple 로그인, 권한 팝업 등)는 inactive만 발생하므로 광고 대상 아님
  bool _wasInBackground = false;

  /// 외부 화면 이동 흐름(SNS 로그인 등) 진행 중 복귀 광고 억제 카운터
  int _resumeSuppressCount = 0;

  /// 외부 페이지로 나간 상태. 다음 복귀 한 번은 광고를 띄우지 않는다.
  bool _skipNextResume = false;

  /// 억제 해제 지연 시간 (resumed 이벤트가 작업 완료 직후 도착하는 경우 대비)
  static const Duration _suppressReleaseDelay = Duration(seconds: 2);

  /// App Open Ad 서비스 초기화
  Future<void> initialize() async {
    try {
      // 마지막 광고 표시 시간 로드
      await _loadLastAdShownTime();
      await AdClickGuard().load();

      // 앱 라이프사이클 리스너 등록
      WidgetsBinding.instance.addObserver(this);

      // 초기 광고 로드
      await loadAd();

      await _analytics.logEvent(
        name: 'app_open_ad_service_initialized',
        parameters: {
          'platform': Platform.isIOS ? 'ios' : 'android',
        },
      );

      if (kDebugMode) print('[AppOpenAdService] 초기화 완료');
    } catch (e) {
      if (kDebugMode) print('[AppOpenAdService] 초기화 실패: $e');
      await _analytics.logEvent(
        name: 'app_open_ad_service_init_error',
        parameters: {'error': e.toString()},
      );
    }
  }

  /// 플랫폼별 App Open Ad ID 반환
  String get _appOpenAdId {
    if (_isDebugMode()) {
      return _testAppOpenAdId;
    }
    return Platform.isIOS ? _iosAppOpenAdId : _androidAppOpenAdId;
  }

  /// 디버그 모드 확인
  bool _isDebugMode() {
    return kDebugMode;
  }

  /// 마지막 광고 표시 시간 로드
  Future<void> _loadLastAdShownTime() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final timestamp = prefs.getInt(_lastAdShownTimeKey);
      if (timestamp != null) {
        _lastAdShownTime = DateTime.fromMillisecondsSinceEpoch(timestamp);
      }
    } catch (e) {
      if (kDebugMode) print('[AppOpenAdService] 마지막 광고 표시 시간 로드 실패: $e');
    }
  }

  /// 마지막 광고 표시 시간 저장
  Future<void> _saveLastAdShownTime() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      await prefs.setInt(_lastAdShownTimeKey, DateTime.now().millisecondsSinceEpoch);
      _lastAdShownTime = DateTime.now();
    } catch (e) {
      if (kDebugMode) print('[AppOpenAdService] 마지막 광고 표시 시간 저장 실패: $e');
    }
  }

  /// 광고 표시 가능 여부 확인
  bool _canShowAd() {
    if (!_isEligible()) return false;

    // 광고가 로드되지 않았으면 표시하지 않음
    if (!_isAdLoaded || _appOpenAd == null) {
      if (kDebugMode) print('[AppOpenAdService] 광고가 로드되지 않음');
      return false;
    }

    return true;
  }

  /// 지금 앱 오프닝 광고를 보여줘도 되는 상태인지 (로드 여부와 무관)
  ///
  /// 보여줄 수 없을 때는 광고를 요청하지도 않아 버려지는 로드를 막는다.
  /// 최소 간격(기본 4시간)이 지나지 않았거나 현재 표시 중이면 요청·표시하지 않는다.
  bool _isEligible() {
    // Remote Config로 끈 경우
    if (!RemoteConfigService().showAppOpenAd) return false;

    // 오늘 이 기기의 광고 클릭이 너무 많은 경우
    if (AdClickGuard().isBlocked) return false;

    // 이미 전체화면 광고가 표시 중인 경우 중복 방지
    if (_isShowingAd) {
      if (kDebugMode) print('[AppOpenAdService] 이미 광고를 표시 중임');
      return false;
    }

    return intervalElapsed(
      lastShown: _lastAdShownTime,
      now: DateTime.now(),
      minInterval: RemoteConfigService().appOpenMinInterval,
    );
  }

  /// 마지막 표시 후 최소 간격이 지났는지
  @visibleForTesting
  static bool intervalElapsed({
    required DateTime? lastShown,
    required DateTime now,
    required Duration minInterval,
  }) {
    return lastShown == null || now.difference(lastShown) >= minInterval;
  }

  /// 받은 지 4시간이 지난 광고는 표시할 수 없으므로 버린다
  void _discardIfExpired() {
    final loadedAt = _loadedAt;
    if (_isShowingAd || loadedAt == null) return;
    if (DateTime.now().difference(loadedAt) < _adLifetime) return;
    _appOpenAd?.dispose();
    _clearAd();
    if (kDebugMode) print('[AppOpenAdService] 만료된 광고 폐기');
  }

  void _clearAd() {
    _appOpenAd = null;
    _isAdLoaded = false;
    _loadedAt = null;
  }

  /// App Open Ad 로드
  Future<void> loadAd() async {
    if (kDebugMode) print('[AppOpenAdService] 광고 로드 시작 (시도 횟수: $_loadAttempts/$_maxLoadAttempts)');

    // 보여줄 수 없는 상태면 요청하지 않음
    if (!_isEligible()) return;
    _discardIfExpired();

    // 이미 광고가 로드되어 있거나 로드 중이면 건너뜀
    if (_loading != null) return;
    if (_isAdLoaded && _appOpenAd != null) {
      if (kDebugMode) print('[AppOpenAdService] 광고가 이미 로드되어 있음');
      return;
    }

    // 로드 시도 횟수 제한
    if (_loadAttempts >= _maxLoadAttempts) {
      if (kDebugMode) print('[AppOpenAdService] 광고 로드 시도 횟수 초과');
      return;
    }

    _loadAttempts++;
    final loading = Completer<void>();
    _loading = loading;
    void finishLoading() {
      if (!loading.isCompleted) loading.complete();
      if (identical(_loading, loading)) _loading = null;
    }

    if (kDebugMode) print('[AppOpenAdService] App Open Ad 로드 요청 - Ad Unit ID: $_appOpenAdId');

    try {
      await AppOpenAd.load(
        adUnitId: _appOpenAdId,
        request: const AdRequest(),
        adLoadCallback: AppOpenAdLoadCallback(
          onAdLoaded: (ad) {
            _appOpenAd = ad;
            _isAdLoaded = true;
            _loadedAt = DateTime.now();
            finishLoading();
            _loadAttempts = 0; // 로드 성공 시 카운터 리셋

            // 광고 이벤트 리스너 설정
            _appOpenAd!.fullScreenContentCallback = FullScreenContentCallback(
              onAdShowedFullScreenContent: (ad) {
                _isShowingAd = true;
                _lastAdShownTime = DateTime.now();
                if (kDebugMode) print('[AppOpenAdService] 광고 표시 시작');
              },
              onAdClicked: (ad) => AdClickGuard().registerClick('app_open'),
              onAdDismissedFullScreenContent: (ad) {
                _isShowingAd = false;
                ad.dispose();
                // 4시간 최소 간격이 지난 뒤 포그라운드 복귀 시점에 다음 광고를 로드한다
                _clearAd();

                if (kDebugMode) print('[AppOpenAdService] 광고 닫힘');
              },
              onAdFailedToShowFullScreenContent: (ad, error) {
                _isShowingAd = false;
                ad.dispose();
                _clearAd();

                _analytics.logEvent(
                  name: 'app_open_ad_show_failed',
                  parameters: {
                    'error_code': error.code,
                    'error_message': error.message,
                  },
                );

                if (kDebugMode) print('[AppOpenAdService] 광고 표시 실패: ${error.message}');
              },
            );

            _analytics.logEvent(
              name: 'app_open_ad_loaded',
              parameters: {'ad_unit_id': _appOpenAdId},
            );

            if (kDebugMode) print('[AppOpenAdService] 광고 로드 완료');
          },
          onAdFailedToLoad: (error) {
            _clearAd();
            finishLoading();

            _analytics.logEvent(
              name: 'app_open_ad_load_failed',
              parameters: {
                'error_code': error.code,
                'error_message': error.message,
                'load_attempts': _loadAttempts,
              },
            );

            if (kDebugMode) print('[AppOpenAdService] 광고 로드 실패 ($_loadAttempts/$_maxLoadAttempts): ${error.message}');
          },
        ),
      );
    } catch (e) {
      finishLoading();
      if (kDebugMode) print('[AppOpenAdService] 광고 로드 중 오류: $e');
      await _analytics.logEvent(
        name: 'app_open_ad_load_error',
        parameters: {'error': e.toString()},
      );
    }
  }

  /// 진행 중인 로드가 끝나기를 최대 [timeout]만큼 기다림 (시작 화면에서 호출)
  Future<void> waitForLoad(Duration timeout) async {
    final loading = _loading;
    if (loading == null || !_isEligible()) return;
    await loading.future.timeout(timeout, onTimeout: () {});
  }

  /// App Open Ad 표시
  Future<void> showAdIfAvailable() async {
    _discardIfExpired();
    if (!_canShowAd()) {
      return;
    }

    // await 전에 표시 상태로 바꿔 시작 화면과 복귀 이벤트의 중복 표시를 막는다
    _isShowingAd = true;
    try {
      await _analytics.logEvent(
        name: 'app_open_ad_shown',
        parameters: {'ad_unit_id': _appOpenAdId},
      );

      await _appOpenAd!.show();

      // 광고 표시 완료 후 상태 업데이트
      _hasShownAdInSession = true;
      await _saveLastAdShownTime();

      if (kDebugMode) print('[AppOpenAdService] 광고 표시 완료');
    } catch (e) {
      _isShowingAd = false;
      if (kDebugMode) print('[AppOpenAdService] 광고 표시 실패: $e');
      await _analytics.logEvent(
        name: 'app_open_ad_show_error',
        parameters: {'error': e.toString()},
      );
    }
  }

  /// 앱 라이프사이클 변경 감지
  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.paused || state == AppLifecycleState.hidden) {
      _wasInBackground = true;
      return;
    }

    if (state == AppLifecycleState.resumed) {
      final bool wasInBackground = _wasInBackground;
      _wasInBackground = false;

      // 외부 페이지(신청 페이지 등)에 다녀온 복귀. 얼마나 머물렀든 이번 한 번은 광고 생략
      if (wasInBackground && _skipNextResume) {
        _skipNextResume = false;
        if (kDebugMode) print('[AppOpenAdService] 외부 페이지 복귀 - 광고 생략');
        return;
      }

      // 실제 백그라운드 복귀가 아니거나(시스템 시트/권한 팝업),
      // SNS 로그인 등 사용자가 의도한 외부 이동에서 돌아온 경우 광고 표시 안 함
      if (!wasInBackground || _resumeSuppressCount > 0) {
        if (kDebugMode) print('[AppOpenAdService] 복귀 광고 생략 (background=$wasInBackground, suppress=$_resumeSuppressCount)');
        return;
      }

      // 포그라운드 복귀 시 광고 표시. 준비된 광고가 없으면 다음 복귀를 위해 로드
      showAdIfAvailable().then((_) => loadAd());
    }
  }

  /// 외부 페이지를 열고, 다음에 앱으로 돌아올 때 한 번은 App Open 광고를 띄우지 않는다.
  ///
  /// 브라우저를 여는 작업은 페이지를 띄우자마자 끝나므로 [runWithoutResumeAd]로 감싸면
  /// 사용자가 페이지를 보는 동안 억제가 풀린다. 그래서 복귀할 때까지 표시를 남겨 둔다.
  /// [open]이 false를 돌려주면(열지 못함) 표시를 지운다.
  Future<bool> openExternally(Future<bool> Function() open) async {
    _skipNextResume = true;
    var opened = false;
    try {
      opened = await open();
      return opened;
    } finally {
      if (!opened) _skipNextResume = false;
    }
  }

  /// 다음 복귀 광고를 생략할 상태인지
  @visibleForTesting
  bool get skipsNextResume => _skipNextResume;

  /// 외부 앱/화면으로 이동했다 돌아오는 작업 동안 App Open 광고를 억제
  ///
  /// SNS 로그인(카카오톡, Google, Apple), 외부 인증처럼 돌아온 뒤에 끝나는 작업에 쓴다.
  /// 브라우저로 페이지만 열 때는 [openExternally]를 쓴다. 사용자가 의도한 흐름에서
  /// 복귀 직후 전면 광고가 노출되는 것을 방지 (UX 및 AdMob App Open 광고 정책 준수)
  Future<T> runWithoutResumeAd<T>(Future<T> Function() action) async {
    _resumeSuppressCount++;
    try {
      return await action();
    } finally {
      Future.delayed(_suppressReleaseDelay, () {
        if (_resumeSuppressCount > 0) _resumeSuppressCount--;
      });
    }
  }

  /// 세션 리셋
  void resetSession() {
    _hasShownAdInSession = false;
    if (kDebugMode) print('[AppOpenAdService] 세션 리셋 완료');
  }

  /// 리소스 정리
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _appOpenAd?.dispose();
    _clearAd();
    _isShowingAd = false;
  }

  /// 현재 세션에서 광고를 표시했는지 확인
  bool get hasShownAdInSession => _hasShownAdInSession;

  /// 광고 로드 상태 확인
  bool get isAdLoaded => _isAdLoaded;

  /// 광고 표시 중인지 확인
  bool get isShowingAd => _isShowingAd;
}
