import 'package:flutter_test/flutter_test.dart';
import 'package:mobile/utils/naver_map_link.dart';

void main() {
  group('naverMapSearchQuery', () {
    final cases = <String, String>{
      // 포포몬
      '[제주/제주시]제주 대표 포차': '제주 대표 포차',
      '[경기/평택시]동두천 솥뚜껑 삼겹살 소사벌점': '동두천 솥뚜껑 삼겹살 소사벌점',
      '[경기/화성시]연꽃보(새솔동점)': '연꽃보(새솔동점)',
      // 후기업·키플랫·체험단닷컴
      '[전남/목포] 끌리메 목포점': '끌리메 목포점',
      '[서울/성동구/왕십리]타투': '타투',
      // 리뷰진 회차 표시
      '[부산광복점] 비엔씨제과 광복점 #7': '비엔씨제과 광복점',
      // 꼬리표 없이 제목 안에 슬래시
      'SMJ 복싱/MMA PT': 'SMJ 복싱 MMA PT',
      // 평범한 제목은 그대로
      '산들쌈채': '산들쌈채',
    };
    cases.forEach((title, want) {
      test(title, () => expect(naverMapSearchQuery(title), want));
    });

    test('꼬리표뿐이면 꼬리표 글자를 검색어로', () {
      expect(naverMapSearchQuery('[서울/마포]'), '서울 마포');
    });
  });

  test('주소에 인코딩된 슬래시가 남지 않음', () {
    final url = naverMapSearchUrl('[제주/제주시]제주 대표 포차');
    expect(url.contains('%2F'), isFalse);
    expect(Uri.decodeComponent(url.split('/p/search/').last), '제주 대표 포차');
  });
}
