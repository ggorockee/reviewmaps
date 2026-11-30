import 'dart:io';
import 'package:firebase_core/firebase_core.dart';
import 'package:flutter/foundation.dart';
import 'package:google_mobile_ads/google_mobile_ads.dart';
import 'package:firebase_analytics/firebase_analytics.dart';
import 'package:app_tracking_transparency/app_tracking_transparency.dart';

/// AdMob 광고 서비스
/// Google 및 Apple 정책에 위반되지 않으면서 수익화를 최적화
class AdService {
  static final AdService _instance = AdService._internal();
  factory AdService() => _instance;
  AdService._internal();

  // AdMob 앱 ID (참조용 - ios/Runner/Info.plist 및 AndroidManifest.xml에서 설정)
  // 주의: 앱 ID와 광고 단위 ID는 반드시 같은 AdMob 계정(pub-8516861197467665)이어야 함
  // Android: ca-app-pub-8516861197467665~2285990824
  // iOS: ca-app-pub-8516861197467665~7038364871

  // 광고 단위 ID
  static const String _androidBannerAdId = 'ca-app-pub-8516861197467665/1456124881';
  static const String _iosBannerAdId = 'ca-app-pub-8516861197467665/3701755096';
  static const String _androidNativeAdId = 'ca-app-pub-8516861197467665/4499546031';
  static const String _iosNativeAdId = 'ca-app-pub-8516861197467665/7720891152';

  // 테스트용 광고 단위 ID (개발 시 사용)
  static const String _testBannerAdId = 'ca-app-pub-3940256099942544/6300978111';
  static const String _testNativeAdId = 'ca-app-pub-3940256099942544/2247696110';

  // Firebase Analytics 안전 접근 (Firebase 미초기화 환경에서도 크래시 방지)
  FirebaseAnalytics? get _safeAnalytics =>
      Firebase.apps.isNotEmpty ? FirebaseAnalytics.instance : null;

  Future<void> _logAnalyticsEvent(
    String name, [
    Map<String, Object>? parameters,
  ]) async {
    try {
      await _safeAnalytics?.logEvent(name: name, parameters: parameters);
    } catch (_) {}
  }

  // 광고 상태 관리
  bool _isTrackingPermissionGranted = false;

  /// AdMob 초기화
  Future<void> initialize() async {
    try {
      // AdMob 초기화
      await MobileAds.instance.initialize();

      // 참고: iOS 추적 권한(ATT)은 여기서 요청하지 않음
      // main()은 첫 화면이 그려지기 전이라 iOS가 팝업을 무시할 수 있으므로
      // 스플래시 화면에서 requestTrackingAuthorizationIfNeeded()로 요청

      // Firebase Analytics 이벤트 로깅
      await _logAnalyticsEvent('ad_service_initialized', {
        'platform': Platform.isIOS ? 'ios' : 'android',
        'tracking_permission': _isTrackingPermissionGranted ? 'granted' : 'denied',
      });

      if (kDebugMode) print('[AdService] AdMob 초기화 완료');
    } catch (e) {
      if (kDebugMode) print('[AdService] AdMob 초기화 실패: $e');
      await _logAnalyticsEvent('ad_service_init_error', {'error': e.toString()});
    }
  }

  /// iOS 첫 실행처럼 아직 추적 권한(ATT) 응답 전인지 확인
  ///
  /// 응답 전이면 스플래시에서 ATT 팝업을 먼저 마친 뒤 광고 SDK를 초기화해
  /// 첫 오프닝/배너/네이티브 요청부터 승인된 IDFA가 실리도록 한다.
  Future<bool> isTrackingAuthorizationPending() async {
    if (!Platform.isIOS) return false;
    try {
      final status = await AppTrackingTransparency.trackingAuthorizationStatus;
      return status == TrackingStatus.notDetermined;
    } catch (_) {
      return false;
    }
  }

  /// 앱 시작 시 추적 권한 요청 (플랫폼별 처리)
  ///
  /// - iOS 14.5+: App Tracking Transparency 시스템 팝업 요청
  ///   앱이 활성 상태(첫 프레임 이후)일 때만 팝업이 표시되므로 스플래시에서 호출
  /// - Android: ATT에 해당하는 시스템 팝업 없음
  ///   (AD_ID 권한은 매니페스트에 선언, 맞춤 광고 여부는 기기 설정에서 사용자가 관리)
  Future<void> requestTrackingAuthorizationIfNeeded() async {
    if (!Platform.isIOS) return;
    await _requestTrackingPermission();
  }

