import 'package:flutter/material.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';
import 'package:intl/intl.dart';
import 'package:mobile/const/colors.dart';
import 'package:mobile/models/store_model.dart';
import 'package:mobile/screens/home_screen.dart';
import 'package:mobile/services/ad_service.dart';
import 'package:mobile/services/consent_service.dart';
import 'package:mobile/services/remote_config_service.dart';
import 'package:mobile/widgets/deadline_chips.dart';
import 'package:mobile/widgets/friendly.dart';
import 'package:mobile/widgets/native_ad_widget.dart';
import 'package:mobile/widgets/stay_availability_badge.dart';

/// 캠페인 요약 인앱 바텀시트
/// ============================================================
/// 카드/목록 터치 시 예고 없이 외부 브라우저로 이탈하던 흐름을 개선하여:
/// 1. 잘리지 않은 전체 제공 내역·모집 채널·마감일·숙박 가능 요일을 한눈에 확인
/// 2. 의도치 않은 터치로 외부 브라우저가 열리는 불편 해소
/// 3. 모든 탐색 경로(홈·지도·검색·더보기·알림)에서 화면을 가리는 전면광고 없이
///    바텀시트 하단 네이티브 광고로 자연스러운 유효 노출 확보 (CTA와 16dp 이상 분리)
/// ============================================================
class CampaignPreviewSheet extends StatelessWidget {
  final Store store;
  final String? matchedKeyword;
  final String? address;

  const CampaignPreviewSheet({
    super.key,
    required this.store,
    this.matchedKeyword,
    this.address,
  });

