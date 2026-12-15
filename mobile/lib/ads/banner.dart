import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:google_mobile_ads/google_mobile_ads.dart';
import 'package:mobile/services/consent_service.dart';
import 'package:mobile/services/remote_config_service.dart';

import '../services/ad_click_guard.dart';
import '../services/ad_service.dart';

/// 하단 탭바 바로 위에 고정되는 적응형 배너 광고 (Anchored Adaptive Banner)
/// ============================================================
/// - Google 권장 고정형 적응형 배너 크기 사용 (화면 폭 전체, 높이 ~50~60dp)
/// - 홈·알림 탭에서만 노출하고 지도 탭에서는 숨겨 지도 조작성 보호
/// - 로드 실패 또는 Remote Config 비활성화 시 높이 0으로 완전히 접힘
/// ============================================================
class AnchoredBannerAdWidget extends StatefulWidget {
  const AnchoredBannerAdWidget({super.key});

  @override
  State<AnchoredBannerAdWidget> createState() => _AnchoredBannerAdWidgetState();
}

class _AnchoredBannerAdWidgetState extends State<AnchoredBannerAdWidget> {
  final AdService _adService = AdService();

  BannerAd? _bannerAd;
  AdSize? _adSize;
  bool _isLoaded = false;
  bool _isFailed = false;
  bool _loadRequested = false;

  @override
  void initState() {
    super.initState();
    AdClickGuard().addListener(_hideAd);
  }

  /// 오늘 광고 클릭이 너무 많으면 표시 중인 배너를 내린다
  void _hideAd() {
    _bannerAd?.dispose();
    _bannerAd = null;
    if (mounted) setState(() => _isFailed = true);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (!_loadRequested) {
      _loadRequested = true;
      _loadAd();
    }
  }

  Future<void> _loadAd() async {
    if (!ConsentService().isAdsInitialized) return;
    if (!RemoteConfigService().showBannerAd) return;
    if (AdClickGuard().isBlocked) return;

    final int width = MediaQuery.sizeOf(context).width.truncate();
    if (width <= 0) return;

    final Orientation orientation = MediaQuery.orientationOf(context);
    final AnchoredAdaptiveBannerAdSize? adaptiveSize =
        await AdSize.getAnchoredAdaptiveBannerAdSize(orientation, width);

    if (!mounted || _isFailed) return;
    final AdSize resolvedSize = adaptiveSize ?? AdSize.banner;
    final String adUnitId = _adService.bannerAdId;

    if (kDebugMode) {
      debugPrint(
        '🎯 [AnchoredBannerAd] 고정형 적응형 배너 로드 시작 (${resolvedSize.width}x${resolvedSize.height}) - $adUnitId',
      );
    }

    final banner = BannerAd(
      size: resolvedSize,
      adUnitId: adUnitId,
      request: const AdRequest(),
      listener: BannerAdListener(
        onAdLoaded: (ad) {
          if (!mounted || _isFailed) {
            ad.dispose();
            return;
          }
          setState(() {
            _adSize = (ad as BannerAd).size;
            _isLoaded = true;
          });
          _adService.logUserAction('banner_ad_loaded', {
            'ad_unit_id': adUnitId,
            'ad_size': 'anchored_adaptive',
          });
        },
        onAdFailedToLoad: (ad, error) {
          debugPrint('❌ [AnchoredBannerAd] 광고 로드 실패: $error');
          ad.dispose();
          _bannerAd = null;
          _adService.logUserAction('banner_ad_load_failed', {
            'error_code': error.code,
            'error_message': error.message,
          });
          if (mounted) setState(() => _isFailed = true);
        },
        onAdClicked: (ad) => AdClickGuard().registerClick('banner'),
        onAdOpened: (ad) {
          _adService.logBannerAdClick();
        },
      ),
    );

    _bannerAd = banner;
    await banner.load();
  }

  @override
  void dispose() {
    AdClickGuard().removeListener(_hideAd);
    _bannerAd?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    if (_isFailed || !RemoteConfigService().showBannerAd) {
      return const SizedBox.shrink();
    }

    final BannerAd? ad = _bannerAd;
    final AdSize? size = _adSize;
    if (!_isLoaded || ad == null || size == null) {
      return const SizedBox.shrink();
    }

    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: Colors.white,
        border: Border(
          top: BorderSide(color: Colors.grey.shade200, width: 1),
        ),
      ),
      padding: const EdgeInsets.symmetric(vertical: 2),
      child: Center(
        child: SizedBox(
          width: size.width.toDouble(),
          height: size.height.toDouble(),
          child: AdWidget(ad: ad),
        ),
      ),
    );
  }
}

/// 하위 호환용 별칭
typedef MyBannerAdWidget = AnchoredBannerAdWidget;
