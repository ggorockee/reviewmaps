import 'package:flutter/material.dart';
import 'package:flutter_screenutil/flutter_screenutil.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile/models/keyword_models.dart';
import 'package:mobile/models/store_model.dart';
import 'package:mobile/utils/ad_layout.dart';
import 'package:mobile/widgets/campaign_preview_sheet.dart';
import 'package:mobile/widgets/experience_card.dart';

void main() {
  group('AdSlotLayout 리스트·그리드 광고 배치 계산', () {
    test('아이템 수가 첫 광고 기준보다 적으면 광고를 넣지 않는다', () {
      const layout = AdSlotLayout.compactFeed; // firstAdAfter=3, repeatEvery=12
      expect(layout.adCount(0), 0);
      expect(layout.adCount(2), 0);
      expect(layout.totalCount(2), 2);
      expect(layout.isAdIndex(0, 2), isFalse);
      expect(layout.isAdIndex(1, 2), isFalse);
    });

    test('compactFeed(3번째 뒤 첫 광고, 이후 12개 간격) 인덱스가 정확히 일치한다', () {
      const layout = AdSlotLayout.compactFeed;
      // dataCount=16 → 3개 뒤 광고 1개 + 12개 뒤 광고 1개 = 총 2개 광고, totalCount=18
      expect(layout.adCount(16), 2);
      expect(layout.totalCount(16), 18);

      final reconstructed = <int>[];
      final adSlots = <int>[];
      for (int i = 0; i < layout.totalCount(16); i++) {
        if (layout.isAdIndex(i, 16)) {
          adSlots.add(i);
        } else {
          reconstructed.add(layout.dataIndexFor(i, 16));
        }
      }

      expect(adSlots, [3, 16]);
      expect(reconstructed, List<int>.generate(16, (i) => i));
    });

    test('searchList(4번째 뒤 첫 광고, 이후 12개 간격) 인덱스가 정확히 일치한다', () {
      const layout = AdSlotLayout.searchList;
      expect(layout.adCount(5), 1);
      expect(layout.isAdIndex(4, 5), isTrue);
      expect(layout.dataIndexFor(5, 5), 4);
    });

    test('splitChunks 그리드 청크 분할이 누락 없이 연속된다', () {
      final chunks = AdSlotLayout.splitChunks(
        dataCount: 25,
        firstChunkSize: 6,
        repeatChunkSize: 14,
      );
      expect(chunks, [(0, 6), (6, 20), (20, 25)]);
    });
  });

  group('CampaignPreviewSheet 반응형 렌더링 및 카드 탭 연동', () {
    final sampleStore = Store(
      id: 42,
      categoryId: 3,
      platform: '리뷰노트',
      title: '[강릉] 오션뷰 독채 감성숙소 1박 2일 숙박권 체험단 모집 안내',
      offer: '독채 풀빌라 평일 1박 숙박권 (기준 2인 / 최대 4인, 바비큐 그릴 무료 제공)',
      contentLink: 'https://reviewnote.co.kr/campaigns/42',
      lat: 37.7519,
      lng: 128.8761,
      distance: 2.4,
      applyDeadline: DateTime.now().add(const Duration(days: 5)),
      createdAt: DateTime.now().subtract(const Duration(hours: 6)),
      isNew: true,
      campaignChannel: 'blog,instagram,clip',
      possibleDays: '월 / 화 / 수 / 목 / 일',
      impossibleDays: '금 / 토',
    );

    for (final size in const [
      Size(320, 568),
      Size(375, 812),
      Size(768, 1024),
    ]) {
      for (final scale in const [1.0, 1.3]) {
        testWidgets(
          '화면 ${size.width.toInt()}x${size.height.toInt()} / 배율 ${scale}x 에서 시트 오버플로우 없음',
          (tester) async {
            await tester.binding.setSurfaceSize(size);
            addTearDown(() => tester.binding.setSurfaceSize(null));

            await tester.pumpWidget(
              ScreenUtilInit(
                designSize: const Size(375, 812),
                builder: (_, _) => MediaQuery(
                  data: MediaQueryData(
                    size: size,
                    textScaler: TextScaler.linear(scale),
                  ),
                  child: MaterialApp(
                    home: Scaffold(
                      body: CampaignPreviewSheet(
                        store: sampleStore,
                        matchedKeyword: '강릉숙소',
                        address: '강원특별자치도 강릉시 창해로 123',
                      ),
                    ),
                  ),
                ),
              ),
            );
            await tester.pumpAndSettle();

            expect(tester.takeException(), isNull);
            expect(find.textContaining('제공 내역'), findsOneWidget);
            expect(find.textContaining('신청 페이지로 이동'), findsOneWidget);
          },
        );
      }
    }

    testWidgets('ExperienceCard 터치 시 외부 브라우저 직행 대신 인앱 요약 바텀시트가 열린다',
        (tester) async {
      await tester.pumpWidget(
        ScreenUtilInit(
          designSize: const Size(375, 812),
          builder: (_, _) => MaterialApp(
            home: Scaffold(
              body: ExperienceCard(
                store: sampleStore,
                dense: true,
                bottomAlignMeta: false,
              ),
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();

      await tester.tap(find.byType(ExperienceCard));
      await tester.pumpAndSettle();

      expect(find.byType(CampaignPreviewSheet), findsOneWidget);
      expect(
        find.descendant(
          of: find.byType(CampaignPreviewSheet),
          matching: find.textContaining('바비큐 그릴 무료 제공'),
        ),
        findsOneWidget,
      );
      expect(find.textContaining('신청 페이지로 이동'), findsOneWidget);
    });

    test('AlertInfo.toStore 변환이 플랫폼·거리·요일 정보를 보존한다', () {
      final alert = AlertInfo(
        id: 7,
        keyword: '성수맛집',
        campaignId: 99,
        campaignTitle: '성수 파스타',
        campaignCompany: '성수동 트러플 파스타',
        campaignOffer: '2인 식사권 5만원 상당',
        campaignPlatform: '레뷰',
        campaignContentLink: 'https://revu.net/99',
        campaignChannel: 'blog,reels',
        campaignCategoryId: 1,
        matchedField: 'title',
        isRead: false,
        createdAt: DateTime.now().toIso8601String(),
        distance: 0.85,
      );

      final store = alert.toStore();
      expect(store.id, 99);
      expect(store.title, '성수동 트러플 파스타');
      expect(store.platform, '레뷰');
      expect(store.distance, 0.85);
      expect(store.channels, ['blog', 'reels']);
    });
  });
}
