import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:mobile/services/ad_click_guard.dart';
import 'package:mobile/services/app_open_ad_service.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// 하루 광고 클릭 제한과 외부 페이지 복귀 광고 생략 테스트
void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  group('하루 광고 클릭 제한', () {
    late DateTime now;
    late List<int> reached;

    AdClickGuard guard() => AdClickGuard.create(
          now: () => now,
          onLimitReached: (_, clicks) => reached.add(clicks),
        );

    setUp(() {
      SharedPreferences.setMockInitialValues({});
      now = DateTime(2026, 12, 7, 8, 52);
      reached = [];
    });

    test('3번까지는 허용하고 넘으면 막는다', () async {
      final g = guard();
      for (var i = 0; i < 3; i++) {
        await g.registerClick('banner');
      }
      expect(g.isBlocked, isFalse);
      await g.registerClick('native');
      expect(g.isBlocked, isTrue);
    });

    test('계속 눌려도 알림과 기록은 하루 한 번', () async {
      final g = guard();
      var notified = 0;
      g.addListener(() => notified++);
      for (var i = 0; i < 107; i++) {
        await g.registerClick('app_open');
      }
      expect(notified, 1);
      expect(reached, [4]);
    });

    test('앱을 다시 켜도 그날은 막힌 상태', () async {
      final first = guard();
      for (var i = 0; i < 4; i++) {
        await first.registerClick('app_open');
      }
      final second = guard();
      await second.load();
      expect(second.isBlocked, isTrue);
    });

    test('날짜가 바뀌면 풀리고 새로 센다', () async {
      final g = guard();
      for (var i = 0; i < 4; i++) {
        await g.registerClick('app_open');
      }
      now = DateTime(2026, 12, 8);
      expect(g.isBlocked, isFalse);
      await g.registerClick('app_open');
      expect(g.isBlocked, isFalse);
    });
  });

  group('외부 페이지에서 돌아올 때', () {
    final service = AppOpenAdService();

    void leaveAndReturn() {
      service.didChangeAppLifecycleState(AppLifecycleState.paused);
      service.didChangeAppLifecycleState(AppLifecycleState.resumed);
    }

    test('페이지를 연 작업이 끝나고 오래 지나도 복귀할 때까지 생략 상태', () async {
      await service.openExternally(() async => true);
      await Future<void>.delayed(const Duration(seconds: 3));
      expect(service.skipsNextResume, isTrue);
      leaveAndReturn();
      expect(service.skipsNextResume, isFalse);
    });

    test('백그라운드로 가지 않은 resumed는 생략 상태를 쓰지 않는다', () async {
      await service.openExternally(() async => true);
      service.didChangeAppLifecycleState(AppLifecycleState.resumed);
      expect(service.skipsNextResume, isTrue);
      leaveAndReturn();
    });

    test('열지 못하면 생략하지 않는다', () async {
      await service.openExternally(() async => false);
      expect(service.skipsNextResume, isFalse);
      await expectLater(service.openExternally(() async => throw Exception('x')), throwsException);
      expect(service.skipsNextResume, isFalse);
    });
  });
}
