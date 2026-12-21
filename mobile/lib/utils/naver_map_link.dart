/// 네이버 지도 "매장 위치 보기" 링크를 만든다.
///
/// 캠페인 제목은 `[제주/제주시]제주 대표 포차`처럼 앞에 지역 꼬리표가 붙는 경우가 많다
/// (포포몬·후기업·키플랫 등은 거의 전부). 제목을 그대로 `map.naver.com/p/search/<제목>`에
/// 넣으면 네이버가 `%2F`를 경로 구분자로 되돌려 검색어가 `[제주`에서 잘리고, 휴대폰에서는
/// `{"message":"Bad Request"}` 화면이 뜬다 (2026-12-21 확인).
///
/// 그래서 검색어는 지역 꼬리표를 떼고, 남은 `/`·`\` 같은 경로 문자는 공백으로 바꾼다.
library;

/// 제목에서 네이버 지도 검색어를 만든다. 쓸 글자가 없으면 원래 제목을 정리해 돌려준다.
String naverMapSearchQuery(String title) {
  var q = title.trim();

  // 앞쪽의 [지역/세부지역] 꼬리표 (여러 개일 수 있음) 제거
  q = q.replaceFirst(RegExp(r'^(\s*[\[［【(（][^\]］】)）]{0,30}[\]］】)）]\s*)+'), '');

  // 뒤쪽 "#7" 같은 모집 회차 표시 제거
  q = q.replaceFirst(RegExp(r'\s*#\d+\s*$'), '');

  // 경로·쿼리로 해석되는 글자는 공백으로
  q = q.replaceAll(RegExp(r'[/\\?#%]'), ' ');
  q = q.replaceAll(RegExp(r'\s+'), ' ').trim();

  if (q.isEmpty) {
    q = title
        .replaceAll(RegExp(r'[\[\]/\\?#%]'), ' ')
        .replaceAll(RegExp(r'\s+'), ' ')
        .trim();
  }
  return q;
}

/// 네이버 지도 검색 주소.
String naverMapSearchUrl(String title) =>
    'https://map.naver.com/p/search/${Uri.encodeComponent(naverMapSearchQuery(title))}';
