import 'dart:math' as math;

/// 리스트 및 그리드 내 네이티브 광고 배치 계산기
///
/// 사용자 경험을 해치지 않으면서 첫 화면 아래쪽(3~6번째 항목 뒤)에서
/// 자연스러운 첫 유효 노출을 확보하고, 이후 일정 간격으로만 광고를 삽입한다.
class AdSlotLayout {
  /// 첫 번째 광고 앞에 올 실제 아이템 개수 (예: 3이면 3개 뒤에 첫 광고)
  final int firstAdAfter;

  /// 첫 광고 이후 다음 광고까지의 실제 아이템 간격 (예: 12면 이후 12개마다 광고)
  final int repeatEvery;

  const AdSlotLayout({
    required this.firstAdAfter,
    required this.repeatEvery,
  })  : assert(firstAdAfter > 0),
        assert(repeatEvery > 0);

  /// 지도 하단 패널 / 알림 기록용 (3번째 항목 뒤 첫 광고, 이후 12개 간격)
  static const AdSlotLayout compactFeed = AdSlotLayout(
    firstAdAfter: 3,
    repeatEvery: 12,
  );

  /// 검색 결과 1열 리스트용 (4번째 항목 뒤 첫 광고, 이후 12개 간격)
  static const AdSlotLayout searchList = AdSlotLayout(
    firstAdAfter: 4,
    repeatEvery: 12,
  );

  /// 전체 실제 아이템 수 [dataCount]에 대해 삽입될 광고 개수
  int adCount(int dataCount) {
    if (dataCount < firstAdAfter) return 0;
    return 1 + ((dataCount - firstAdAfter) ~/ repeatEvery);
  }

  /// 광고를 포함한 ListView 전체 아이템 개수
  int totalCount(int dataCount) => dataCount + adCount(dataCount);

  /// [listIndex] 위치가 광고 슬롯인지 여부
  bool isAdIndex(int listIndex, int dataCount) {
    if (listIndex < 0 || listIndex >= totalCount(dataCount)) return false;
    if (dataCount < firstAdAfter || listIndex < firstAdAfter) return false;
    final int offset = listIndex - firstAdAfter;
    return offset % (repeatEvery + 1) == 0;
  }

  /// [listIndex] 이전에 등장한 광고 개수
  int adsBefore(int listIndex, int dataCount) {
    if (dataCount < firstAdAfter || listIndex <= firstAdAfter) return 0;
    final int maxAds = adCount(dataCount);
    final int count = 1 + ((listIndex - firstAdAfter - 1) ~/ (repeatEvery + 1));
    return math.min(count, maxAds);
  }

  /// 광고가 아닌 일반 슬롯 [listIndex]에 대응하는 원본 데이터 인덱스
  int dataIndexFor(int listIndex, int dataCount) {
    return listIndex - adsBefore(listIndex, dataCount);
  }

  /// 그리드/슬리버 청크 분할용 구간 크기 목록 반환
  /// 예: dataCount=25, firstChunk=6, nextChunk=14 → [(0,6), (6,20), (20,25)]
  static List<(int start, int end)> splitChunks({
    required int dataCount,
    required int firstChunkSize,
    required int repeatChunkSize,
  }) {
    if (dataCount <= 0) return const [];
    final List<(int, int)> ranges = [];
    final int firstEnd = math.min(firstChunkSize, dataCount);
    ranges.add((0, firstEnd));

    int cursor = firstEnd;
    while (cursor < dataCount) {
      final int nextEnd = math.min(cursor + repeatChunkSize, dataCount);
      ranges.add((cursor, nextEnd));
      cursor = nextEnd;
    }
    return ranges;
  }
}