  static Future<void> show(
    BuildContext context,
    Store store, {
    String? matchedKeyword,
    String? address,
    String source = 'card',
  }) async {
    try {
      AdService().logUserAction('campaign_preview_opened', {
        'campaign_id': store.id,
        'platform': store.platform,
        'source': source,
      });
    } catch (_) {
      // Analytics 미초기화 환경(단위 테스트 등) 무시
    }

    await showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      useSafeArea: true,
      backgroundColor: Colors.white,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(20.r)),
      ),
      builder: (sheetContext) => CampaignPreviewSheet(
        store: store,
        matchedKeyword: matchedKeyword,
        address: address,
      ),
    );
  }

  static const Map<String, (String label, String asset)> _channelMeta = {
    'blog': ('블로그', 'asset/icons/blog_logo.png'),
    'instagram': ('인스타그램', 'asset/icons/instagram_logo.png'),
    'youtube': ('유튜브', 'asset/icons/youtube_logo.png'),
    'clip': ('클립', 'asset/icons/clip_logo.png'),
    'blog_clip': ('블로그+클립', 'asset/icons/clip_logo.png'),
    'reels': ('릴스', 'asset/icons/reels_logo.png'),
  };

  @override
  Widget build(BuildContext context) {
    final bool isTab = MediaQuery.of(context).size.shortestSide >= 600;
    final double maxScale = isTab ? 1.10 : 1.30;
    final double maxHeight = MediaQuery.sizeOf(context).height * 0.88;
    final availability = store.stayAvailability;
    final String logoPath = getLogoPathForPlatform(store.platform);
    final bool hasLink = (store.contentLink ?? '').trim().isNotEmpty;
    final bool hasCoords = store.lat != null && store.lng != null;
    final bool showAdSection =
        ConsentService().isAdsInitialized && RemoteConfigService().showNativeAd;

    return ClampTextScale(
      max: maxScale,
      child: ConstrainedBox(
        constraints: BoxConstraints(maxHeight: maxHeight),
        child: SafeArea(
          top: false,
          child: SingleChildScrollView(
            padding: EdgeInsets.fromLTRB(20.w, 10.h, 20.w, 16.h),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // 상단 드래그 핸들
                Center(
                  child: Container(
                    width: 40.w,
                    height: 4.h,
                    decoration: BoxDecoration(
                      color: Colors.grey.shade300,
                      borderRadius: BorderRadius.circular(2.r),
                    ),
                  ),
                ),
                SizedBox(height: 12.h),

                // 플랫폼 로고 + 배지 + 닫기 버튼
                Row(
                  crossAxisAlignment: CrossAxisAlignment.center,
                  children: [
                    _buildLogo(logoPath),
                    SizedBox(width: 10.w),
                    Expanded(
                      child: Wrap(
                        spacing: 6.w,
                        runSpacing: 4.h,
                        crossAxisAlignment: WrapCrossAlignment.center,
                        children: [
                          Container(
                            padding: EdgeInsets.symmetric(
                              horizontal: 8.w,
                              vertical: 4.h,
                            ),
                            decoration: BoxDecoration(
                              color: platformBadgeColor(store.platform),
                              borderRadius: BorderRadius.circular(6.r),
                            ),
                            child: Text(
                              store.platform.isEmpty ? '체험단' : store.platform,
                              style: TextStyle(
                                fontSize: isTab ? 11.sp : 11.5.sp,
                                color: Colors.white,
                                fontWeight: FontWeight.w700,
                                height: 1.1,
                              ),
                            ),
                          ),
                          if (store.isNew)
                            Container(
                              padding: EdgeInsets.symmetric(
                                horizontal: 6.w,
                                vertical: 3.h,
                              ),
                              decoration: BoxDecoration(
                                color: Colors.red.withValues(alpha: 0.1),
                                borderRadius: BorderRadius.circular(6.r),
                                border: Border.all(
                                  color: Colors.red.withValues(alpha: 0.3),
                                  width: 0.6,
                                ),
                              ),
                              child: Text(
                                'NEW',
                                style: TextStyle(
                                  fontSize: isTab ? 10.sp : 10.5.sp,
                                  fontWeight: FontWeight.w700,
                                  color: Colors.red,
                                  height: 1.1,
                                ),
                              ),
                            ),
                          if (matchedKeyword != null &&
                              matchedKeyword!.trim().isNotEmpty)
                            Container(
                              padding: EdgeInsets.symmetric(
                                horizontal: 8.w,
                                vertical: 3.h,
                              ),
                              decoration: BoxDecoration(
                                color: primaryColor.withValues(alpha: 0.1),
                                borderRadius: BorderRadius.circular(6.r),
                              ),
                              child: Text(
                                '#${matchedKeyword!.trim()}',
                                style: TextStyle(
                                  fontSize: isTab ? 10.sp : 11.sp,
                                  fontWeight: FontWeight.w600,
                                  color: primaryColor,
                                  height: 1.1,
                                ),
                              ),
                            ),
                        ],
                      ),
                    ),
                    IconButton(
                      onPressed: () => Navigator.of(context).pop(),
                      icon: Icon(
                        Icons.close_rounded,
                        size: isTab ? 24.sp : 22.sp,
                        color: Colors.grey.shade600,
                      ),
                      visualDensity: VisualDensity.compact,
                      tooltip: '닫기',
                    ),
                  ],
                ),
                SizedBox(height: 12.h),

                // 전체 캠페인 제목 (말줄임표 없이 최대 4줄 표시)
                Text(
                  store.title,
                  maxLines: 4,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontSize: isTab ? 18.sp : 17.sp,
                    fontWeight: FontWeight.w700,
                    color: Colors.black87,
                    height: 1.35,
                  ),
                ),

                if (address != null && address!.trim().isNotEmpty) ...[
                  SizedBox(height: 6.h),
                  Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Icon(
                        Icons.place_outlined,
                        size: 15.sp,
                        color: Colors.grey.shade600,
                      ),
                      SizedBox(width: 4.w),
                      Expanded(
                        child: Text(
                          address!.trim(),
                          style: TextStyle(
                            fontSize: isTab ? 12.sp : 12.5.sp,
                            color: Colors.grey.shade700,
                            height: 1.3,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],

                SizedBox(height: 10.h),

                // 마감일 · 거리 · 정확한 날짜 및 모집 채널
                Wrap(
                  spacing: 6.w,
                  runSpacing: 6.h,
                  crossAxisAlignment: WrapCrossAlignment.center,
                  children: [
                    DeadlineChips(store: store, dense: false),
                    if (store.applyDeadline != null)
                      Container(
                        padding: EdgeInsets.symmetric(
                          horizontal: 8.w,
                          vertical: 4.h,
                        ),
                        decoration: BoxDecoration(
                          color: Colors.grey.shade100,
                          borderRadius: BorderRadius.circular(12.r),
                        ),
                        child: Text(
                          '${DateFormat('yyyy.MM.dd').format(store.applyDeadline!)} 마감',
                          style: TextStyle(
                            fontSize: isTab ? 11.sp : 11.5.sp,
                            color: Colors.grey.shade700,
                            fontWeight: FontWeight.w500,
                          ),
                        ),
                      ),
                    ..._buildChannelChips(isTab),
                  ],
                ),

                // 전체 제공 내역 박스 (기존 카드에서 2줄로 잘리던 내용 전체 노출)
                if ((store.offer ?? '').trim().isNotEmpty) ...[
                  SizedBox(height: 14.h),
                  Container(
                    width: double.infinity,
                    padding: EdgeInsets.symmetric(
                      horizontal: 14.w,
                      vertical: 12.h,
                    ),
                    decoration: BoxDecoration(
                      color: const Color(0xFFFFF7F5),
                      borderRadius: BorderRadius.circular(12.r),
                      border: Border.all(
                        color: const Color(0xFFFFE2DC),
                        width: 1,
                      ),
                    ),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          '제공 내역',
                          style: TextStyle(
                            fontSize: isTab ? 11.sp : 11.5.sp,
                            fontWeight: FontWeight.w700,
                            color: Colors.red.shade700,
                          ),
                        ),
                        SizedBox(height: 4.h),
                        Text(
                          store.offer!.trim(),
                          style: TextStyle(
                            fontSize: isTab ? 13.sp : 13.5.sp,
                            fontWeight: FontWeight.w600,
                            color: Colors.red.shade800,
                            height: 1.4,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],

                // 숙박/캠핑장 이용 가능·불가 요일 전체 표시
                if (availability != null) ...[
                  SizedBox(height: 12.h),
                  StayAvailabilityBadge(
                    availability: availability,
                    dense: false,
                    showDayStrip: true,
                  ),
                ],

                SizedBox(height: 16.h),

                // 주 액션 버튼: 외부 신청 페이지 이동
                SizedBox(
                  width: double.infinity,
                  child: ElevatedButton.icon(
                    onPressed: hasLink
                        ? () async {
                            try {
                              AdService().logUserAction(
                                'campaign_outbound_click',
                                {
                                  'campaign_id': store.id,
                                  'platform': store.platform,
                                },
                              );
                            } catch (_) {}
                            await openLink(store.contentLink!);
                          }
                        : null,
                    style: ElevatedButton.styleFrom(
                      backgroundColor: primaryColor,
                      foregroundColor: Colors.white,
                      disabledBackgroundColor: Colors.grey.shade300,
                      padding: EdgeInsets.symmetric(vertical: 13.h),
                      elevation: 0,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(12.r),
                      ),
                    ),
                    icon: Icon(Icons.open_in_new_rounded, size: 18.sp),
                    label: Text(
                      hasLink
                          ? '${store.platform.isEmpty ? "체험단" : store.platform} 신청 페이지로 이동'
                          : '신청 링크가 없는 캠페인입니다',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: isTab ? 14.sp : 14.5.sp,
                        fontWeight: FontWeight.w700,
                      ),
                    ),
                  ),
                ),

                // 보조 액션 버튼: 네이버 지도 위치 확인
                if (hasCoords) ...[
                  SizedBox(height: 8.h),
                  SizedBox(
                    width: double.infinity,
                    child: OutlinedButton.icon(
                      onPressed: () async {
                        final encodedTitle = Uri.encodeComponent(store.title);
                        await openLink(
                          'https://map.naver.com/p/search/$encodedTitle',
                        );
                      },
                      style: OutlinedButton.styleFrom(
                        foregroundColor: Colors.grey.shade800,
                        side: BorderSide(color: Colors.grey.shade300),
                        padding: EdgeInsets.symmetric(vertical: 11.h),
                        shape: RoundedRectangleBorder(
                          borderRadius: BorderRadius.circular(12.r),
                        ),
                      ),
                      icon: Icon(Icons.map_outlined, size: 17.sp),
                      label: Text(
                        '네이버 지도에서 매장 위치 보기',
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                        style: TextStyle(
                          fontSize: isTab ? 13.sp : 13.sp,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                    ),
                  ),
                ],

                // 버튼과 충분한 간격(16dp+)을 두고 하단 네이티브 광고 배치 (오클릭 방지 정책 준수)
                if (showAdSection) ...[
                  SizedBox(height: 16.h),
                  Divider(height: 1, color: Colors.grey.shade200),
                  SizedBox(height: 12.h),
                  const NativeAdListItem(margin: EdgeInsets.zero),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildLogo(String logoPath) {
    final String fallback =
        logoPath.isEmpty ? 'asset/image/logo/default_log.png' : logoPath;
    return Container(
      width: 40.w,
      height: 40.w,
      decoration: BoxDecoration(
        color: Colors.white,
        borderRadius: BorderRadius.circular(10.r),
        border: Border.all(color: Colors.grey.shade200),
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(10.r),
        child: Image.asset(
          fallback,
          width: 40.w,
          height: 40.w,
          fit: BoxFit.contain,
          errorBuilder: (_, _, _) => Icon(
            Icons.storefront_outlined,
            size: 20.sp,
            color: Colors.grey.shade500,
          ),
        ),
      ),
    );
  }

  List<Widget> _buildChannelChips(bool isTab) {
    final List<Widget> chips = [];
    for (final ch in store.channels) {
      final meta = _channelMeta[ch];
      if (meta == null) continue;
      chips.add(
        Container(
          padding: EdgeInsets.symmetric(horizontal: 8.w, vertical: 4.h),
          decoration: BoxDecoration(
            color: Colors.grey.shade100,
            borderRadius: BorderRadius.circular(12.r),
          ),
          child: Row(
            mainAxisSize: MainAxisSize.min,
            children: [
              Image.asset(
                meta.$2,
                width: 14.w,
                height: 14.w,
                fit: BoxFit.contain,
                errorBuilder: (_, _, _) => const SizedBox.shrink(),
              ),
              SizedBox(width: 4.w),
              Text(
                meta.$1,
                style: TextStyle(
                  fontSize: isTab ? 11.sp : 11.5.sp,
                  color: Colors.grey.shade800,
                  fontWeight: FontWeight.w500,
                ),
              ),
            ],
          ),
        ),
      );
    }
    return chips;
  }
}
