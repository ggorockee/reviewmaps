import 'package:flutter/material.dart';
import 'package:mobile/const/colors.dart';
import 'package:mobile/services/consent_service.dart';
import 'package:mobile/services/remote_config_service.dart';
import 'package:google_mobile_ads/google_mobile_ads.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';
import '../services/ad_click_guard.dart';
import '../services/ad_service.dart';

/// 네이티브 광고 위젯 (small / medium 템플릿 지원)
/// ============================================================
/// - 리스트나 바텀시트에는 얇은 small 템플릿(110dp) 사용
/// - 홈 피드 섹션 구분 지면에는 MediaView가 포함된 medium 템플릿(300dp)을 사용해
///   대표 이미지·동영상 소재 누락 경고 없이 고단가 입찰 수용
/// ============================================================
class NativeAdWidget extends StatefulWidget {
  final EdgeInsetsGeometry? margin;
  final TemplateType templateType;

  const NativeAdWidget({
    super.key,
    this.margin,
    this.templateType = TemplateType.small,
  });

  /// small 템플릿 표시 높이 (dp) - 권장 범위 90~200dp 안의 값
  static const double adHeight = 110;

  /// medium 템플릿 표시 높이 (dp) - MediaView(>=120x120dp) + 본문 + CTA 포함 권장 높이
  static const double mediumAdHeight = 300;

  double get resolvedHeight =>
      templateType == TemplateType.medium ? mediumAdHeight : adHeight;

  @override
  State<NativeAdWidget> createState() => _NativeAdWidgetState();
}

class _NativeAdWidgetState extends State<NativeAdWidget>
    with AutomaticKeepAliveClientMixin {
  final AdService _adService = AdService();

  NativeAd? _nativeAd;
  bool _isAdLoaded = false;
  bool _isFailed = false;

  /// 광고가 로드되었으면 스크롤로 화면 밖에 나가도 위젯을 유지해 재요청을 막음
  @override
  bool get wantKeepAlive => _isAdLoaded;

  @override
  void initState() {
    super.initState();
    AdClickGuard().addListener(_hideAd);
    _loadNativeAd();
  }

  /// 오늘 광고 클릭이 너무 많으면 표시 중인 광고를 내린다
  void _hideAd() {
    _nativeAd?.dispose();
    _nativeAd = null;
    _isAdLoaded = false;
    if (!mounted) return;
    setState(() => _isFailed = true);
    updateKeepAlive();
  }

  /// 네이티브 광고 로드
  void _loadNativeAd() {
    // 광고 동의 전에는 광고 요청 금지 (UMP 정책)
    if (!ConsentService().isAdsInitialized) return;
    // Remote Config로 끈 경우 요청하지 않음 (_nativeAd가 null이라 자리도 접힘)
    if (!RemoteConfigService().showNativeAd) return;
    if (AdClickGuard().isBlocked) return;
    final String adUnitId = _adService.nativeAdId;
    final bool isMedium = widget.templateType == TemplateType.medium;

    final ad = NativeAd(
      adUnitId: adUnitId,
      request: const AdRequest(),
      listener: NativeAdListener(
        onAdLoaded: (ad) {
          if (!mounted || _isFailed) {
            ad.dispose();
            return;
          }
          setState(() => _isAdLoaded = true);
          updateKeepAlive();

          _adService.logUserAction('native_ad_loaded', {
            'ad_unit_id': adUnitId,
            'template': isMedium ? 'medium' : 'small',
          });
        },
        onAdFailedToLoad: (ad, error) {
          ad.dispose();
          _nativeAd = null;

          _adService.logUserAction('native_ad_load_failed', {
            'error_code': error.code,
            'error_message': error.message,
          });
          debugPrint('[NativeAdWidget] 네이티브 광고 로드 실패: ${error.message}');

          if (mounted) setState(() => _isFailed = true);
        },
        onAdClicked: (ad) => AdClickGuard().registerClick('native'),
        onAdOpened: (ad) {
          _adService.logNativeAdClick();
        },
      ),
      nativeTemplateStyle: NativeTemplateStyle(
        templateType: widget.templateType,
        mainBackgroundColor: Colors.white,
        cornerRadius: 12.0,
        callToActionTextStyle: NativeTemplateTextStyle(
          textColor: Colors.white,
          backgroundColor: primaryColor,
          style: NativeTemplateFontStyle.bold,
          size: 13.0,
        ),
        primaryTextStyle: NativeTemplateTextStyle(
          textColor: Colors.black87,
          backgroundColor: Colors.transparent,
          style: NativeTemplateFontStyle.bold,
          size: 14.0,
        ),
        secondaryTextStyle: NativeTemplateTextStyle(
          textColor: Colors.grey,
          backgroundColor: Colors.transparent,
          style: NativeTemplateFontStyle.normal,
          size: 12.0,
        ),
        tertiaryTextStyle: NativeTemplateTextStyle(
          textColor: Colors.grey,
          backgroundColor: Colors.transparent,
          style: NativeTemplateFontStyle.normal,
          size: 12.0,
        ),
      ),
    );

    // 로드 중 위젯이 dispose되어도 해제될 수 있도록 즉시 참조 보관
    _nativeAd = ad;
    ad.load();
  }

  @override
  void dispose() {
    AdClickGuard().removeListener(_hideAd);
    _nativeAd?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    super.build(context); // AutomaticKeepAliveClientMixin 필수 호출

    // 로드 실패 시 자리를 접음
    final NativeAd? ad = _nativeAd;
    if (_isFailed || ad == null) {
      return const SizedBox.shrink();
    }

    return Container(
      width: double.infinity,
      height: widget.resolvedHeight,
      margin: widget.margin ?? EdgeInsets.symmetric(horizontal: 16.w),
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: Colors.grey.shade200, width: 1),
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(12),
        // 로딩 중에는 빈 카드로 자리만 확보 (등장 시 레이아웃 밀림 방지)
        child: _isAdLoaded ? AdWidget(ad: ad) : const SizedBox.expand(),
      ),
    );
  }
}

/// 리스트 아이템 형태의 네이티브 광고
class NativeAdListItem extends StatelessWidget {
  /// 부모가 이미 좌우 패딩을 가진 경우(예: ListView padding) EdgeInsets.zero 전달
  /// (small 템플릿 최소 폭 320dp 확보 목적)
  final EdgeInsetsGeometry? margin;
  final TemplateType templateType;

  const NativeAdListItem({
    super.key,
    this.margin,
    this.templateType = TemplateType.small,
  });

  @override
  Widget build(BuildContext context) {
    return NativeAdWidget(
      margin: margin,
      templateType: templateType,
    );
  }
}