  /// iOS App Tracking Transparency 권한 요청 (앱 업데이트 시 중복 방지)
  Future<void> _requestTrackingPermission() async {
    try {
      // 직전 시스템 팝업(알림 권한 등)이 닫힌 직후에는 앱이 아직 inactive 상태일 수 있어
      // 잠시 대기 후 요청해야 ATT 팝업이 무시되지 않음
      await Future.delayed(const Duration(milliseconds: 500));

      final status = await AppTrackingTransparency.trackingAuthorizationStatus;
      
      // 이미 결정된 상태면 권한 요청하지 않음 (중복 방지)
      if (status == TrackingStatus.notDetermined) {
        final newStatus = await AppTrackingTransparency.requestTrackingAuthorization();
        _isTrackingPermissionGranted = newStatus == TrackingStatus.authorized;
        
        await _logAnalyticsEvent('tracking_permission_requested', {
          'status': _isTrackingPermissionGranted ? 'granted' : 'denied',
        });
      } else {
        _isTrackingPermissionGranted = status == TrackingStatus.authorized;

        await _logAnalyticsEvent('tracking_permission_status', {
          'status': _isTrackingPermissionGranted ? 'granted' : 'denied',
          'already_determined': 'yes',
        });
      }
    } catch (e) {
      if (kDebugMode) print('[AdService] 추적 권한 확인 실패: $e');
    }
  }

  /// 플랫폼별 배너 광고 ID 반환
  String get bannerAdId {
    // 개발 환경에서는 테스트 광고 사용
    if (_isDebugMode()) {
      return _testBannerAdId;
    }
    
    return Platform.isIOS ? _iosBannerAdId : _androidBannerAdId;
  }

  /// 플랫폼별 네이티브 광고 ID 반환
  String get nativeAdId {
    // 개발 환경에서는 테스트 광고 사용
    if (_isDebugMode()) {
      return _testNativeAdId;
    }
    
    return Platform.isIOS ? _iosNativeAdId : _androidNativeAdId;
  }

  /// 디버그 모드 확인
  /// kDebugMode를 사용하여 자동으로 디버그/릴리즈 구분
  bool _isDebugMode() {
    return kDebugMode; // 디버그 빌드에서는 테스트 광고, 릴리즈에서는 실제 광고
  }

  /// 배너 광고 클릭 이벤트 로깅
  Future<void> logBannerAdClick() async {
    await _logAnalyticsEvent('banner_ad_clicked', {'ad_unit_id': bannerAdId});
  }

  /// 네이티브 광고 클릭 이벤트 로깅
  Future<void> logNativeAdClick() async {
    await _logAnalyticsEvent('native_ad_clicked', {'ad_unit_id': nativeAdId});
  }

  /// 광고 수익 이벤트 로깅
  Future<void> logAdRevenue({
    required String adType,
    required double revenue,
    required String currency,
  }) async {
    await _logAnalyticsEvent('ad_revenue', {
      'ad_type': adType,
      'revenue': revenue,
      'currency': currency,
    });
  }

  /// 앱 세션 시작 이벤트 로깅
  Future<void> logSessionStart() async {
    await _logAnalyticsEvent('app_session_start', {
      'platform': Platform.isIOS ? 'ios' : 'android',
      'tracking_permission': _isTrackingPermissionGranted ? 'granted' : 'denied',
    });
  }

  /// 앱 세션 종료 이벤트 로깅
  Future<void> logSessionEnd() async {
    await _logAnalyticsEvent('app_session_end', {
      'platform': Platform.isIOS ? 'ios' : 'android',
    });
  }

  /// 스크린 뷰 이벤트 로깅
  Future<void> logScreenView(String screenName) async {
    try {
      await _safeAnalytics?.logScreenView(screenName: screenName);
    } catch (_) {}
  }

  /// 사용자 행동 이벤트 로깅
  Future<void> logUserAction(String action, Map<String, dynamic> parameters) async {
    await _logAnalyticsEvent(
      action,
      parameters.map((key, value) => MapEntry(key, value as Object)),
    );
  }
}
