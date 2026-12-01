import 'package:flutter_test/flutter_test.dart';
import 'package:mobile/models/store_model.dart';
import 'package:mobile/screens/map_screen.dart';

Store _store(int id, double? lat, double? lng) => Store(
      id: id,
      platform: '리뷰노트',
      title: '가게$id',
      createdAt: DateTime(2026, 12, 1),
      lat: lat,
      lng: lng,
    );

void main() {
  group('지도 핀 묶기', () {
    test('같은 좌표의 체험단은 핀 하나로 묶이고 순서를 지킨다', () {
      final stores = [
        _store(1, 37.5665, 126.9780),
        _store(2, 37.5700, 126.9800),
        _store(3, 37.5665, 126.9780),
        _store(4, 37.56650000001, 126.97800000001), // 소수 6자리까지 같으면 같은 위치
      ];
      final groups = groupStoresByPosition(stores);
      expect(groups.length, 2);
      final first = groups.values.first;
      expect(first.map((s) => s.id), [1, 3, 4]);
      // 핀 수와 체험단 수의 관계: 묶음 크기의 합 = 전체
      expect(groups.values.fold<int>(0, (n, g) => n + g.length), 4);
    });

    test('좌표가 없는 체험단은 핀을 만들지 않는다', () {
      final groups = groupStoresByPosition([_store(1, null, 126.9), _store(2, 37.5, null), _store(3, 37.5, 126.9)]);
      expect(groups.length, 1);
      expect(groups.values.single.single.id, 3);
    });
  });
}
